package plugin

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/data"
)

const (
	adversarialClusterID = "11111111-1111-1111-1111-111111111111"
	adversarialOrgID     = "22222222-2222-2222-2222-222222222222"
)

func adversarialQueryFrame(t *testing.T, ds *Datasource, queryType string, fields map[string]string) *data.Frame {
	t.Helper()
	model := map[string]string{"queryType": queryType}
	for key, value := range fields {
		model[key] = value
	}
	queryJSON, err := json.Marshal(model)
	if err != nil {
		t.Fatal(err)
	}
	start := time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC)
	response, err := ds.QueryData(context.Background(), &backend.QueryDataRequest{Queries: []backend.DataQuery{{
		RefID: "A",
		JSON:  queryJSON,
		TimeRange: backend.TimeRange{
			From: start,
			To:   start.Add(24 * time.Hour),
		},
	}}})
	if err != nil {
		t.Fatal(err)
	}
	result := response.Responses["A"]
	if result.Error != nil {
		t.Fatalf("query failed: %v", result.Error)
	}
	if len(result.Frames) != 1 {
		t.Fatalf("frames = %d; want 1", len(result.Frames))
	}
	return result.Frames[0]
}

func TestWorkloadSpendChangeHonorsSelectedWorkload(t *testing.T) {
	const costs = `{"items":[` +
		`{"workloadName":"checkout","workloadType":"Deployment","namespace":"apps","cost":{"totalCost":"12.5","cpuCost":"7.25"}},` +
		`{"workloadName":"payments","workloadType":"StatefulSet","namespace":"apps","cost":{"totalCost":"99.75","cpuCost":"61.5"}}` +
		`]}`
	for _, test := range []struct {
		name         string
		workloadName string
		wantRows     int
	}{
		{name: "existing name and kind", workloadName: "checkout", wantRows: 1},
		{name: "nonexistent name", workloadName: "missing", wantRows: 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			type filterBody struct {
				Namespaces    []string `json:"namespaces"`
				WorkloadTypes []string `json:"workloadTypes"`
				WorkloadNames []string `json:"workloadNames"`
			}
			var requests []filterBody
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPost || r.URL.Path != "/v1/cost-reports/clusters/"+adversarialClusterID+"/workload-cost-summaries" {
					t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
					http.NotFound(w, r)
					return
				}
				var body filterBody
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Errorf("decode filter body: %v", err)
					http.Error(w, "invalid filter", http.StatusBadRequest)
					return
				}
				requests = append(requests, body)
				_, _ = io.WriteString(w, costs)
			}))
			defer server.Close()
			ds := Datasource{host: server.URL, apiKey: "test-key", client: server.Client()}
			frame := adversarialQueryFrame(t, &ds, "workloadSpendChange", map[string]string{
				"clusterId": adversarialClusterID, "namespace": "apps", "workloadKind": "Deployment", "workloadName": test.workloadName,
			})
			if frame.Rows() != test.wantRows {
				t.Errorf("rows = %d; want %d for selected workload %q", frame.Rows(), test.wantRows, test.workloadName)
			}
			if len(requests) != 2 {
				t.Fatalf("period requests = %d; want current and previous", len(requests))
			}
			for i, body := range requests {
				if len(body.Namespaces) != 1 || body.Namespaces[0] != "apps" {
					t.Errorf("request %d namespaces = %v; want [apps]", i+1, body.Namespaces)
				}
				if len(body.WorkloadTypes) != 1 || body.WorkloadTypes[0] != "Deployment" {
					t.Errorf("request %d workloadTypes = %v; want [Deployment]", i+1, body.WorkloadTypes)
				}
				if len(body.WorkloadNames) != 1 || body.WorkloadNames[0] != test.workloadName {
					t.Errorf("request %d workloadNames = %v; want [%s]", i+1, body.WorkloadNames, test.workloadName)
				}
			}
			if test.wantRows == 1 && frame.Rows() == 1 {
				if got := frame.Fields[0].At(0); got != "checkout" {
					t.Errorf("workload = %v; want checkout", got)
				}
				if got := frame.Fields[2].At(0); got != "Deployment" {
					t.Errorf("kind = %v; want Deployment", got)
				}
				if got := frame.Fields[3].At(0).(*float64); got == nil || *got != 12.5 {
					t.Errorf("current spend = %v; want 12.5", got)
				}
			}
		})
	}
}

