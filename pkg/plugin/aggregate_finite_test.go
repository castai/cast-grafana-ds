package plugin

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
)

func TestIntradayCostRejectsNonFiniteAggregation(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/cost-reports/organization/daily-cost":
			_, _ = fmt.Fprint(w, `{"items":[{"clusterId":"cluster-1"}]}`)
		case "/v1/kubernetes/external-clusters":
			_, _ = fmt.Fprint(w, `{"items":[]}`)
		case "/v1/cost-reports/clusters/cluster-1/cost":
			_, _ = fmt.Fprint(w, `{"summary":{"totalCost":"1e308"},"items":[{"timestamp":"2026-11-20T00:00:00Z","costOnDemand":"1e308","costSpot":"1e308"}]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	ds := Datasource{host: server.URL, organizationID: "test-org", apiKey: "test-key", client: server.Client()}
	start := time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC)
	_, status, err := ds.fetchIntradayCost(context.Background(), 2*time.Hour, reportParams(start, start.Add(2*time.Hour), false))
	if err == nil || status != backend.StatusBadGateway {
		t.Fatalf("status = %v, error = %v; want controlled aggregate error", status, err)
	}
	if !backend.IsDownstreamError(err) {
		t.Fatalf("aggregate error is not downstream: %v", err)
	}
}

func TestCostChangeRejectsNonFinitePercentage(t *testing.T) {
	start := time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/cost-reports/organization/daily-cost":
			_, _ = fmt.Fprint(w, `{"items":[{"clusterId":"cluster-1"}]}`)
		case "/v1/kubernetes/external-clusters":
			_, _ = fmt.Fprint(w, `{"items":[]}`)
		case "/v1/cost-reports/clusters/cluster-1/cost":
			value := "1e308"
			if r.URL.Query().Get("startTime") != start.Format(time.RFC3339) {
				value = "-1e308"
			}
			_, _ = fmt.Fprintf(w, `{"summary":{"totalCost":%q},"items":[{"timestamp":"2026-11-20T00:00:00Z","costOnDemand":"1"}]}`, value)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	ds := Datasource{host: server.URL, organizationID: "test-org", apiKey: "test-key", client: server.Client()}
	params := reportParams(start, start.Add(2*time.Hour), false)
	_, status, err := ds.loadCostChange(context.Background(), 2*time.Hour, params)
	if err == nil || status != backend.StatusBadGateway {
		t.Fatalf("status = %v, error = %v; want controlled percentage error", status, err)
	}
	if !backend.IsDownstreamError(err) || !strings.Contains(err.Error(), "aggregat") {
		t.Fatalf("unexpected percentage error: %v", err)
	}
}
