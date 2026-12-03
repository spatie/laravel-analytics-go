package analytics_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	analytics "github.com/spatie/laravel-analytics-go"
	data "google.golang.org/api/analyticsdata/v1beta"
	"google.golang.org/api/googleapi"
	"google.golang.org/api/option"
)

func service(t *testing.T, handler http.HandlerFunc) *data.Service {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	svc, err := data.NewService(t.Context(), option.WithHTTPClient(server.Client()), option.WithEndpoint(server.URL+"/"))
	if err != nil {
		t.Fatal(err)
	}
	return svc
}

func client(t *testing.T, svc *data.Service, configure ...func(*analytics.Config)) *analytics.Client {
	t.Helper()
	cfg := analytics.Config{PropertyID: "1234567", Service: svc}
	for _, change := range configure {
		change(&cfg)
	}
	c, err := analytics.NewClient(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func period(t *testing.T) analytics.Period {
	t.Helper()
	p, err := analytics.Days(7, time.Date(2026, 12, 2, 13, 4, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestNamedReportsPreservePHPColumnsAndOrdering(t *testing.T) {
	type fetch func(*analytics.Client, context.Context, analytics.Period, ...analytics.ReportOption) ([]analytics.Row, error)
	for _, test := range []struct {
		name       string
		fetch      fetch
		metrics    string
		dimensions string
		limit      int64
		order      string
	}{
		{"visitors", (*analytics.Client).FetchVisitorsAndPageViews, "activeUsers,screenPageViews", "pageTitle", 10, ""},
		{"visitors by date", (*analytics.Client).FetchVisitorsAndPageViewsByDate, "activeUsers,screenPageViews", "pageTitle,date", 10, "date"},
		{"daily totals", (*analytics.Client).FetchTotalVisitorsAndPageViews, "activeUsers,screenPageViews", "date", 20, "date"},
		{"pages", (*analytics.Client).FetchMostVisitedPages, "screenPageViews", "pageTitle,fullPageUrl", 20, "screenPageViews"},
		{"referrers", (*analytics.Client).FetchTopReferrers, "screenPageViews", "pageReferrer", 20, "screenPageViews"},
		{"user types", (*analytics.Client).FetchUserTypes, "activeUsers", "newVsReturning", 10, ""},
		{"browsers", (*analytics.Client).FetchTopBrowsers, "screenPageViews", "browser", 10, "screenPageViews"},
		{"countries", (*analytics.Client).FetchTopCountries, "screenPageViews", "country", 10, "screenPageViews"},
		{"operating systems", (*analytics.Client).FetchTopOperatingSystems, "screenPageViews", "operatingSystem", 10, "screenPageViews"},
	} {
		t.Run(test.name, func(t *testing.T) {
			var request data.RunReportRequest
			svc := service(t, func(w http.ResponseWriter, r *http.Request) {
				if r.Method != "POST" || r.URL.Path != "/v1beta/properties/1234567:runReport" {
					t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
				}
				if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
					t.Error(err)
				}
				fmt.Fprint(w, `{}`)
			})
			c := client(t, svc)
			rows, err := test.fetch(c, t.Context(), period(t))
			if err != nil || len(rows) != 0 {
				t.Fatalf("empty response = %v, %v", rows, err)
			}
			metrics, dimensions := []string{}, []string{}
			for _, m := range request.Metrics {
				metrics = append(metrics, m.Name)
			}
			for _, d := range request.Dimensions {
				dimensions = append(dimensions, d.Name)
			}
			if strings.Join(metrics, ",") != test.metrics || strings.Join(dimensions, ",") != test.dimensions || request.Limit != test.limit || request.Offset != 0 {
				t.Fatalf("unexpected report: %+v", request)
			}
			if len(request.DateRanges) != 1 || request.DateRanges[0].StartDate != "2026-11-25" || request.DateRanges[0].EndDate != "2026-12-02" {
				t.Fatalf("date ranges: %+v", request.DateRanges)
			}
			if test.order == "" {
				if len(request.OrderBys) != 0 {
					t.Fatalf("unexpected ordering: %v", request.OrderBys)
				}
			} else {
				if len(request.OrderBys) != 1 || !request.OrderBys[0].Desc {
					t.Fatalf("expected descending order: %v", request.OrderBys)
				}
				order := request.OrderBys[0]
				if test.order == "date" && (order.Dimension == nil || order.Dimension.DimensionName != "date") || test.order != "date" && (order.Metric == nil || order.Metric.MetricName != test.order) {
					t.Fatalf("wrong order column: %+v", order)
				}
			}
			_, err = test.fetch(c, t.Context(), period(t), analytics.Limit(3), analytics.Offset(11))
			if err != nil || request.Limit != 3 || request.Offset != 11 {
				t.Fatalf("pagination override = %+v, %v", request, err)
			}
		})
	}
}

func TestCustomAndRealtimeReports(t *testing.T) {
	var standard data.RunReportRequest
	var realtime data.RunRealtimeReportRequest
	svc := service(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, ":runRealtimeReport") {
			if err := json.NewDecoder(r.Body).Decode(&realtime); err != nil {
				t.Error(err)
			}
		} else if err := json.NewDecoder(r.Body).Decode(&standard); err != nil {
			t.Error(err)
		}
		fmt.Fprint(w, `{"rows":[{"dimensionValues":[{"value":"20240229"},{"value":"(not set)"}],"metricValues":[{"value":"73"},{"value":"0.25"}]}]}`)
	})
	c := client(t, svc)
	filter := &data.FilterExpression{Filter: &data.Filter{FieldName: "country", StringFilter: &data.StringFilter{MatchType: "EXACT", Value: "Belgium"}}}
	metricFilter := &data.FilterExpression{Filter: &data.Filter{FieldName: "activeUsers", NumericFilter: &data.NumericFilter{Operation: "GREATER_THAN", Value: &data.NumericValue{Int64Value: 3}}}}
	query := analytics.Query{
		Metrics: []string{"activeUsers", "bounceRate"}, Dimensions: []string{"date", "country"}, Limit: 17, Offset: 4,
		DimensionFilter: filter, MetricFilter: metricFilter, KeepEmptyRows: true,
		OrderBy: []*data.OrderBy{analytics.DimensionOrder("date", false), analytics.MetricOrder("activeUsers", true)},
	}
	rows, err := c.Get(t.Context(), period(t), query)
	want := []analytics.Row{{"date": time.Date(2024, 2, 29, 0, 0, 0, 0, time.UTC), "country": "(not set)", "activeUsers": int64(73), "bounceRate": "0.25"}}
	if err != nil || !reflect.DeepEqual(rows, want) {
		t.Fatalf("rows = %#v, %v", rows, err)
	}
	if standard.Limit != 17 || standard.Offset != 4 || !standard.KeepEmptyRows || !reflect.DeepEqual(standard.DimensionFilter, filter) || !reflect.DeepEqual(standard.MetricFilter, metricFilter) || !reflect.DeepEqual(standard.OrderBys, query.OrderBy) {
		t.Fatalf("lost query options: %+v", standard)
	}
	query.Offset, query.KeepEmptyRows = 0, false
	rows, err = c.GetRealtime(t.Context(), analytics.MinuteRange{StartMinutesAgo: 23, EndMinutesAgo: 4}, query)
	if err != nil || !reflect.DeepEqual(rows, want) {
		t.Fatalf("realtime = %#v, %v", rows, err)
	}
	if len(realtime.MinuteRanges) != 1 || realtime.MinuteRanges[0].StartMinutesAgo != 23 || realtime.MinuteRanges[0].EndMinutesAgo != 4 || realtime.Limit != 17 || !reflect.DeepEqual(realtime.MetricFilter, metricFilter) || !reflect.DeepEqual(realtime.DimensionFilter, filter) || !reflect.DeepEqual(realtime.OrderBys, query.OrderBy) {
		t.Fatalf("lost realtime options: %+v", realtime)
	}
}

func TestCastingAndFailures(t *testing.T) {
	for _, response := range []string{
		`{"rows":[{"dimensionValues":[],"metricValues":[{"value":"1"}]}]}`,
		`{"rows":[null]}`,
		`{"rows":[{"dimensionValues":[null],"metricValues":[{"value":"1"}]}]}`,
		`{"rows":[{"dimensionValues":[{"value":"Ghent"}],"metricValues":[null]}]}`,
		`{"rows":[{"dimensionValues":[{"value":"Ghent"}],"metricValues":[{"value":"-1"}]}]}`,
		`{"rows":[{"dimensionValues":[{"value":"Ghent"}],"metricValues":[{"value":"not a count"}]}]}`,
		`not json`,
	} {
		t.Run(response, func(t *testing.T) {
			c := client(t, service(t, func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, response) }))
			if rows, err := c.Get(t.Context(), period(t), analytics.Query{Metrics: []string{"activeUsers"}, Dimensions: []string{"city"}}); err == nil || rows != nil {
				t.Fatalf("malformed report = %#v, %v", rows, err)
			}
		})
	}
	for _, metric := range []string{"visitors", "pageViews", "activeUsers", "newUsers", "screenPageViews", "active1DayUsers", "active7DayUsers", "active28DayUsers"} {
		value, err := analytics.CastValue(metric, "42")
		if value != int64(42) || err != nil {
			t.Fatalf("cast %s = %v, %v", metric, value, err)
		}
	}
	if _, err := analytics.CastValue("date", "20230229"); err == nil {
		t.Fatal("invalid calendar date accepted")
	}
	svc := service(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		fmt.Fprint(w, `{"error":{"code":403,"message":"No property access","status":"PERMISSION_DENIED"}}`)
	})
	c := client(t, svc)
	_, err := c.FetchMostVisitedPages(t.Context(), period(t))
	var apiError *googleapi.Error
	if !errors.As(err, &apiError) || apiError.Code != 403 || apiError.Message != "No property access" {
		t.Fatalf("API error lost: %v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := c.FetchMostVisitedPages(ctx, period(t)); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation = %v", err)
	}
}

