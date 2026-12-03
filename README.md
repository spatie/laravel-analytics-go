# Retrieve Google Analytics data in Laravel Go

[![Latest version](https://img.shields.io/github/v/release/spatie/laravel-analytics-go?style=flat-square)](https://github.com/spatie/laravel-analytics-go/releases)
[![Tests](https://img.shields.io/github/actions/workflow/status/spatie/laravel-analytics-go/ci.yml?branch=main&style=flat-square)](https://github.com/spatie/laravel-analytics-go/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/spatie/laravel-analytics-go.svg)](https://pkg.go.dev/github.com/spatie/laravel-analytics-go)

Using this package you can easily retrieve data from Google Analytics in Laravel Go.

```go
func mostVisitedPages(r *web.Request) *web.Response {
	period, err := analytics.Days(7, date.Now(r))
	if err != nil {
		return web.Fail(err)
	}
	pages, err := analytics.From(r).FetchMostVisitedPages(r, period)
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(pages)
}
```

Most methods return `[]analytics.Row`, with typed counts and dates.

## Support us

[<img src="https://spatie.be/github-ad-image/laravel-analytics-go.jpg" alt="Support Spatie's open source work" width="419px" />](https://spatie.be/github-ad-click/laravel-analytics-go)

We invest a lot of resources into creating [best in class open source packages](https://spatie.be/open-source). You can support us by [buying one of our paid products](https://spatie.be/open-source/support-us).

We highly appreciate you sending us a postcard from your hometown, mentioning which of our package(s) you are using. You'll find our address on [our contact page](https://spatie.be/about-us). We publish all received postcards on [our virtual postcard wall](https://spatie.be/open-source/postcards).

## Installation

Requires Go 1.27 or newer and Laravel Go `go.laravel.com v0.1.0`.

```sh
go get github.com/spatie/laravel-analytics-go@v0.1.0
```

Install the package explicitly in `bootstrap/app.go`:

```go
import (
    analytics "github.com/spatie/laravel-analytics-go"
    laravel "go.laravel.com"
)

func Options() laravel.Options {
    return laravel.Options{
        Packages: []laravel.Package{ analytics.New() },
    }
}
```

Set `ANALYTICS_PROPERTY_ID` to your numeric GA4 property ID. Store your service-account JSON at `storage/app/analytics/service-account-credentials.json` or set `ANALYTICS_CREDENTIALS_PATH`.

Responses use Laravel's default cache for 1440 minutes. Set `ANALYTICS_CACHE_LIFETIME_IN_MINUTES=0` to disable caching, or `ANALYTICS_CACHE_STORE` to select a store. Configure settings in code with callbacks passed to `New`.

## How to obtain the credentials to communicate with Google Analytics

Enable the Google Analytics Data API in Google Cloud Console. Create a service account and download its JSON key. In your GA4 property's access management, grant the account's `client_email` the Analyst role. Keep the key outside version control and public assets.

See [installation and setup](docs/installation-and-setup.md) for the full guide and all configuration hooks.

## Usage

```go
func visitors(ctx context.Context) ([]analytics.Row, error) {
	period, err := analytics.Months(6, date.Now(ctx))
	if err != nil {
		return nil, err
	}
	return analytics.From(ctx).FetchVisitorsAndPageViews(ctx, period)
}
```

`r` is the handler's `*web.Request`. From a job, command or listener, pass its `context.Context` as `ctx`. Import `go.laravel.com/date` for the app-controlled clock and `go.laravel.com/web` for responses. Supply today's date in the property's timezone. Periods include both endpoints.

## Provided methods

- `FetchVisitorsAndPageViews` returns `pageTitle`, `activeUsers` and `screenPageViews`.
- `FetchVisitorsAndPageViewsByDate` adds `date`, newest first.
- `FetchTotalVisitorsAndPageViews` returns daily `date`, `activeUsers` and `screenPageViews`, newest first.
- `FetchMostVisitedPages` returns `pageTitle`, `fullPageUrl` and `screenPageViews`.
- `FetchTopReferrers` returns `pageReferrer` and `screenPageViews`.
- `FetchUserTypes` returns `newVsReturning` and `activeUsers`.
- `FetchTopBrowsers`, `FetchTopCountries` and `FetchTopOperatingSystems` return the named dimension and `screenPageViews`.
- `Get` accepts a custom `Query` with metrics, dimensions, filters, order and pagination.
- `GetRealtime` accepts an explicit `MinuteRange` and custom query.

Named reports take a context, period and optional settings such as `analytics.Limit(100)` and `analytics.Offset(20)`. Raw Google requests and the SDK service are available too. Counts are `int64`, `date` is `time.Time`, and unknown values remain strings. Daily users are not additive across a period.

See the [documentation](https://spatie.be/docs/laravel-analytics-go/v1/introduction).

## Testing

Supply `cfg.Client = analytics.Fake(analytics.Row{"pageTitle": "Test Page"})` in a registration callback to replace high-level reports without credentials or network access. See [testing](docs/testing.md) for app-scoped fixtures and SDK transport injection.

```sh
go vet ./...
go run honnef.co/go/tools/cmd/staticcheck@v0.8.2 ./...
go test -race ./...
```

## Changelog

Please see [CHANGELOG](CHANGELOG.md) for more information on what has changed recently.

## Contributing

Please see [CONTRIBUTING](CONTRIBUTING.md) for details. Coding agents should read [AGENTS.md](AGENTS.md) and load the relevant skills in `.agents/skills/`.

## Security Vulnerabilities

Please review [our security policy](SECURITY.md) on how to report security vulnerabilities.

## Credits

- [Freek Van der Herten](https://github.com/freekmurze)
- [All Contributors](https://github.com/spatie/laravel-analytics-go/graphs/contributors)

## License

The MIT License (MIT). Please see [License File](LICENSE.md) for more information.
