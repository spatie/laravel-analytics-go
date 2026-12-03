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

The returned rows contain `pageTitle`, `activeUsers` and `screenPageViews`. Import `context`, `github.com/spatie/laravel-analytics-go` as `analytics`, and `go.laravel.com/date`. Pass a Laravel request, job, command or listener context as `ctx`.

## Periods

`Days`, `Months` and `Years` take an explicit `today` value. Use `date.Now(ctx)` with the property's timezone rather than relying on a server's local date. Both endpoints are included, so `Days(7, today)` covers eight calendar dates.

```go
func lastSixMonths(ctx context.Context) (analytics.Period, error) {
	return analytics.Months(6, date.Now(ctx))
}
```

Months and years clamp to the last valid date of shorter months. For example, one month before March 31, 2024 is February 29, 2024. This deliberate difference avoids PHP/Go month overflow into March.

For more control, pass a start date and an end date:

```go
func customPeriod(startDate, endDate time.Time) (analytics.Period, error) {
	return analytics.Create(startDate, endDate)
}
```

Reversed dates return an error. Use dates in the property's timezone. Times of day are omitted from the Google request. Returned `date` values are calendar dates represented at UTC midnight, not event timestamps.

## Provided methods

All methods take a context and a period, and return `([]analytics.Row, error)`.

### Visitors and page views

```go
func visitorsAndPageViews(ctx context.Context, client *analytics.Client, period analytics.Period) ([]analytics.Row, error) {
	return client.FetchVisitorsAndPageViews(ctx, period)
}
```

The function returns rows with `activeUsers`, `screenPageViews` and `pageTitle`.

### Visitors and page views by date

```go
func visitorsByDate(ctx context.Context, client *analytics.Client, period analytics.Period) ([]analytics.Row, error) {
	return client.FetchVisitorsAndPageViewsByDate(ctx, period)
}
```

The function returns rows with `date`, `activeUsers`, `screenPageViews` and `pageTitle`.

### Total visitors and pageviews

```go
func totalVisitors(ctx context.Context, client *analytics.Client, period analytics.Period) ([]analytics.Row, error) {
	return client.FetchTotalVisitorsAndPageViews(ctx, period)
}
```

The function returns rows with `date`, `activeUsers` and `screenPageViews`.

### Most visited pages

```go
func mostVisited(ctx context.Context, client *analytics.Client, period analytics.Period) ([]analytics.Row, error) {
	return client.FetchMostVisitedPages(ctx, period, analytics.Limit(20))
}
```

The function returns rows with `fullPageUrl`, `pageTitle` and `screenPageViews`.

### Top referrers

```go
func topReferrers(ctx context.Context, client *analytics.Client, period analytics.Period) ([]analytics.Row, error) {
	return client.FetchTopReferrers(ctx, period)
}
```

The function returns rows with `screenPageViews` and `pageReferrer`.

### User types

```go
func userTypes(ctx context.Context, client *analytics.Client, period analytics.Period) ([]analytics.Row, error) {
	return client.FetchUserTypes(ctx, period)
}
```

The function returns rows with `activeUsers` and `newVsReturning`, with values such as `new` or `returning`.

### Top browsers

```go
func topBrowsers(ctx context.Context, client *analytics.Client, period analytics.Period) ([]analytics.Row, error) {
	return client.FetchTopBrowsers(ctx, period)
}
```

The function returns rows with `screenPageViews` and `browser`.

### Top countries

```go
func topCountries(ctx context.Context, client *analytics.Client, period analytics.Period) ([]analytics.Row, error) {
	return client.FetchTopCountries(ctx, period)
}
```

The function returns rows with `screenPageViews` and `country`.

### Top operating systems

```go
func topOperatingSystems(ctx context.Context, client *analytics.Client, period analytics.Period) ([]analytics.Row, error) {
	return client.FetchTopOperatingSystems(ctx, period)
}
```

The function returns rows with `screenPageViews` and `operatingSystem`.

### All other Google Analytics queries

For all other queries use `Get`:

```go
func customQuery(ctx context.Context, client *analytics.Client, period analytics.Period) ([]analytics.Row, error) {
	return client.Get(ctx, period, analytics.Query{
		Metrics:    []string{"activeUsers", "screenPageViews"},
		Dimensions: []string{"country", "city"},
		Limit:      100,
		Offset:     20,
		OrderBy: []*analyticsdata.OrderBy{
			analytics.DimensionOrder("city", false),
			analytics.MetricOrder("screenPageViews", true),
		},
		KeepEmptyRows: true,
	})
}
```

Import `google.golang.org/api/analyticsdata/v1beta` as `analyticsdata` for Google types.

- `Metrics` lists the [metrics](https://developers.google.com/analytics/devguides/reporting/data/v1/api-schema#metrics) to retrieve.
- `Dimensions` lists the [dimensions](https://developers.google.com/analytics/devguides/reporting/data/v1/api-schema#dimensions) to group by.
- `Limit` is the maximum number of results to return. Zero defaults to 10.
- `Offset` defaults to zero. Use it with `Limit` for pagination.
- `OrderBy` lists sorting rules in precedence order. `true` means descending.
- `KeepEmptyRows` includes rows with all-zero metrics if a filter does not remove them.

Named reports accept `analytics.Limit(n)`, `analytics.Offset(n)` and any `func(*analytics.Query)` callback, so filters and order rules are customizable there too.

`DimensionFilter` and `MetricFilter` accept Google's complete `FilterExpression` type, including nested AND/OR/NOT groups. Dimension filters run before aggregation. Metric filters act after aggregation, like SQL's HAVING clause.

```go
func filteredQuery() analytics.Query {
	query := analytics.Query{Metrics: []string{"eventCount"}}
	query.DimensionFilter = &analyticsdata.FilterExpression{
		Filter: &analyticsdata.Filter{
			FieldName:    "eventName",
			StringFilter: &analyticsdata.StringFilter{MatchType: "EXACT", Value: "click"},
		},
	}
	query.MetricFilter = &analyticsdata.FilterExpression{
		Filter: &analyticsdata.Filter{
			FieldName: "eventCount",
			NumericFilter: &analyticsdata.NumericFilter{
				Operation: "GREATER_THAN",
				Value:     &analyticsdata.NumericValue{Int64Value: 3},
			},
		},
	}
	return query
}
```

Known counts become `int64` values and `date` becomes a `time.Time`. Other values remain strings.

## Realtime reports

```go
func realtime(ctx context.Context, client *analytics.Client) ([]analytics.Row, error) {
	return client.GetRealtime(ctx,
		analytics.MinuteRange{StartMinutesAgo: 29, EndMinutesAgo: 0},
		analytics.Query{Metrics: []string{"activeUsers"}, Dimensions: []string{"country"}},
	)
}
```

Minutes are inclusive, from the older start to the newer end. High-level realtime queries require `0 <= end <= start <= 29` for standard properties. They support filters, order and a limit, but reject offsets and `KeepEmptyRows` rather than silently ignoring them. Use a short cache lifetime or disable caching when freshness matters.

## Switching properties

```go
func anotherProperty(client *analytics.Client) (*analytics.Client, error) {
	return client.WithPropertyID("987654321")
}
```

This returns a client for the other property without changing the original client.

## Raw Google requests

Use `RunReport` or `RunRealtimeReport` for Google options beyond the high-level
interface. They take Google's request structs and return Google's response structs.
`AnalyticsService()` gives you the underlying SDK service. Calls directly on it
bypass the package's caching and value conversion.
