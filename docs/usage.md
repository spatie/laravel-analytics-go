---
title: Usage
weight: 4
---

When installation is done you can easily retrieve Analytics data. Nearly all methods return a slice of rows.

```go
func visitors(ctx context.Context) ([]analytics.Row, error) {
	period, err := analytics.Days(7, date.Now(ctx))
	if err != nil {
		return nil, err
	}
	return analytics.From(ctx).FetchVisitorsAndPageViews(ctx, period)
}
```

The returned rows contain `pageTitle`, `activeUsers` and `screenPageViews`. Import `context`, `github.com/spatie/laravel-analytics-go` as `analytics`, and `go.laravel.com/date`. Pass a Laravel request, job, command or listener context as `ctx`. The method snippets below show calls to use inside your own error-returning function. Check each error before using its result.

## Periods

`Days`, `Months` and `Years` take an explicit `today` value. Use `date.Now(ctx)` with the property's timezone rather than relying on a server's local date. Both endpoints are included, so `Days(7, today)` covers eight calendar dates.

```go
period, err := analytics.Months(6, date.Now(ctx))
```

Months and years clamp to the last valid date of shorter months. For example, one month before March 31, 2024 is February 29, 2024. This deliberate difference avoids PHP/Go month overflow into March.

For more control, pass a start date and an end date:

```go
period, err := analytics.Create(startDate, endDate)
```

Reversed dates return an error. Use dates in the property's timezone. Times of day are omitted from the Google request. Returned `date` values are calendar dates represented at UTC midnight, not event timestamps.

## Provided methods

All methods take `context.Context` first, then a `Period`, and return `([]analytics.Row, error)`. Optional report settings follow the period. Errors never become empty successful reports.

### Visitors and page views

```go
rows, err := client.FetchVisitorsAndPageViews(ctx, period)
```

Each row holds `activeUsers`, `screenPageViews` and `pageTitle`. The default limit is 10.

### Visitors and page views by date

```go
rows, err := client.FetchVisitorsAndPageViewsByDate(ctx, period)
```

Each row holds `date`, `activeUsers`, `screenPageViews` and `pageTitle`. Dates sort descending, matching PHP. The default limit is 10.

### Total visitors and pageviews

```go
rows, err := client.FetchTotalVisitorsAndPageViews(ctx, period)
```

Each row holds `date`, `activeUsers` and `screenPageViews`. Dates sort descending. The default limit is 20. Despite its name this returns daily rows, not one period-wide total. Daily active users are not additive. To retrieve distinct users for the whole period, call `Get` with no dimensions.

### Most visited pages

```go
rows, err := client.FetchMostVisitedPages(ctx, period, analytics.Limit(20))
```

Each row holds `fullPageUrl`, `pageTitle` and `screenPageViews`, sorted by pageviews descending. The default limit is 20. Titles and URLs remain separate combinations. Google's `fullPageUrl` can omit the scheme.

### Top referrers

```go
rows, err := client.FetchTopReferrers(ctx, period)
```

Each row holds `screenPageViews` and `pageReferrer`, sorted by pageviews descending. The default limit is 20. Empty referrers are preserved.

### User types

```go
rows, err := client.FetchUserTypes(ctx, period)
```

Each row holds `activeUsers` and `newVsReturning`, which can be `new`, `returning`, or a Google label such as `(not set)`. The default limit is 10.

### Top browsers

```go
rows, err := client.FetchTopBrowsers(ctx, period)
```

Each row holds `screenPageViews` and `browser`, sorted by pageviews descending. The default limit is 10.

### Top countries

```go
rows, err := client.FetchTopCountries(ctx, period)
```

Each row holds `screenPageViews` and `country`, sorted by pageviews descending. The default limit is 10.

### Top operating systems

```go
rows, err := client.FetchTopOperatingSystems(ctx, period)
```

Each row holds `screenPageViews` and `operatingSystem`, sorted by pageviews descending. The default limit is 10.

### All other Google Analytics queries

For all other queries use `Get`:

