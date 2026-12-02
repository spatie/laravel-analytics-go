package analytics

import (
	"context"
	"errors"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/cache"
)

// Package installs an app-scoped Analytics client in Laravel Go.
type Package struct{ configure []func(*Config) }

// New applies configuration callbacks after environment settings.
func New(configure ...func(*Config)) *Package { return &Package{configure: configure} }

// Register is repeatable and never loads credentials or contacts Google.
func (p *Package) Register(app *laravel.Registrar) error {
	env := app.Env()
	minutes := env.Int("ANALYTICS_CACHE_LIFETIME_IN_MINUTES", 1440)
	if minutes < 0 || int64(minutes) > (1<<63-1)/int64(time.Minute) {
		return errors.New("analytics: cache lifetime is outside the supported range")
	}
	cfg := Config{
		PropertyID:      env.String("ANALYTICS_PROPERTY_ID", ""),
		CredentialsFile: env.String("ANALYTICS_CREDENTIALS_PATH", "storage/app/analytics/service-account-credentials.json"),
		CacheLifetime:   time.Duration(minutes) * time.Minute,
		CacheStore:      env.String("ANALYTICS_CACHE_STORE", ""),
	}
	for _, change := range p.configure {
		change(&cfg)
	}
	if cfg.CacheLifetime < 0 {
		return errors.New("analytics: cache lifetime cannot be negative")
	}
	client := cfg.Client
	if client == nil {
		if cfg.Cache == nil {
			cfg.Cache = LaravelCache(cfg.CacheStore)
		}
		client = lazyClient(cfg)
	}
	app.Services(client)
	return nil
}

// From returns the application's client. Pass a request, job or command context.
func From(ctx context.Context) *Client { return laravel.ServicesOf[*Client](ctx) }

// LaravelCache uses the application's default cache when store is empty.
// It must be called with a Laravel application context.
func LaravelCache(store string) CacheFunc {
	return func(ctx context.Context, key string, ttl time.Duration, load func(context.Context) ([]byte, error)) ([]byte, error) {
		if store == "" {
			return cache.Remember(ctx, key, ttl, load)
		}
		return cache.Named(ctx, store).Remember[[]byte](ctx, key, ttl, load)
	}
}

var _ laravel.Package = (*Package)(nil)
