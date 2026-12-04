package plugin

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
)

func TestFetchIntradayCostStopsAfterFirstError(t *testing.T) {
	active := make(chan struct{}, 2)
	release := make(chan struct{})
	var releaseOnce sync.Once
	defer releaseOnce.Do(func() { close(release) })
	var requests sync.Map
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/cost-reports/organization/daily-cost":
			_, _ = fmt.Fprint(w, `{"items":[{"clusterId":"cluster-1"},{"clusterId":"cluster-2"},{"clusterId":"cluster-3"},{"clusterId":"cluster-4"},{"clusterId":"cluster-5"}]}`)
		case "/v1/kubernetes/external-clusters":
			_, _ = fmt.Fprint(w, `{"items":[]}`)
		default:
			clusterID := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/v1/cost-reports/clusters/"), "/cost")
			count, _ := requests.LoadOrStore(clusterID, new(atomic.Int32))
			count.(*atomic.Int32).Add(1)
			switch clusterID {
			case "cluster-1":
				for range 2 {
					select {
					case <-active:
					case <-r.Context().Done():
						return
					case <-time.After(time.Second):
						http.Error(w, "active siblings did not start", http.StatusInternalServerError)
						return
					}
				}
				w.WriteHeader(http.StatusForbidden)
			case "cluster-2", "cluster-3":
				active <- struct{}{}
				select {
				case <-r.Context().Done():
				case <-release:
					_, _ = fmt.Fprint(w, `{}`)
				}
			default:
				_, _ = fmt.Fprint(w, `{}`)
			}
		}
	}))
	defer server.Close()
	ds := Datasource{host: server.URL, apiKey: "test-key", client: server.Client()}
	type result struct {
		status backend.Status
		err    error
	}
	done := make(chan result, 1)
	start := time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC)
	go func() {
		_, status, err := ds.fetchIntradayCost(context.Background(), 2*time.Hour, reportParams(start, start.Add(2*time.Hour), false))
		done <- result{status, err}
	}()
	select {
	case got := <-done:
		if got.status != backend.StatusForbidden || got.err == nil || !strings.Contains(got.err.Error(), "access denied") {
			t.Fatalf("status = %v, error = %v; want original 403", got.status, got.err)
		}
	case <-time.After(2 * time.Second):
		releaseOnce.Do(func() { close(release) })
		<-done
		t.Fatal("intraday fan-out did not stop after the first fatal response")
	}
	for _, clusterID := range []string{"cluster-4", "cluster-5"} {
		if _, ok := requests.Load(clusterID); ok {
			t.Errorf("%s was scheduled after the fatal response", clusterID)
		}
	}
}

func TestFetchIntradayCostPreservesResultsAndConcurrencyLimit(t *testing.T) {
	var active atomic.Int32
	var maximum atomic.Int32
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/cost-reports/organization/daily-cost":
			_, _ = fmt.Fprint(w, `{"items":[{"clusterId":"cluster-1"},{"clusterId":"cluster-2"},{"clusterId":"cluster-3"},{"clusterId":"cluster-4"},{"clusterId":"cluster-5"},{"clusterId":"cluster-6"}]}`)
		case "/v1/kubernetes/external-clusters":
			_, _ = fmt.Fprint(w, `{"items":[{"id":"cluster-1","name":"Cluster 1"},{"id":"cluster-2","name":"Cluster 2"},{"id":"cluster-3","name":"Cluster 3"},{"id":"cluster-4","name":"Cluster 4"},{"id":"cluster-5","name":"Cluster 5"},{"id":"cluster-6","name":"Cluster 6"}]}`)
		default:
			clusterID := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/v1/cost-reports/clusters/"), "/cost")
			var number int
			if _, err := fmt.Sscanf(clusterID, "cluster-%d", &number); err != nil {
				http.NotFound(w, r)
				return
			}
			requests.Add(1)
			current := active.Add(1)
			defer active.Add(-1)
			for current > maximum.Load() && !maximum.CompareAndSwap(maximum.Load(), current) {
			}
			time.Sleep(10 * time.Millisecond)
			_, _ = fmt.Fprintf(w, `{"summary":{"totalCost":%q},"items":[{"timestamp":"2026-11-20T00:00:00Z","costOnDemand":%q}]}`, fmt.Sprint(number), fmt.Sprint(number))
		}
	}))
	defer server.Close()
	ds := Datasource{host: server.URL, organizationID: "test-org", apiKey: "test-key", client: server.Client()}
	start := time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC)
	raw, status, err := ds.fetchIntradayCost(context.Background(), 2*time.Hour, reportParams(start, start.Add(2*time.Hour), false))
	if err != nil || status != backend.StatusOK {
		t.Fatalf("status = %v, error = %v", status, err)
	}
	report := raw.(*costReport)
	if len(report.Clusters) != 6 || len(report.TopClusters) != 5 || len(report.Daily) != 1 {
		t.Fatalf("unexpected report counts: %+v", report)
	}
	if report.Summary == nil || report.Summary.Total.value == nil || *report.Summary.Total.value != 21 {
		t.Fatalf("summary = %+v; want total 21", report.Summary)
	}
	if report.Daily[0].Cost.value == nil || *report.Daily[0].Cost.value != 21 {
		t.Fatalf("daily total = %+v; want 21", report.Daily[0].Cost)
	}
	for index, cluster := range report.Clusters {
		expectedName := fmt.Sprintf("Cluster %d", index+1)
		if cluster.ID != fmt.Sprintf("cluster-%d", index+1) || cluster.Name != expectedName || cluster.Summary.Total.value == nil || *cluster.Summary.Total.value != float64(index+1) {
			t.Errorf("cluster %d = %+v", index, cluster)
		}
	}
	if requests.Load() != 6 || maximum.Load() > 3 {
		t.Fatalf("requests = %d, maximum concurrency = %d; want 6 and at most 3", requests.Load(), maximum.Load())
	}
}