```go
rows, err := client.Get(ctx, period, analytics.Query{
    Metrics: []string{"activeUsers", "screenPageViews"},
    Dimensions: []string{"country", "city"},
    Limit: 100,
    Offset: 20,
    OrderBy: []*analyticsdata.OrderBy{
        analytics.DimensionOrder("city", false),
        analytics.MetricOrder("screenPageViews", true),
    },
    KeepEmptyRows: true,
})
```

Import `google.golang.org/api/analyticsdata/v1beta` as `analyticsdata` for Google types.

- `Metrics` lists the [metrics](https://developers.google.com/analytics/devguides/reporting/data/v1/api-schema#metrics) to retrieve. At least one is required.
- `Dimensions` lists the [dimensions](https://developers.google.com/analytics/devguides/reporting/data/v1/api-schema#dimensions) to group by. Omit them for period-wide aggregates.
- `Limit` is the maximum rows in a single request. Zero defaults to 10. Limits above 250,000 or below zero return an error.
- `Offset` is zero-based pagination. Use it with a limit and stable ordering to fetch another page. Data can change between requests.
- `OrderBy` lists sorting rules in precedence order. `true` means descending.
- `KeepEmptyRows` includes rows with all-zero metrics if a filter does not remove them.

Named reports accept `analytics.Limit(n)`, `analytics.Offset(n)` and any `func(*analytics.Query)` callback, so filters and order rules are customizable there too.

`DimensionFilter` and `MetricFilter` accept Google's complete `FilterExpression` type, including nested AND/OR/NOT groups. Dimension filters run before aggregation. Metric filters act after aggregation, like SQL's HAVING clause.

```go
query.DimensionFilter = &analyticsdata.FilterExpression{
    Filter: &analyticsdata.Filter{
        FieldName: "eventName",
        StringFilter: &analyticsdata.StringFilter{MatchType: "EXACT", Value: "click"},
    },
}
query.MetricFilter = &analyticsdata.FilterExpression{
    Filter: &analyticsdata.Filter{
        FieldName: "eventCount",
        NumericFilter: &analyticsdata.NumericFilter{
            Operation: "GREATER_THAN",
            Value: &analyticsdata.NumericValue{Int64Value: 3},
        },
    },
}
```

Column names must be nonempty and unique. Known counts (`visitors`, `pageViews`, `activeUsers`, `newUsers`, `screenPageViews`, `active1DayUsers`, `active7DayUsers`, `active28DayUsers`) become nonnegative `int64` values. Malformed counts, dates and row shapes return errors. Unknown columns, including decimal metrics, remain strings.

## Realtime reports

```go
rows, err := client.GetRealtime(ctx,
    analytics.MinuteRange{StartMinutesAgo: 29, EndMinutesAgo: 0},
    analytics.Query{Metrics: []string{"activeUsers"}, Dimensions: []string{"country"}},
)
```

Minutes are inclusive, from the older start to the newer end. High-level realtime queries require `0 <= end <= start <= 29` for standard properties. They support filters, order and a limit, but reject offsets and `KeepEmptyRows` rather than silently ignoring them. Use a short cache lifetime or disable caching when freshness matters.

## Switching properties

```go
other, err := client.WithPropertyID("987654321")
```

This returns a separate client sharing authentication and cache infrastructure, with property-specific cache entries. It does not mutate the original app-scoped client. Invalid property IDs return an error. `PropertyID()` reads the current value.

## Raw Google requests

`RunReport(ctx, *analyticsdata.RunReportRequest)` and `RunRealtimeReport(ctx, *analyticsdata.RunRealtimeReportRequest)` use this client's property, cache serialized responses, and return Google's response structs. These preserve API response data such as totals, row count and quota fields, but do not retain HTTP response headers through serialization. They do not cast values or apply high-level query validation. Use them for Google options beyond the high-level interface.

`AnalyticsService()` exposes the underlying SDK service. Calls made directly on it bypass package caching and casting. Configure the service before concurrent use. Raw methods are not supported by `Fake`.

Go has no runtime macros. Compose or embed `*analytics.Client` in your own application service when adding methods instead of modifying a global facade.
