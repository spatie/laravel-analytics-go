// Package analytics retrieves Google Analytics 4 data and integrates with Laravel Go.
package analytics

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"sync"
	"time"

	"github.com/google/uuid"
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
	"golang.org/x/oauth2/jwt"
	data "google.golang.org/api/analyticsdata/v1beta"
	"google.golang.org/api/option"
)

// Row contains values keyed by their Google dimension or metric names.
// Known counts are int64, date is time.Time at UTC midnight, and other values are strings.
type Row map[string]any

// CacheFunc remembers serialized responses. A loader error must never be cached.
type CacheFunc func(context.Context, string, time.Duration, func(context.Context) ([]byte, error)) ([]byte, error)

// Config contains client settings. New supplies Laravel-specific defaults.
type Config struct {
	PropertyID      string
	CredentialsFile string
	CredentialsJSON []byte
	CacheLifetime   time.Duration
	CacheStore      string
	Cache           CacheFunc
	// CacheNamespace separates custom services sharing a cache. Empty isolates each client.
	CacheNamespace string
	// HTTPClient handles both OAuth and reports. Nil uses a 30-second, no-redirect client.
	HTTPClient *http.Client
	// Service replaces Google's authenticated client and bypasses credential loading.
	Service *data.Service
	// Cast replaces the default conversion for every returned value.
	Cast func(name, value string) (any, error)
	// Client replaces the entire Laravel service, including credential validation.
	Client *Client
}

// Client is safe for concurrent reports. Configure injected dependencies before use.
// Use WithPropertyID rather than changing shared state between requests.
type Client struct {
	cfg       Config
	once      sync.Once
	service   *data.Service
	initErr   error
	namespace string
	fake      *[]Row
}

// NewClient constructs a client without contacting Google. Direct clients do not
// cache unless Config.Cache and a positive CacheLifetime are supplied.
func NewClient(cfg Config) (*Client, error) {
	c := lazyClient(cfg)
	if err := c.validate(); err != nil {
		return nil, err
	}
	if _, err := c.AnalyticsService(); err != nil {
		return nil, err
	}
	return c, nil
}

func lazyClient(cfg Config) *Client {
	cfg.CredentialsJSON = append([]byte(nil), cfg.CredentialsJSON...)
	if cfg.Cast == nil {
		cfg.Cast = CastValue
	}
	return &Client{cfg: cfg}
}

// Fake returns the supplied rows from all high-level report methods without I/O.
func Fake(rows ...Row) *Client {
	copy := cloneRows(rows)
	return &Client{fake: &copy}
}

func cloneRows(rows []Row) []Row {
	result := make([]Row, len(rows))
	for i, row := range rows {
		result[i] = maps.Clone(row)
	}
	return result
}

// PropertyID returns the configured numeric GA4 property ID.
func (c *Client) PropertyID() string { return c.cfg.PropertyID }

// WithPropertyID returns a client sharing authentication and cache with a different property.
func (c *Client) WithPropertyID(id string) (*Client, error) {
	if err := validateProperty(id); err != nil {
		return nil, err
	}
	if c.fake != nil {
		copy := Fake((*c.fake)...)
		copy.cfg.PropertyID = id
		return copy, nil
	}
	service, err := c.AnalyticsService()
	if err != nil {
		return nil, err
	}
	cfg := c.cfg
	cfg.PropertyID, cfg.Service = id, service
	cfg.CacheNamespace = c.namespace
	return NewClient(cfg)
}

func validateProperty(id string) error {
	if id == "" {
		return errors.New("analytics: property ID is required")
	}
	for _, r := range id {
		if r < '0' || r > '9' {
			return errors.New("analytics: property ID must be numeric, not a measurement ID")
		}
	}
	return nil
}

func (c *Client) validate() error {
	if err := validateProperty(c.cfg.PropertyID); err != nil {
		return err
	}
	if c.cfg.CacheLifetime < 0 {
		return errors.New("analytics: cache lifetime cannot be negative")
	}
	return nil
}

// AnalyticsService returns the underlying Google service. Raw SDK calls made
// through this service bypass package caching and casting.
func (c *Client) AnalyticsService() (*data.Service, error) {
	c.once.Do(func() { c.initErr = c.initialize() })
	return c.service, c.initErr
}

