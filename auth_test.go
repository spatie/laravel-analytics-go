package analytics_test

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	analytics "github.com/spatie/laravel-analytics-go"
	"golang.org/x/oauth2"
)

func credentials(t *testing.T, tokenURL string) ([]byte, *rsa.PrivateKey) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(map[string]string{
		"type": "service_account", "client_email": "fixture@spatie.be", "private_key_id": "fixture-key",
		"private_key": string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})),
		"token_uri":   tokenURL,
	})
	if err != nil {
		t.Fatal(err)
	}
	return encoded, key
}

func TestServiceAccountAuthenticationAndConcurrentTokenReuse(t *testing.T) {
	var tokens, reports atomic.Int64
	var key *rsa.PrivateKey
	var tokenURL string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/token" {
			tokens.Add(1)
			if err := r.ParseForm(); err != nil {
				t.Error(err)
			}
			if r.Form.Get("grant_type") != "urn:ietf:params:oauth:grant-type:jwt-bearer" {
				t.Error("incorrect OAuth grant")
			}
			parts := strings.Split(r.Form.Get("assertion"), ".")
			if len(parts) != 3 {
				t.Error("invalid JWT")
				w.WriteHeader(400)
				return
			}
			signature, _ := base64.RawURLEncoding.DecodeString(parts[2])
			hash := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
			if err := rsa.VerifyPKCS1v15(&key.PublicKey, crypto.SHA256, hash[:], signature); err != nil {
				t.Errorf("invalid signature: %v", err)
			}
			payload, _ := base64.RawURLEncoding.DecodeString(parts[1])
			var claims struct {
				Issuer   string `json:"iss"`
				Audience string `json:"aud"`
				Scope    string `json:"scope"`
				IssuedAt int64  `json:"iat"`
				Expires  int64  `json:"exp"`
			}
			if err := json.Unmarshal(payload, &claims); err != nil {
				t.Error(err)
			}
			if claims.Issuer != "fixture@spatie.be" || claims.Audience != tokenURL || claims.Scope != "https://www.googleapis.com/auth/analytics.readonly" || claims.Expires <= time.Now().Unix() || claims.IssuedAt > time.Now().Unix() {
				t.Errorf("incorrect claims: %+v", claims)
			}
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"access_token":"test-token","token_type":"Bearer","expires_in":3600}`)
			return
		}
		reports.Add(1)
		if r.Header.Get("Authorization") != "Bearer test-token" {
			t.Error("missing report authentication")
		}
		fmt.Fprint(w, `{"rows":[{"dimensionValues":[{"value":"Belgium"}],"metricValues":[{"value":"73"}]}]}`)
	}))
	defer server.Close()
	tokenURL = server.URL + "/token"
	jsonKey, privateKey := credentials(t, tokenURL)
	key = privateKey
	c, err := analytics.NewClient(analytics.Config{PropertyID: "123", CredentialsJSON: jsonKey})
	if err != nil {
		t.Fatal(err)
	}
	svc, err := c.AnalyticsService()
	if err != nil {
		t.Fatal(err)
	}
	svc.BasePath = server.URL + "/"
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			rows, err := c.FetchTopCountries(t.Context(), period(t))
			if err != nil || len(rows) != 1 || rows[0]["activeUsers"] != nil || rows[0]["screenPageViews"] != int64(73) || rows[0]["country"] != "Belgium" {
				t.Errorf("authenticated report = %v, %v", rows, err)
			}
		})
	}
	wg.Wait()
	if tokens.Load() != 1 || reports.Load() != 8 {
		t.Fatalf("token exchanges=%d reports=%d", tokens.Load(), reports.Load())
	}
}

func TestOAuthCancellationAndRecovery(t *testing.T) {
	started := make(chan struct{}, 1)
	var calls atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/token" && calls.Add(1) == 1 {
			if err := r.ParseForm(); err != nil {
				t.Error(err)
			}
			started <- struct{}{}
			<-r.Context().Done()
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/token" {
			fmt.Fprint(w, `{"access_token":"retry-token","token_type":"Bearer","expires_in":3600}`)
		} else {
			fmt.Fprint(w, `{}`)
		}
	}))
	defer server.Close()
	jsonKey, _ := credentials(t, server.URL+"/token")
	c, err := analytics.NewClient(analytics.Config{PropertyID: "123", CredentialsJSON: jsonKey})
	if err != nil {
		t.Fatal(err)
	}
	svc, _ := c.AnalyticsService()
	svc.BasePath = server.URL + "/"
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	result := make(chan error, 1)
	go func() {
		_, err := c.FetchTopCountries(ctx, period(t))
		result <- err
	}()
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("OAuth request did not start")
	}
	cancel()
	select {
	case err := <-result:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("OAuth cancellation = %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("OAuth request ignored cancellation")
	}
	if _, err := c.FetchTopCountries(t.Context(), period(t)); err != nil {
		t.Fatalf("client retained canceled context: %v", err)
	}
}

func TestOAuthErrorsAndRedirects(t *testing.T) {
	for _, redirect := range []bool{false, true} {
		t.Run(fmt.Sprint(redirect), func(t *testing.T) {
			var destinationCalls atomic.Int64
			destination := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { destinationCalls.Add(1) }))
			defer destination.Close()
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if redirect {
					http.Redirect(w, r, destination.URL, http.StatusTemporaryRedirect)
					return
				}
				w.WriteHeader(http.StatusBadRequest)
				fmt.Fprint(w, `{"error":"invalid_grant"}`)
			}))
			defer server.Close()
			jsonKey, _ := credentials(t, server.URL)
			c, err := analytics.NewClient(analytics.Config{PropertyID: "123", CredentialsJSON: jsonKey})
			if err != nil {
				t.Fatal(err)
			}
			_, err = c.FetchTopCountries(t.Context(), period(t))
			var retrieveError *oauth2.RetrieveError
			if !errors.As(err, &retrieveError) || destinationCalls.Load() != 0 {
				t.Fatalf("authentication error or redirect policy lost: %v, destination calls=%d", err, destinationCalls.Load())
			}
		})
	}
}

func TestCredentialConfiguration(t *testing.T) {
	for _, cfg := range []analytics.Config{
		{}, {PropertyID: "G-123"}, {PropertyID: "123", CredentialsJSON: []byte(`{}`)},
		{PropertyID: "123", CredentialsJSON: []byte(`{"type":"authorized_user"}`)},
		{PropertyID: "123", CacheLifetime: -time.Minute},
	} {
		if _, err := analytics.NewClient(cfg); err == nil {
			t.Fatalf("invalid config accepted: %+v", cfg)
		}
	}
	jsonKey, _ := credentials(t, "http://example.com/token")
	if _, err := analytics.NewClient(analytics.Config{PropertyID: "123", CredentialsJSON: jsonKey}); err == nil {
		t.Fatal("insecure token URI accepted")
	}
	jsonKey, _ = credentials(t, "https://oauth2.googleapis.com/token")
	path := filepath.Join(t.TempDir(), "credentials.json")
	if err := os.WriteFile(path, jsonKey, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := analytics.NewClient(analytics.Config{PropertyID: "123", CredentialsFile: path}); err != nil {
		t.Fatal(err)
	}
	if _, err := analytics.NewClient(analytics.Config{PropertyID: "123", CredentialsFile: path + ".missing"}); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing file error lost: %v", err)
	}
}