func TestInvalidQueriesFailBeforeIO(t *testing.T) {
	c := client(t, service(t, func(w http.ResponseWriter, r *http.Request) { t.Error("unexpected HTTP request") }))
	for _, query := range []analytics.Query{
		{}, {Metrics: []string{""}}, {Metrics: []string{"activeUsers"}, Limit: -1},
		{Metrics: []string{"activeUsers"}, Limit: 250001}, {Metrics: []string{"activeUsers"}, Offset: -1},
		{Metrics: []string{"activeUsers"}, Dimensions: []string{"activeUsers"}},
	} {
		if _, err := c.Get(t.Context(), period(t), query); err == nil {
			t.Fatalf("accepted query: %+v", query)
		}
	}
	for _, minutes := range []analytics.MinuteRange{{StartMinutesAgo: 30}, {StartMinutesAgo: 2, EndMinutesAgo: 3}, {EndMinutesAgo: -1}} {
		if _, err := c.GetRealtime(t.Context(), minutes, analytics.Query{Metrics: []string{"activeUsers"}}); err == nil {
			t.Fatalf("accepted minutes: %+v", minutes)
		}
	}
	for _, query := range []analytics.Query{{Metrics: []string{"activeUsers"}, Offset: 1}, {Metrics: []string{"activeUsers"}, KeepEmptyRows: true}} {
		if _, err := c.GetRealtime(t.Context(), analytics.MinuteRange{StartMinutesAgo: 29}, query); err == nil {
			t.Fatal("accepted unsupported realtime options")
		}
	}
}

