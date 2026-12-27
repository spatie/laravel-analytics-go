---
title: Installation and setup
weight: 3
---

## Upgrading to v0.1.4

Upgrade Laravel Go to v0.7.0 with this package. Apply the [v0.6 and v0.7 migration steps](https://github.com/laravel/go-framework/blob/v0.7.0/docs/upgrade.md) in order. Check inferred table and resource parameter names, custom commands and jobs, and decimal comparisons before deploying.

This version requires Go 1.27 or higher and Laravel Go `go.laravel.com v0.7.0` or newer.

```sh
go get github.com/spatie/laravel-analytics-go@v0.1.4
```

Install the package explicitly in `bootstrap/app.go`. Adding the module alone does not register it.

```go
import (
	analytics "github.com/spatie/laravel-analytics-go"
	laravel "go.laravel.com"
)

func Options() laravel.Options {
	return laravel.Options{
		Packages: []laravel.Package{analytics.New()},
	}
}
```

The package reads these environment settings:

| Setting | Default | Purpose |
| --- | --- | --- |
| `ANALYTICS_PROPERTY_ID` | Empty | Numeric GA4 property ID, not a `G-...` measurement ID |
| `ANALYTICS_CREDENTIALS_PATH` | `storage/app/analytics/service-account-credentials.json` | Path to the service-account JSON file, relative to the process working directory |
| `ANALYTICS_CACHE_LIFETIME_IN_MINUTES` | `1440` | Response cache lifetime, zero disables caching |
| `ANALYTICS_CACHE_STORE` | Empty | Laravel cache store, empty uses the application's default |

There is no config file to publish. You can change the configuration with a callback:

```go
analytics.New(func(cfg *analytics.Config) {
	cfg.PropertyID = "123456789"
	cfg.CredentialsFile = "/run/secrets/analytics.json"
	cfg.CacheLifetime = 60 * time.Minute
	cfg.CacheStore = "redis"
})
```

You can also pass the credentials as `CredentialsJSON` instead of a file path.

## How to obtain the credentials to communicate with Google Analytics

### Getting credentials

The first thing you'll need is some credentials to use Google's APIs. Head over to [Google Cloud Console](https://console.cloud.google.com/apis) and select or create a project.

Go to the API Library and search for "Google Analytics Data API". Choose enable to enable the API.

Click "Credentials" in the sidebar and create a service account. Give the service account a name. In the service account ID you'll see an email address. We'll use this email address later in this guide.

Go to the details screen of your service account and select "Keys". From "Add key", select "Create new key". Select "JSON" as the key type and download the file.

Save the JSON at the location specified by `ANALYTICS_CREDENTIALS_PATH` or `Config.CredentialsFile`. Because the JSON contains sensitive information, do not commit it to your Git repository.

### Granting permissions to your Analytics property

Create an Analytics account on the [Analytics site](https://analytics.google.com/analytics) with a GA4 property.

In Analytics, go to Admin > Property settings and copy the property ID. Use this value for `ANALYTICS_PROPERTY_ID`.

Go to "Property access management" in the Admin section. Add a user using the email address in the `client_email` key from your JSON file. The Analyst role is enough.

## Constructing a client directly

You can also use the client without package registration:

```go
func analyticsClient() (*analytics.Client, error) {
	return analytics.NewClient(analytics.Config{
		PropertyID:      "123456789",
		CredentialsFile: "/run/secrets/analytics.json",
	})
}
```

Direct clients do not cache by default. Set `Cache` and a positive `CacheLifetime` to enable caching.

## Customizing the client

You can customize the client through the configuration:

- `Service` accepts an authenticated `*analyticsdata.Service` from Google's SDK.
- `HTTPClient` supplies the HTTP client when the package builds the service.
- `Cast` replaces value conversion. Call `analytics.CastValue` for columns you do not change.
- `Cache` replaces report caching.
- `Client` replaces the Laravel service, for example with `analytics.Fake(...)`.

Use `Config.Client` rather than registering a second service to replace the client.
