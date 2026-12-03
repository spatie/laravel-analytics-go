---
title: Testing
weight: 5
---

## Faking

To fake calls within your own project, supply a replacement client when registering the package:

```go
fake := analytics.Fake(analytics.Row{
    "pageTitle": "Test Page",
    "activeUsers": int64(10),
    "screenPageViews": int64(20),
})

app := laraveltest.New(t, laravel.Options{
    Packages: []laravel.Package{
        analytics.New(func(cfg *analytics.Config) { cfg.Client = fake }),
    },
    // Add the application's routes here.
})
```

Use `analytics.Fake()` for empty results. Every named report, `Get` and `GetRealtime` returns the supplied rows without reading credentials, accessing cache, or sending HTTP requests. Each call copies the row maps. Keep fake values to the normal scalar/date row types rather than nested mutable values.

The fake is app-scoped. Tests using different apps cannot overwrite each other's clients. It is a high-level result fake, not a raw Google SDK fake.

For request-level tests, create a Google SDK service with `option.WithHTTPClient(server.Client())` and `option.WithEndpoint(server.URL + "/")`, then supply it through `Config.Service`. Use `httptest.NewServer` for the local endpoint. Laravel's `httpclienttest` does not intercept Google's `net/http` SDK.

Use `Config.Cast` to replace casting and `Config.Cache` to inject cache errors or alternative backends. The test suite exercises both through the public client and real Laravel request contexts. No second service-container registration is needed for replacements.

## Package tests

```sh
gofmt -w .
go vet ./...
go run honnef.co/go/tools/cmd/staticcheck@v0.8.2 ./...
go mod tidy -diff
go mod verify
go test -race -count=1 ./...
```

Tests use external Go packages, local HTTP servers, generated RSA keys and isolated `laraveltest.New` apps. They cover all nine PHP report definitions, pagination options, filters, standard and realtime request bodies, count/date casting, malformed reports, API errors, cancellation, cache hits/expiry, disabled caching, explicit replacements and repeated registration.

OAuth tests verify signed assertions, readonly scope, bearer headers, concurrent token reuse, cancellation recovery and blocked redirects. Generated keys have never been registered with Google. Tests do not require credentials or contact Google.

No live GA4 property has been tested. Local protocol tests do not establish real account access, quota or historical data. A credentialed check needs a separately approved test property.