func ExampleDays() {
	today := time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)
	period, _ := analytics.Days(7, today)
	fmt.Println(period.DateRange().StartDate, period.DateRange().EndDate)
	// Output: 2026-11-25 2026-12-02
}

func TestCalendarPeriods(t *testing.T) {
	brussels, err := time.LoadLocation("Europe/Brussels")
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name  string
		make  func(int, time.Time) (analytics.Period, error)
		n     int
		today time.Time
		start string
	}{
		{"leap month", analytics.Months, 1, time.Date(2024, 3, 31, 19, 0, 0, 0, brussels), "2024-02-29"},
		{"non leap month", analytics.Months, 1, time.Date(2023, 3, 31, 0, 0, 0, 0, brussels), "2023-02-28"},
		{"leap year", analytics.Years, 1, time.Date(2024, 2, 29, 0, 0, 0, 0, brussels), "2023-02-28"},
		{"DST", analytics.Days, 1, time.Date(2024, 4, 1, 16, 0, 0, 0, brussels), "2024-03-31"},
		{"today", analytics.Days, 0, time.Date(2026, 12, 2, 9, 0, 0, 0, brussels), "2026-12-02"},
	} {
		t.Run(test.name, func(t *testing.T) {
			p, err := test.make(test.n, test.today)
			if err != nil || p.DateRange().StartDate != test.start || p.EndDate.Hour() != 0 || p.StartDate.Location() != brussels {
				t.Fatalf("period = %+v, %v", p, err)
			}
			if _, err := test.make(-1, test.today); err == nil {
				t.Fatal("negative period accepted")
			}
		})
	}
	if _, err := analytics.Create(time.Now(), time.Time{}); err == nil {
		t.Fatal("reversed range accepted")
	}
	if _, err := analytics.Years(9999, time.Now()); err == nil {
		t.Fatal("calendar underflow accepted")
	}
}
