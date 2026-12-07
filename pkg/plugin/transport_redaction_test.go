package plugin

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
)

type transportErrorRoundTripper struct{ err error }

func (t transportErrorRoundTripper) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, t.err
}

func TestTransportErrorRedactsURLAndPreservesCause(t *testing.T) {
	cause := errors.New("test transport failure")
	ds := Datasource{
		host:   "https://tenant-host-marker.invalid",
		apiKey: "test-key",
		client: &http.Client{Transport: transportErrorRoundTripper{err: cause}},
	}
	_, err := ds.fetch(context.Background(), http.MethodGet, "/v2/audit/events", url.Values{
		"filter.search": {"customer-namespace/marker"},
		"page.cursor":   {"opaque-cursor/marker"},
	}, &map[string]any{})
	if err == nil || !errors.Is(err, cause) {
		t.Fatalf("error = %v; want original root cause", err)
	}
	for _, marker := range []string{
		"tenant-host-marker.invalid",
		"customer-namespace/marker",
		"customer-namespace%2Fmarker",
		"opaque-cursor/marker",
		"opaque-cursor%2Fmarker",
	} {
		if strings.Contains(err.Error(), marker) {
			t.Errorf("transport error contains %q: %s", marker, err)
		}
	}
}

func TestCheckHealthTransportErrorRedactsURL(t *testing.T) {
	cause := errors.New("test health transport failure")
	ds := Datasource{
		host:   "https://health-host-marker.invalid",
		apiKey: "test-key",
		client: &http.Client{Transport: transportErrorRoundTripper{err: cause}},
	}
	result, err := ds.CheckHealth(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != backend.HealthStatusError || result.ErrorSource != backend.ErrorSourceDownstream {
		t.Fatalf("unexpected health result: %+v", result)
	}
	if !strings.Contains(result.Message, cause.Error()) {
		t.Fatalf("health message lost transport cause: %s", result.Message)
	}
	if strings.Contains(result.Message, "health-host-marker.invalid") {
		t.Fatalf("health message contains host: %s", result.Message)
	}
}

func TestQueryDataTransportErrorRedactsURL(t *testing.T) {
	cause := errors.New("test panel transport failure")
	ds := Datasource{
		host:   "https://panel-host-marker.invalid",
		apiKey: "test-key",
		client: &http.Client{Transport: transportErrorRoundTripper{err: cause}},
	}
	start := time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC)
	response, err := ds.QueryData(context.Background(), &backend.QueryDataRequest{Queries: []backend.DataQuery{{
		RefID:     "A",
		JSON:      []byte(`{"queryType":"auditEvents","namespace":"panel-customer-marker"}`),
		TimeRange: backend.TimeRange{From: start, To: start.Add(time.Hour)},
	}}})
	if err != nil {
		t.Fatal(err)
	}
	result := response.Responses["A"]
	if result.Error == nil || result.ErrorSource != backend.ErrorSourceDownstream {
		t.Fatalf("unexpected query response: %+v", result)
	}
	for _, marker := range []string{"panel-host-marker.invalid", "panel-customer-marker"} {
		if strings.Contains(result.Error.Error(), marker) {
			t.Errorf("query error contains %q: %s", marker, result.Error)
		}
	}
}