func TestEstimatedWorkloadSavingsFetchesEveryPage(t *testing.T) {
	secondPageRequested := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		wantPath := "/reporting/v1beta/organizations/" + adversarialOrgID + "/workloads:runValueRealizationReport"
		if r.Method != http.MethodPost || r.URL.Path != wantPath {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
			return
		}
		if r.URL.Query().Get("page.cursor") == "second" {
			secondPageRequested = true
			_ = json.NewEncoder(w).Encode(map[string]any{"items": []map[string]any{{
				"namespace": "apps", "kind": "Deployment", "name": "last-workload",
				"savings": map[string]any{"estimatedTotalSavings": 123.5},
			}}})
			return
		}
		items := make([]map[string]any, 100)
		for i := range items {
			items[i] = map[string]any{
				"namespace": "apps", "kind": "Deployment", "name": fmt.Sprintf("workload-%03d", i),
				"savings": map[string]any{"estimatedTotalSavings": float64(i + 1)},
			}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"items": items, "nextPageCursor": "second"})
	}))
	defer server.Close()
	ds := Datasource{host: server.URL, organizationID: adversarialOrgID, apiKey: "test-key", client: server.Client()}
	frame := adversarialQueryFrame(t, &ds, "estimatedWorkloadSavings", map[string]string{"clusterId": adversarialClusterID})
	if frame.Rows() != 101 {
		t.Errorf("rows = %d; want all 101 rows across two pages", frame.Rows())
	}
	if !secondPageRequested {
		t.Error("second page was never requested with page.cursor=second")
	}
	if frame.Rows() == 101 {
		if got := frame.Fields[2].At(100); got != "last-workload" {
			t.Errorf("last workload = %v; want last-workload", got)
		}
		if got := frame.Fields[3].At(100).(*float64); got == nil || *got != 123.5 {
			t.Errorf("last savings = %v; want 123.5", got)
		}
	}
}

func TestStorageDetailOmitsUnusedDiskLocationFilters(t *testing.T) {
	for _, test := range []struct {
		name  string
		disk  string
		query map[string]string
		rows  int
	}{
		{
			name: "region without zone omitted by query", disk: `{"name":"disk-region","region":"us-central1","storageSizeBytes":"1073741824","storageCostMonthly":"1.25"}`,
			query: map[string]string{"workloadName": "disk-region"}, rows: 1,
		},
		{
			name: "zone without region omitted by query", disk: `{"name":"disk-zone","zone":"us-central1-a","storageSizeBytes":"2147483648","storageCostMonthly":"2.5"}`,
			query: map[string]string{"workloadName": "disk-zone"}, rows: 1,
		},
		{
			name: "matching region and zone", disk: `{"name":"disk-region","region":"us-central1","zone":"us-central1-a","storageSizeBytes":"1073741824","storageCostMonthly":"1.25"}`,
			query: map[string]string{"workloadName": "disk-region", "namespace": "us-central1", "labelSelector": "us-central1-a"}, rows: 1,
		},
		{
			name: "mismatched region", disk: `{"name":"disk-region","region":"us-central1","zone":"us-central1-a","storageSizeBytes":"1073741824","storageCostMonthly":"1.25"}`,
			query: map[string]string{"workloadName": "disk-region", "namespace": "europe-west1", "labelSelector": "us-central1-a"}, rows: 0,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/v1/cost-reports/idle-resources/disks" {
					t.Errorf("unexpected path: %s", r.URL.Path)
					http.NotFound(w, r)
					return
				}
				_, _ = fmt.Fprintf(w, `{"idleDisks":[%s]}`, test.disk)
			}))
			defer server.Close()
			ds := Datasource{host: server.URL, apiKey: "test-key", client: server.Client()}
			name := test.query["workloadName"]
			wantSize := float64(1073741824)
			if name == "disk-zone" {
				wantSize = 2147483648
			}
			test.query["workloadKind"] = "disk"
			frame := adversarialQueryFrame(t, &ds, "storageDetail", test.query)
			if frame.Rows() != test.rows {
				t.Fatalf("rows = %d; want %d for disk query with omitted optional fields", frame.Rows(), test.rows)
			}
			if test.rows == 0 {
				return
			}
			if got := frame.Fields[0].At(0); got != name {
				t.Errorf("disk = %v; want %s", got, name)
			}
			if got := frame.Fields[6].At(0).(*float64); got == nil || *got != wantSize {
				t.Errorf("disk size = %v; want %v", got, wantSize)
			}
		})
	}
}

