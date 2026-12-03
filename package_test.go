package analytics_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"testing"
	"time"

	analytics "github.com/spatie/laravel-analytics-go"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/web"
)

func newApp(t *testing.T, pkg laravel.Package, options ...laraveltest.Option) *laraveltest.Client {
	t.Helper()
	return laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{pkg},
		Routes: laravel.Routes{Bare: func(router *routing.Router, _ *config.Config) {
			router.Get("/analytics", func(r *web.Request) *web.Response {
				rows, err := analytics.From(r).FetchMostVisitedPages(r, period(t))
				if err != nil {
					return web.Fail(err)
				}
				return web.JSON(rows)
			})
		}},
	}, options...)
}

func TestLaravelReplacementAndFakeAreAppScoped(t *testing.T) {
	fake := analytics.Fake(analytics.Row{"pageTitle": "Replacement", "screenPageViews": int64(73)})
	first := newApp(t, analytics.New(func(cfg *analytics.Config) { cfg.Client = fake }))
	second := newApp(t, analytics.New(func(cfg *analytics.Config) {
		cfg.Client = analytics.Fake(analytics.Row{"pageTitle": "Other application"})
	}))
	first.Get("/analytics").AssertOK().AssertSee("Replacement").AssertSee("73")
	second.Get("/analytics").AssertOK().AssertSee("Other application")
	rows, err := fake.FetchMostVisitedPages(t.Context(), period(t))
	if err != nil {
		t.Fatal(err)
	}
	rows[0]["pageTitle"] = "Changed"
	first.Get("/analytics").AssertOK().AssertSee("Replacement")
}

func TestLaravelEnvironmentOverridesAndRepeatableRegistration(t *testing.T) {
	pkg := analytics.New()
	first := newApp(t, pkg, laraveltest.Env(map[string]string{"ANALYTICS_PROPERTY_ID": "123", "ANALYTICS_CREDENTIALS_PATH": "does-not-exist"}))
	second := newApp(t, pkg, laraveltest.Env(map[string]string{"ANALYTICS_PROPERTY_ID": "456"}))
	if analytics.From(first.Context()).PropertyID() != "123" || analytics.From(second.Context()).PropertyID() != "456" {
		t.Fatal("configuration leaked between applications")
	}
	override := newApp(t, analytics.New(func(cfg *analytics.Config) { cfg.PropertyID = "789" }), laraveltest.Env(map[string]string{"ANALYTICS_PROPERTY_ID": "123"}))
	if analytics.From(override.Context()).PropertyID() != "789" {
		t.Fatal("callback did not override environment")
	}
}

func TestLaravelReportCacheAndCustomCasting(t *testing.T) {
	calls := 0
	svc := service(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		fmt.Fprint(w, `{"rows":[{"dimensionValues":[{"value":"Spatie"},{"value":"spatie.be"}],"metricValues":[{"value":"73"}]}],"rowCount":1}`)
	})
	app := newApp(t, analytics.New(func(cfg *analytics.Config) {
		cfg.PropertyID, cfg.Service, cfg.CacheLifetime = "1234567", svc, time.Hour
		cfg.CacheStore = "memory"
		cfg.Cast = func(name, value string) (any, error) {
			if name == "pageTitle" {
				return "Custom " + value, nil
			}
			return analytics.CastValue(name, value)
		}
	}))
	app.Get("/analytics").AssertOK().AssertSee("Custom Spatie").AssertSee("73")
	app.Get("/analytics").AssertOK()
	if calls != 1 {
		t.Fatalf("cached requests = %d, want 1", calls)
	}
	app.Travel(2 * time.Hour)
	app.Get("/analytics").AssertOK()
	if calls != 2 {
		t.Fatalf("expired cache requests = %d, want 2", calls)
	}
	c := analytics.From(app.Context())
	other, err := c.WithPropertyID("7654321")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := other.FetchMostVisitedPages(app.Context(), period(t)); err != nil {
		t.Fatal(err)
	}
	if calls != 3 || c.PropertyID() != "1234567" || other.PropertyID() != "7654321" {
		t.Fatalf("properties shared cache or mutated original, calls = %d", calls)
	}
}

func TestCacheSeparatesRequestsAndDoesNotCacheErrors(t *testing.T) {
	calls := 0
	svc := service(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		if calls == 1 {
			w.WriteHeader(http.StatusForbidden)
			fmt.Fprint(w, `{"error":{"code":403,"message":"denied"}}`)
			return
		}
		fmt.Fprint(w, `{}`)
	})
	app := newApp(t, analytics.New(func(cfg *analytics.Config) { cfg.Service, cfg.PropertyID = svc, "123" }))
	c := analytics.From(app.Context())
	ctx := app.Context()
	if _, err := c.FetchTopCountries(ctx, period(t)); err == nil {
		t.Fatal("API failure disappeared")
	}
	for range 2 {
		if _, err := c.FetchTopCountries(ctx, period(t)); err != nil {
			t.Fatal(err)
		}
	}
	if calls != 2 {
		t.Fatalf("failed or empty response cache, calls = %d", calls)
	}
	for _, options := range [][]analytics.ReportOption{{analytics.Offset(1)}, {analytics.Limit(7)}} {
		if _, err := c.FetchTopCountries(ctx, period(t), options...); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := c.GetRealtime(ctx, analytics.MinuteRange{StartMinutesAgo: 29}, analytics.Query{Metrics: []string{"screenPageViews"}, Dimensions: []string{"country"}}); err != nil {
		t.Fatal(err)
	}
	if calls != 5 {
		t.Fatalf("request options collided in cache, calls = %d", calls)
	}
}

func TestDisabledCacheAndCacheErrors(t *testing.T) {
	calls := 0
	svc := service(t, func(w http.ResponseWriter, r *http.Request) { calls++; fmt.Fprint(w, `{}`) })
	app := newApp(t, analytics.New(func(cfg *analytics.Config) {
		cfg.Service, cfg.PropertyID, cfg.CacheLifetime, cfg.CacheStore = svc, "123", 0, "unknown-store"
	}))
	for range 2 {
		if _, err := analytics.From(app.Context()).FetchMostVisitedPages(app.Context(), period(t)); err != nil {
			t.Fatal(err)
		}
	}
	if calls != 2 {
		t.Fatalf("zero lifetime cached reports, calls = %d", calls)
	}
	want := errors.New("cache unavailable")
	c := client(t, svc, func(cfg *analytics.Config) {
		cfg.CacheLifetime = time.Hour
		cfg.Cache = func(context.Context, string, time.Duration, func(context.Context) ([]byte, error)) ([]byte, error) {
			return nil, want
		}
	})
	if _, err := c.FetchMostVisitedPages(t.Context(), period(t)); !errors.Is(err, want) {
		t.Fatalf("cache error = %v", err)
	}
	if calls != 2 {
		t.Fatal("request sent after cache failed")
	}
}
