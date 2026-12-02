package analytics

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	data "google.golang.org/api/analyticsdata/v1beta"
)

// Query describes a custom report. A zero Limit means ten rows.
type Query struct {
	Metrics         []string
	Dimensions      []string
	Limit           int64
	Offset          int64
	OrderBy         []*data.OrderBy
	DimensionFilter *data.FilterExpression
	MetricFilter    *data.FilterExpression
	KeepEmptyRows   bool
}

// ReportOption customizes a named report, including pagination, filters and ordering.
type ReportOption func(*Query)

// Limit sets the maximum rows in one request. Standard reports support up to 250,000.
func Limit(n int64) ReportOption { return func(q *Query) { q.Limit = n } }

// Offset sets the zero-based starting row of a standard report.
func Offset(n int64) ReportOption { return func(q *Query) { q.Offset = n } }

// DimensionOrder sorts by a dimension, ascending unless descending is true.
func DimensionOrder(name string, descending bool) *data.OrderBy {
	return &data.OrderBy{Dimension: &data.DimensionOrderBy{DimensionName: name}, Desc: descending}
}

// MetricOrder sorts by a metric, ascending unless descending is true.
func MetricOrder(name string, descending bool) *data.OrderBy {
	return &data.OrderBy{Metric: &data.MetricOrderBy{MetricName: name}, Desc: descending}
}

func (q Query) request() (*data.RunReportRequest, error) {
	if q.Limit == 0 {
		q.Limit = 10
	}
	if q.Limit < 1 || q.Limit > 250000 || q.Offset < 0 {
		return nil, errors.New("analytics: limit must be 1 through 250000 and offset must be nonnegative")
	}
	if len(q.Metrics) == 0 {
		return nil, errors.New("analytics: at least one metric is required")
	}
	r := &data.RunReportRequest{Limit: q.Limit, Offset: q.Offset, OrderBys: q.OrderBy, DimensionFilter: q.DimensionFilter, MetricFilter: q.MetricFilter, KeepEmptyRows: q.KeepEmptyRows}
	seen := make(map[string]bool)
	for _, name := range q.Dimensions {
		if name == "" || seen[name] {
			return nil, errors.New("analytics: column names must be nonempty and unique")
		}
		seen[name] = true
		r.Dimensions = append(r.Dimensions, &data.Dimension{Name: name})
	}
	for _, name := range q.Metrics {
		if name == "" || seen[name] {
			return nil, errors.New("analytics: column names must be nonempty and unique")
		}
		seen[name] = true
		r.Metrics = append(r.Metrics, &data.Metric{Name: name})
	}
	return r, nil
}

// Get returns one page of a custom standard report.
func (c *Client) Get(ctx context.Context, period Period, query Query) ([]Row, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if c.fake != nil {
		return cloneRows(*c.fake), nil
	}
	if _, err := checkedPeriod(period.StartDate, period.EndDate); err != nil {
		return nil, err
	}
	r, err := query.request()
	if err != nil {
		return nil, err
	}
	r.DateRanges = []*data.DateRange{period.DateRange()}
	response, err := c.RunReport(ctx, r)
	if err != nil {
		return nil, err
	}
	return c.rows(r.Dimensions, r.Metrics, response.Rows)
}

// GetRealtime rejects offsets and empty-row options, which GA4 realtime does not support.
func (c *Client) GetRealtime(ctx context.Context, minutes MinuteRange, query Query) ([]Row, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if c.fake != nil {
		return cloneRows(*c.fake), nil
	}
	if err := minutes.validate(); err != nil {
		return nil, err
	}
	if query.Offset != 0 || query.KeepEmptyRows {
		return nil, errors.New("analytics: realtime does not support offsets or keep-empty-rows")
	}
	r, err := query.request()
	if err != nil {
		return nil, err
	}
	request := &data.RunRealtimeReportRequest{
		Metrics: r.Metrics, Dimensions: r.Dimensions, Limit: r.Limit,
		OrderBys: r.OrderBys, DimensionFilter: r.DimensionFilter, MetricFilter: r.MetricFilter,
		MinuteRanges: []*data.MinuteRange{{StartMinutesAgo: minutes.StartMinutesAgo, EndMinutesAgo: minutes.EndMinutesAgo}},
	}
	response, err := c.RunRealtimeReport(ctx, request)
	if err != nil {
		return nil, err
	}
	return c.rows(r.Dimensions, r.Metrics, response.Rows)
}

// RunReport executes and caches a raw Google request for this client's property.
// It preserves all SDK options and response metadata without casting values.
func (c *Client) RunReport(ctx context.Context, request *data.RunReportRequest) (*data.RunReportResponse, error) {
	if request == nil {
		return nil, errors.New("analytics: report request is nil")
	}
	if err := c.validate(); err != nil {
		return nil, err
	}
	service, err := c.AnalyticsService()
	if err != nil {
		return nil, err
	}
	body, err := c.cached(ctx, "runReport", request, func(ctx context.Context) ([]byte, error) {
		response, err := service.Properties.RunReport("properties/"+c.cfg.PropertyID, request).Context(ctx).Do()
		if err != nil {
			return nil, fmt.Errorf("analytics: run report: %w", err)
		}
		return json.Marshal(response)
	})
	if err != nil {
		return nil, err
	}
	var response data.RunReportResponse
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, fmt.Errorf("analytics: decode report: %w", err)
	}
	return &response, nil
}

