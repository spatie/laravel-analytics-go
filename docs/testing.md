---
title: Testing
weight: 5
---

## Faking

To fake calls within your own project, supply a replacement client when registering the package:

```go
func fakeAnalytics() *analytics.Package {
	return analytics.New(func(cfg *analytics.Config) {
		cfg.Client = analytics.Fake(analytics.Row{
			"pageTitle":       "Test Page",
			"activeUsers":     int64(10),
			"screenPageViews": int64(20),
		})
	})
}
```

Import `github.com/spatie/laravel-analytics-go` as `analytics` and add the returned package to your test application's `Packages`.

Use `analytics.Fake()` for empty results. The fake returns these rows from the high-level report methods without contacting Google.

## Package tests

You can run the tests with:

```sh
go test -race ./...
```
