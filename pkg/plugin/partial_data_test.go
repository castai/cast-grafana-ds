package plugin

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/data"
)

func assertFrameWarnings(t *testing.T, frame *data.Frame, expected int) {
	t.Helper()
	if expected == 0 {
		if frame.Meta != nil && len(frame.Meta.Notices) != 0 {
			t.Fatalf("unexpected frame notices: %+v", frame.Meta.Notices)
		}
		return
	}
	if frame.Meta == nil || len(frame.Meta.Notices) != expected {
		t.Fatalf("frame notices = %+v; want %d", frame.Meta, expected)
	}
	for _, notice := range frame.Meta.Notices {
		if notice.Severity != data.NoticeSeverityWarning || notice.Text == "" {
			t.Errorf("unexpected notice: %+v", notice)
		}
	}
}

func TestIntradayCostPreservesSamplesWhenSummaryMissing(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/cost-reports/organization/daily-cost":
			_, _ = fmt.Fprint(w, `{"items":[{"clusterId":"cluster-1"},{"clusterId":"cluster-2"}]}`)
		case "/v1/kubernetes/external-clusters":
			_, _ = fmt.Fprint(w, `{"items":[{"id":"cluster-1","name":"Cluster 1"},{"id":"cluster-2","name":"Cluster 2"}]}`)
		case "/v1/cost-reports/clusters/cluster-1/cost":
			_, _ = fmt.Fprint(w, `{"summary":null,"items":[{"timestamp":"2026-11-20T00:00:00Z","costOnDemand":"1.5","costSpot":"0.5","costSpotFallback":"0.25"}]}`)
		case "/v1/cost-reports/clusters/cluster-2/cost":
			_, _ = fmt.Fprint(w, `{"summary":{"totalCost":"3"},"items":[{"timestamp":"2026-11-20T00:00:00Z","costOnDemand":"1"}]}`)
		default:
			http.NotFound(w, r)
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
	if len(report.Clusters) != 2 || len(report.TopClusters) != 2 || len(report.Daily) != 1 {
		t.Fatalf("unexpected report counts: %+v", report)
	}
	if report.Clusters[0].Summary.Total.value != nil {
		t.Errorf("missing cluster summary became a known value: %+v", report.Clusters[0].Summary.Total)
	}
	if report.Clusters[1].Summary.Total.value == nil || *report.Clusters[1].Summary.Total.value != 3 {
		t.Errorf("available cluster summary = %+v; want 3", report.Clusters[1].Summary.Total)
	}
	if report.Summary != nil {
		t.Errorf("incomplete organization summary should be unknown: %+v", report.Summary)
	}
	if report.Daily[0].Cost.value == nil || *report.Daily[0].Cost.value != 3.25 {
		t.Fatalf("daily total = %+v; want 3.25", report.Daily[0].Cost)
	}
	for _, frame := range []*data.Frame{
		dailyCostFrame(*report), costSummaryFrame(*report), clusterCostFrame(*report), topClusterCostFrame(*report),
	} {
		assertFrameWarnings(t, frame, 1)
	}
	if costSummaryFrame(*report).Rows() != 0 {
		t.Error("unknown organization summary should not produce a row")
	}
	if clusterCostFrame(*report).Rows() != 2 {
		t.Error("cluster with available samples should remain identifiable")
	}
}

func TestInventoryNodesPricingPartialAndSuccess(t *testing.T) {
	for _, test := range []struct {
		name         string
		pricing      string
		pricingCode  int
		wantPrice    bool
		wantWarnings int
	}{
		{name: "pricing unavailable", pricingCode: http.StatusInternalServerError, wantWarnings: 1},
		{name: "pricing available", pricing: `{"nodes":[{"id":"node-1","totalPrice":"0.25","pricingPeriod":{"startTime":"2026-11-20T00:00:00Z","endTime":null}}]}`, pricingCode: http.StatusOK, wantPrice: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/v1/kubernetes/external-clusters/cluster-1/nodes":
					_, _ = fmt.Fprint(w, `{"items":[{"id":"node-1","name":"Node A"}]}`)
				case "/v1/pricing/clusters/cluster-1/nodes":
					w.WriteHeader(test.pricingCode)
					_, _ = fmt.Fprint(w, test.pricing)
				default:
					http.NotFound(w, r)
				}
			}))
			defer server.Close()
			ds := Datasource{host: server.URL, apiKey: "test-key", client: server.Client()}
			raw, status, err := ds.loadInventoryNodes(context.Background(), "cluster-1")
			if err != nil || status != backend.StatusOK {
				t.Fatalf("status = %v, error = %v", status, err)
			}
			report := raw.(*operationsPage[inventoryNode])
			if len(report.Items) != 1 || len(report.Notices) != test.wantWarnings {
				t.Fatalf("items = %d, notices = %+v; want 1 item and %d warnings", len(report.Items), report.Notices, test.wantWarnings)
			}
			price := report.Items[0].InstancePrice.value
			if test.wantPrice != (price != nil) || price != nil && *price != 0.25 {
				t.Fatalf("price = %+v; wantPrice = %v", price, test.wantPrice)
			}
			frame := inventoryNodesFrame(*report)
			if frame.Rows() != 1 {
				t.Fatalf("rows = %d; want 1", frame.Rows())
			}
			assertFrameWarnings(t, frame, test.wantWarnings)
		})
	}
}

func TestWorkloadCostPerHourUnits(t *testing.T) {
	requested, recommended := 1.5, 1.25
	report := workloadList{Workloads: []workloadIdentity{{}}}
	report.Workloads[0].CostsPerHour.Requested = &requested
	report.Workloads[0].CostsPerHour.Recommended = &recommended
	frame := workloadListFrame(report)
	for _, index := range []int{7, 8} {
		field := frame.Fields[index]
		if field.Config == nil || field.Config.Unit != "suffix: USD/h" {
			t.Errorf("field %q unit = %+v; want suffix: USD/h", field.Name, field.Config)
		}
	}
	if got := frame.Fields[7].At(0).(*float64); got == nil || *got != requested {
		t.Errorf("requested value = %+v; want %v", got, requested)
	}
	if got := frame.Fields[8].At(0).(*float64); got == nil || *got != recommended {
		t.Errorf("recommended value = %+v; want %v", got, recommended)
	}
	if unit := costFields()[0].Config.Unit; unit != "currencyUSD" {
		t.Errorf("period cost unit = %q; want currencyUSD", unit)
	}
}
