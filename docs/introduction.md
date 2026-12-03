---
title: Introduction
weight: 1
---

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

`r` is the handler's `*web.Request`. Import this package as `analytics`, `go.laravel.com/date`, and `go.laravel.com/web`. Jobs, listeners and commands pass their `context.Context` instead.

Most methods return `[]analytics.Row`. Each row is a map keyed by Google's dimension and metric names. Known counts become `int64`, `date` becomes `time.Time` at UTC midnight, and other values stay strings.

Start with [installation and setup](installation-and-setup.md), then read [usage](usage.md). The Go port preserves the PHP package's report columns, limits and descending date order. Realtime uses an explicit minute range instead of converting calendar dates into minutes.
