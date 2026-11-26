package plugin

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
)

func TestMigrationReports(t *testing.T) {
	const cluster = "11111111-1111-1111-1111-111111111111"
	const org = "22222222-2222-2222-2222-222222222222"
	const prefix = "/reporting/v1beta/organizations/" + org + "/clusters/" + cluster
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case prefix + "/container-live-migration-events":
			var filter migrationFilters
			if r.Method != http.MethodPost || json.NewDecoder(r.Body).Decode(&filter) != nil || len(filter.Namespaces) != 1 || filter.Namespaces[0] != "apps" || len(filter.Statuses) != 0 {
				t.Error("expected namespace filter, with All statuses omitted")
			}
			if r.URL.Query().Get("page.cursor") == "" {
				_, _ = io.WriteString(w, `{"items":[{"id":"m1","namespace":"apps","workloadName":"web","workloadKind":"Deployment","status":"CONTAINER_LIVE_MIGRATION_STATUS_COMPLETED"}],"nextPageCursor":"second"}`)
			} else {
				_, _ = io.WriteString(w, `{"items":[{"id":"m2","namespace":"apps","workloadName":"web","workloadKind":"Deployment","status":"CONTAINER_LIVE_MIGRATION_STATUS_FAILED"}]}`)
			}
		case prefix + "/container-live-migrations/m1":
			if r.Method != http.MethodGet {
				t.Error("expected timeline GET")
			}
			_, _ = io.WriteString(w, `{"timeline":[{"state":"Completed","timestamp":"2026-11-26T02:00:00Z"},{"state":"Running","timestamp":"2026-11-26T01:00:00Z"}]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	ds := Datasource{host: server.URL, organizationID: org, apiKey: "test", client: server.Client()}
	start := time.Date(2026, 11, 26, 0, 0, 0, 0, time.UTC)
	request := &backend.QueryDataRequest{}
	for _, kind := range []string{"migrationEvents", "migrationWorkloads", "migrationTimeline"} {
		model, _ := json.Marshal(map[string]string{"queryType": kind, "clusterId": cluster, "namespace": "apps", "migrationStatus": "$__all", "migrationId": "m1"})
		request.Queries = append(request.Queries, backend.DataQuery{RefID: kind, JSON: model, TimeRange: backend.TimeRange{From: start, To: start.Add(24 * time.Hour)}})
	}
	response, err := ds.QueryData(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	for name, rows := range map[string]int{"migrationEvents": 2, "migrationWorkloads": 1, "migrationTimeline": 2} {
		r := response.Responses[name]
		if r.Error != nil || len(r.Frames) != 1 || r.Frames[0].Rows() != rows {
			t.Fatalf("%s: %+v", name, r)
		}
	}
	workloads := response.Responses["migrationWorkloads"].Frames[0]
	if workloads.Fields[4].At(0) != int64(1) || workloads.Fields[5].At(0) != int64(1) {
		t.Fatal("unexpected workload counts")
	}
	if response.Responses["migrationTimeline"].Frames[0].Fields[1].At(0) != "Running" {
		t.Fatal("timeline was not chronological")
	}
}