func TestCappedReportsExposeTruncation(t *testing.T) {
	t.Run("rebalancing plans", func(t *testing.T) {
		secondPageRequested := false
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			wantPath := "/v1/kubernetes/clusters/" + adversarialClusterID + "/rebalancing-plans"
			if r.URL.Path != wantPath {
				t.Errorf("unexpected path: %s", r.URL.Path)
				http.NotFound(w, r)
				return
			}
			if r.URL.Query().Get("cursor") == "second" {
				secondPageRequested = true
				_ = json.NewEncoder(w).Encode(map[string]any{"items": []map[string]any{{"rebalancingPlanId": "plan-100", "status": "finished"}}})
				return
			}
			items := make([]map[string]any, 100)
			for i := range items {
				items[i] = map[string]any{"rebalancingPlanId": fmt.Sprintf("plan-%03d", i), "status": "finished"}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"items": items, "nextCursor": "second"})
		}))
		defer server.Close()
		ds := Datasource{host: server.URL, apiKey: "test-key", client: server.Client()}
		frame := adversarialQueryFrame(t, &ds, "rebalancingPlans", map[string]string{"clusterId": adversarialClusterID})
		if frame.Rows() != 100 {
			t.Errorf("rows = %d; want the approved 100-row cap", frame.Rows())
		}
		if secondPageRequested {
			t.Error("second plan page was requested despite the approved cap")
		}
		assertFrameWarnings(t, frame, 1)
	})

	t.Run("audit events", func(t *testing.T) {
		pages := map[string]struct {
			start int
			count int
			next  string
		}{
			"":       {start: 0, count: 100, next: "page-2"},
			"page-2": {start: 100, count: 100, next: "page-3"},
			"page-3": {start: 200, count: 100, next: "page-4"},
			"page-4": {start: 300, count: 100, next: "page-5"},
			"page-5": {start: 400, count: 100, next: "page-6"},
			"page-6": {start: 500, count: 1},
		}
		requested := map[string]bool{}
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/v2/audit/events" {
				t.Errorf("unexpected path: %s", r.URL.Path)
				http.NotFound(w, r)
				return
			}
			cursor := r.URL.Query().Get("page.cursor")
			requested[cursor] = true
			page, ok := pages[cursor]
			if !ok {
				t.Errorf("unexpected audit cursor: %q", cursor)
				http.NotFound(w, r)
				return
			}
			events := make([]map[string]any, page.count)
			for i := range events {
				events[i] = map[string]any{
					"eventId": fmt.Sprintf("event-%03d", page.start+i), "description": fmt.Sprintf("change-%03d", page.start+i),
					"occurredAt": "2026-11-20T01:00:00Z",
				}
			}
			response := map[string]any{"events": events}
			if page.next != "" {
				response["nextCursor"] = page.next
			}
			_ = json.NewEncoder(w).Encode(response)
		}))
		defer server.Close()
		ds := Datasource{host: server.URL, apiKey: "test-key", client: server.Client()}
		frame := adversarialQueryFrame(t, &ds, "auditEvents", nil)
		if frame.Rows() != 500 {
			t.Errorf("rows = %d; want the approved 500-row cap", frame.Rows())
		}
		if requested["page-6"] {
			t.Error("sixth audit page was requested despite the approved cap")
		}
		assertFrameWarnings(t, frame, 1)
	})
}

func TestReliabilityNoDataReasonsEmitSetupNotice(t *testing.T) {
	for _, test := range []struct {
		name   string
		reason string
		frame  func(clusterReliabilityReport) *data.Frame
	}{
		{name: "workload REST enum", reason: "NoDataReasonMissingReliabilityMetrics", frame: workloadReliabilityTrendFrame},
		{name: "organization reporting enum", reason: "NO_DATA_REASON_MISSING_RELIABILITY_METRICS", frame: clusterReliabilityFrame},
	} {
		t.Run(test.name, func(t *testing.T) {
			var report clusterReliabilityReport
			if err := json.Unmarshal([]byte(fmt.Sprintf(`{"noDataReason":%q}`, test.reason)), &report); err != nil {
				t.Fatal(err)
			}
			frame := test.frame(report)
			if frame.Meta == nil || len(frame.Meta.Notices) != 1 {
				t.Fatalf("notices = %+v; want one setup notice for %q", frame.Meta, test.reason)
			}
			notice := frame.Meta.Notices[0]
			if notice.Severity != data.NoticeSeverityInfo || notice.Text == "" {
				t.Errorf("notice = %+v; want nonempty informational setup notice", notice)
			}
		})
	}
}

func TestClusterEfficiencyWarnsWhenClusterNamesUnavailable(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/cost-reports/organization/clusters/efficiency":
			_, _ = io.WriteString(w, `{"items":[{"clusterId":"`+adversarialClusterID+`","cpuOverprovisionedPercent":12.5,"ramOverprovisionedPercent":25.75,"storageOverprovisionedPercent":40.25}]}`)
		case "/v1/kubernetes/external-clusters":
			http.Error(w, "cluster lookup unavailable", http.StatusInternalServerError)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	ds := Datasource{host: server.URL, organizationID: adversarialOrgID, apiKey: "test-key", client: server.Client()}
	frame := adversarialQueryFrame(t, &ds, "clusterEfficiency", nil)
	if frame.Rows() != 1 {
		t.Fatalf("rows = %d; want successful efficiency data preserved", frame.Rows())
	}
	if got := frame.Fields[1].At(0); got != adversarialClusterID {
		t.Errorf("cluster ID = %v; want %s", got, adversarialClusterID)
	}
	if got := frame.Fields[2].At(0).(*float64); got == nil || *got != 12.5 {
		t.Errorf("CPU overprovisioning = %v; want 12.5", got)
	}
	assertFrameWarnings(t, frame, 1)
}
