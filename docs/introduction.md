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

Most methods return a slice of `analytics.Row` values containing the results.
