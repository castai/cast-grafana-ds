package plugin

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
)

func TestOrganizationCostQueries(t *testing.T) {
	start := time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC)
	end := start.AddDate(0, 0, 2)
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		if r.Method != "GET" || r.URL.Path != costReportPath || r.Header.Get("X-API-Key") != "test-key" {
			t.Errorf("unexpected method, path, or authentication header")
		}
		if q := r.URL.Query(); q.Get("startTime") != start.Format(time.RFC3339) ||
			q.Get("endTime") != end.Format(time.RFC3339) || q.Get("useListingPrices") != "true" {
			t.Errorf("unexpected report parameters: %v", q)
		}
		_, _ = io.WriteString(w, `{
			"summary":{"totalCost":"3.25","storageCost":null},
			"clusters":[{"clusterId":"cluster-1","clusterName":"test","summary":{"totalCost":"3.25"}}],
			"totalDailyCost":[{"timestamp":"2026-11-21T00:00:00Z","value":"1.25"},{"timestamp":"2026-11-20T00:00:00Z","value":"2"}]
		}`)
	}))
	defer server.Close()
	ds := Datasource{host: server.URL, apiKey: "test-key", client: server.Client()}

	req := &backend.QueryDataRequest{}
	for _, report := range []string{"dailyCost", "costSummary", "clusterCost", "unsupported"} {
		req.Queries = append(req.Queries, backend.DataQuery{
			RefID: report, JSON: []byte(`{"queryType":"` + report + `","useListingPrices":true}`),
			TimeRange: backend.TimeRange{From: start, To: end},
		})
	}
	response, err := ds.QueryData(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	if requests != 1 {
		t.Fatalf("expected one shared request, got %d", requests)
	}
	for report, rows := range map[string]int{"dailyCost": 2, "costSummary": 1, "clusterCost": 1} {
		result := response.Responses[report]
		if result.Error != nil || len(result.Frames) != 1 || result.Frames[0].Rows() != rows {
			t.Fatalf("unexpected %s response: %+v", report, result)
		}
	}
	daily := response.Responses["dailyCost"].Frames[0]
	if got := daily.Fields[0].At(0).(time.Time); !got.Equal(start) {
		t.Errorf("first daily bucket = %s, want %s", got, start)
	}
	if got := daily.Fields[1].At(0).(*float64); got == nil || *got != 2 {
		t.Errorf("first daily cost should be 2")
	}
	summary := response.Responses["costSummary"].Frames[0]
	if got := summary.Fields[3].At(0).(*float64); got != nil {
		t.Errorf("missing storage cost should remain null")
	}
	if result := response.Responses["unsupported"]; result.Status != backend.StatusBadRequest {
		t.Errorf("unsupported report status = %v", result.Status)
	}
}

func TestAllocationCostClusterFilter(t *testing.T) {
	start := time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC)
	end := start.AddDate(0, 0, 2)
	const clusterID = "11111111-1111-1111-1111-111111111111"
	for _, test := range []struct {
		name          string
		clusterID     string
		wantClusterID string
	}{
		{name: "all clusters"},
		{name: "selected cluster", clusterID: clusterID, wantClusterID: clusterID},
	} {
		t.Run(test.name, func(t *testing.T) {
			requests := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests++
				if r.Method != http.MethodGet || r.URL.Path != "/v1/cost-reports/allocation-group-summaries" {
					t.Errorf("unexpected allocation request: %s %s", r.Method, r.URL.Path)
				}
				query := r.URL.Query()
				clusterIDs, present := query["clusterIds"]
				if test.wantClusterID == "" && present {
					t.Errorf("clusterIds should be absent for all clusters: %v", query)
				}
				if test.wantClusterID != "" && (len(clusterIDs) != 1 || clusterIDs[0] != test.wantClusterID) {
					t.Errorf("clusterIds = %v, want [%s]", clusterIDs, test.wantClusterID)
				}
				if query.Get("startTime") != start.Format(time.RFC3339) || query.Get("endTime") != end.Format(time.RFC3339) {
					t.Errorf("unexpected report time range: %v", query)
				}
				_, _ = io.WriteString(w, `{"items":[{"groupId":"group-1","groupName":"database","summary":{"totalCostOnDemand":"12.5","totalCostSpot":"3.25","totalCostSpotFallback":"1.5","workloadCount":"7"}}]}`)
			}))
			defer server.Close()
			ds := Datasource{host: server.URL, apiKey: "test-key", client: server.Client()}
			response, err := ds.QueryData(context.Background(), &backend.QueryDataRequest{Queries: []backend.DataQuery{{
				RefID:     "A",
				JSON:      []byte(`{"queryType":"allocationCost","clusterId":"` + test.clusterID + `"}`),
				TimeRange: backend.TimeRange{From: start, To: end},
			}}})
			if err != nil {
				t.Fatal(err)
			}
			result := response.Responses["A"]
			if result.Error != nil || requests != 1 || len(result.Frames) != 1 || result.Frames[0].Rows() != 1 {
				t.Fatalf("unexpected allocation response: %+v, requests = %d", result, requests)
			}
			frame := result.Frames[0]
			if frame.Fields[0].At(0) != "database" || *frame.Fields[2].At(0).(*float64) != 12.5 || *frame.Fields[5].At(0).(*float64) != 7 {
				t.Error("allocation response did not preserve the API group costs and workload count")
			}
		})
	}
}

func TestNewDatasourceSandboxRegion(t *testing.T) {
	instance, err := NewDatasource(context.Background(), backend.DataSourceInstanceSettings{
		JSONData: []byte(`{"region":"sandbox"}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	if host := instance.(*Datasource).host; host != "https://api.dev-master.cast.ai" {
		t.Fatalf("Sandbox host = %q, want https://api.dev-master.cast.ai", host)
	}
}

func TestNewDatasourceHTTPClient(t *testing.T) {
	instance, err := NewDatasource(context.Background(), backend.DataSourceInstanceSettings{
		DecryptedSecureJSONData: map[string]string{"apiKey": "test-key"},
	})
	if err != nil {
		t.Fatal(err)
	}
	ds := instance.(*Datasource)
	if ds.client.Timeout != 30*time.Second {
		t.Fatalf("client timeout = %s, want 30s", ds.client.Timeout)
	}
	if err := ds.client.CheckRedirect(&http.Request{}, nil); err != http.ErrUseLastResponse {
		t.Fatalf("redirect error = %v, want %v", err, http.ErrUseLastResponse)
	}

	followed := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/redirect":
			http.Redirect(w, r, "/report", http.StatusFound)
		case "/report":
			followed = true
			_, _ = io.WriteString(w, `{}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	ds.host = server.URL

	var report map[string]any
	status, err := ds.fetch(context.Background(), http.MethodGet, "/redirect", nil, &report)
	if status != backend.StatusBadGateway || err == nil {
		t.Fatalf("redirect fetch returned status %v and error %v", status, err)
	}
	if followed {
		t.Fatal("client followed redirect")
	}
}