// RunRealtimeReport is the raw realtime counterpart of RunReport.
func (c *Client) RunRealtimeReport(ctx context.Context, request *data.RunRealtimeReportRequest) (*data.RunRealtimeReportResponse, error) {
	if request == nil {
		return nil, errors.New("analytics: realtime report request is nil")
	}
	if err := c.validate(); err != nil {
		return nil, err
	}
	service, err := c.AnalyticsService()
	if err != nil {
		return nil, err
	}
	body, err := c.cached(ctx, "runRealtimeReport", request, func(ctx context.Context) ([]byte, error) {
		response, err := service.Properties.RunRealtimeReport("properties/"+c.cfg.PropertyID, request).Context(ctx).Do()
		if err != nil {
			return nil, fmt.Errorf("analytics: run realtime report: %w", err)
		}
		return json.Marshal(response)
	})
	if err != nil {
		return nil, err
	}
	var response data.RunRealtimeReportResponse
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, fmt.Errorf("analytics: decode realtime report: %w", err)
	}
	return &response, nil
}

func (c *Client) named(ctx context.Context, period Period, q Query, options []ReportOption) ([]Row, error) {
	for _, option := range options {
		option(&q)
	}
	return c.Get(ctx, period, q)
}

// FetchVisitorsAndPageViews groups activeUsers and screenPageViews by pageTitle.
func (c *Client) FetchVisitorsAndPageViews(ctx context.Context, period Period, options ...ReportOption) ([]Row, error) {
	return c.named(ctx, period, Query{Metrics: []string{"activeUsers", "screenPageViews"}, Dimensions: []string{"pageTitle"}, Limit: 10}, options)
}

// FetchVisitorsAndPageViewsByDate groups page titles by date, newest first.
func (c *Client) FetchVisitorsAndPageViewsByDate(ctx context.Context, period Period, options ...ReportOption) ([]Row, error) {
	return c.named(ctx, period, Query{Metrics: []string{"activeUsers", "screenPageViews"}, Dimensions: []string{"pageTitle", "date"}, Limit: 10, OrderBy: []*data.OrderBy{DimensionOrder("date", true)}}, options)
}

// FetchTotalVisitorsAndPageViews groups counts by date, newest first.
// Daily active user counts are not additive across the period.
func (c *Client) FetchTotalVisitorsAndPageViews(ctx context.Context, period Period, options ...ReportOption) ([]Row, error) {
	return c.named(ctx, period, Query{Metrics: []string{"activeUsers", "screenPageViews"}, Dimensions: []string{"date"}, Limit: 20, OrderBy: []*data.OrderBy{DimensionOrder("date", true)}}, options)
}

// FetchMostVisitedPages groups pageviews by title and full URL, most viewed first.
func (c *Client) FetchMostVisitedPages(ctx context.Context, period Period, options ...ReportOption) ([]Row, error) {
	return c.named(ctx, period, Query{Metrics: []string{"screenPageViews"}, Dimensions: []string{"pageTitle", "fullPageUrl"}, Limit: 20, OrderBy: []*data.OrderBy{MetricOrder("screenPageViews", true)}}, options)
}

// FetchTopReferrers ranks pageReferrer by screenPageViews.
func (c *Client) FetchTopReferrers(ctx context.Context, period Period, options ...ReportOption) ([]Row, error) {
	return c.named(ctx, period, Query{Metrics: []string{"screenPageViews"}, Dimensions: []string{"pageReferrer"}, Limit: 20, OrderBy: []*data.OrderBy{MetricOrder("screenPageViews", true)}}, options)
}

// FetchUserTypes groups activeUsers by newVsReturning.
func (c *Client) FetchUserTypes(ctx context.Context, period Period, options ...ReportOption) ([]Row, error) {
	return c.named(ctx, period, Query{Metrics: []string{"activeUsers"}, Dimensions: []string{"newVsReturning"}, Limit: 10}, options)
}

// FetchTopBrowsers ranks browsers by screenPageViews.
func (c *Client) FetchTopBrowsers(ctx context.Context, period Period, options ...ReportOption) ([]Row, error) {
	return c.named(ctx, period, Query{Metrics: []string{"screenPageViews"}, Dimensions: []string{"browser"}, Limit: 10, OrderBy: []*data.OrderBy{MetricOrder("screenPageViews", true)}}, options)
}

// FetchTopCountries ranks countries by screenPageViews.
func (c *Client) FetchTopCountries(ctx context.Context, period Period, options ...ReportOption) ([]Row, error) {
	return c.named(ctx, period, Query{Metrics: []string{"screenPageViews"}, Dimensions: []string{"country"}, Limit: 10, OrderBy: []*data.OrderBy{MetricOrder("screenPageViews", true)}}, options)
}

// FetchTopOperatingSystems ranks operatingSystem by screenPageViews.
func (c *Client) FetchTopOperatingSystems(ctx context.Context, period Period, options ...ReportOption) ([]Row, error) {
	return c.named(ctx, period, Query{Metrics: []string{"screenPageViews"}, Dimensions: []string{"operatingSystem"}, Limit: 10, OrderBy: []*data.OrderBy{MetricOrder("screenPageViews", true)}}, options)
}