func (c *Client) initialize() error {
	c.namespace = c.cfg.CacheNamespace
	if c.cfg.Service != nil {
		c.service = c.cfg.Service
		if c.namespace == "" {
			c.namespace = uuid.NewString()
		}
		return nil
	}
	credentials := c.cfg.CredentialsJSON
	if len(credentials) == 0 {
		var err error
		credentials, err = os.ReadFile(c.cfg.CredentialsFile)
		if err != nil {
			return fmt.Errorf("analytics: read credentials: %w", err)
		}
	}
	account, err := google.JWTConfigFromJSON(credentials, data.AnalyticsReadonlyScope)
	if err != nil {
		return fmt.Errorf("analytics: parse service account: %w", err)
	}
	if account.Email == "" || len(account.PrivateKey) == 0 || account.TokenURL == "" {
		return errors.New("analytics: service account needs client_email, private_key and token_uri")
	}
	tokenURL, err := url.Parse(account.TokenURL)
	if err != nil || tokenURL.Host == "" || tokenURL.User != nil || tokenURL.Fragment != "" {
		return errors.New("analytics: invalid token URI")
	}
	loopback := tokenURL.Hostname() == "localhost" || net.ParseIP(tokenURL.Hostname()).IsLoopback()
	if tokenURL.Scheme != "https" && !(tokenURL.Scheme == "http" && loopback) {
		return errors.New("analytics: token URI requires HTTPS except for loopback fixtures")
	}
	if c.namespace == "" {
		c.namespace = fmt.Sprintf("%x", sha256.Sum256(credentials))
	}
	base := c.cfg.HTTPClient
	if base == nil {
		base = &http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	}
	transport := base.Transport
	if transport == nil {
		transport = http.DefaultTransport
	}
	authenticated := *base
	authenticated.Transport = &accountTransport{account: account, client: base, base: transport, gate: make(chan struct{}, 1)}
	c.service, err = data.NewService(context.Background(), option.WithHTTPClient(&authenticated))
	return err
}

// accountTransport binds token exchanges to the report's cancellation and timeout,
// rather than retaining the context of a request that happened to build the client.
type accountTransport struct {
	account *jwt.Config
	client  *http.Client
	base    http.RoundTripper
	gate    chan struct{}
	token   *oauth2.Token
}

func (t *accountTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	select {
	case t.gate <- struct{}{}:
	case <-req.Context().Done():
		return nil, req.Context().Err()
	}
	if err := req.Context().Err(); err != nil {
		<-t.gate
		return nil, err
	}
	if !t.token.Valid() {
		client := *t.client
		client.Transport = tokenTransport{Context: req.Context(), RoundTripper: t.base}
		ctx := context.WithValue(req.Context(), oauth2.HTTPClient, &client)
		token, err := t.account.TokenSource(ctx).Token()
		if err != nil {
			<-t.gate
			if req.Context().Err() != nil {
				return nil, req.Context().Err()
			}
			return nil, err
		}
		t.token = token
	}
	token := t.token
	<-t.gate
	clone := req.Clone(req.Context())
	token.SetAuthHeader(clone)
	return t.base.RoundTrip(clone)
}

// The OAuth JWT library uses PostForm without attaching its TokenSource context.
type tokenTransport struct {
	context.Context
	http.RoundTripper
}

func (t tokenTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return t.RoundTripper.RoundTrip(req.Clone(t.Context))
}

// CastValue preserves unknown columns as strings, like the PHP package.
func CastValue(name, value string) (any, error) {
	switch name {
	case "date":
		return time.Parse("20060102", value)
	case "visitors", "pageViews", "activeUsers", "newUsers", "screenPageViews", "active1DayUsers", "active7DayUsers", "active28DayUsers":
		n, err := strconv.ParseInt(value, 10, 64)
		if err != nil || n < 0 {
			return nil, fmt.Errorf("analytics: invalid count for %s", name)
		}
		return n, nil
	default:
		return value, nil
	}
}

func (c *Client) rows(dimensions []*data.Dimension, metrics []*data.Metric, rows []*data.Row) ([]Row, error) {
	result := make([]Row, 0, len(rows))
	for _, row := range rows {
		if row == nil || len(row.DimensionValues) != len(dimensions) || len(row.MetricValues) != len(metrics) {
			return nil, errors.New("analytics: response row does not match requested columns")
		}
		values := make(Row, len(dimensions)+len(metrics))
		for i, dimension := range dimensions {
			if row.DimensionValues[i] == nil {
				return nil, errors.New("analytics: missing dimension value")
			}
			value, err := c.cfg.Cast(dimension.Name, row.DimensionValues[i].Value)
			if err != nil {
				return nil, fmt.Errorf("analytics: cast %s: %w", dimension.Name, err)
			}
			values[dimension.Name] = value
		}
		for i, metric := range metrics {
			if row.MetricValues[i] == nil {
				return nil, errors.New("analytics: missing metric value")
			}
			value, err := c.cfg.Cast(metric.Name, row.MetricValues[i].Value)
			if err != nil {
				return nil, fmt.Errorf("analytics: cast %s: %w", metric.Name, err)
			}
			values[metric.Name] = value
		}
		result = append(result, values)
	}
	return result, nil
}

func (c *Client) cached(ctx context.Context, method string, request any, load func(context.Context) ([]byte, error)) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if c.cfg.Cache == nil || c.cfg.CacheLifetime == 0 {
		return load(ctx)
	}
	body, err := json.Marshal(request)
	if err != nil {
		return nil, err
	}
	key := fmt.Sprintf("spatie.analytics.%x", sha256.Sum256([]byte(c.namespace+"\x00"+c.service.BasePath+"\x00"+c.cfg.PropertyID+"\x00"+method+"\x00"+string(body))))
	return c.cfg.Cache(ctx, key, c.cfg.CacheLifetime, load)
}
