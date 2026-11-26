package plugin

import (
	"context"
	"net/http"
	"net/url"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/data"
)

type workloadReliabilityRow struct {
	Namespace, WorkloadType, WorkloadName string
	Reliability                           struct{ RequestRate, ErrorRate, LatencyP95 *float64 }
}

func (d *Datasource) loadWorkloadReliability(ctx context.Context, cluster, namespace, kind, name string, detail bool, span time.Duration, params url.Values) (any, backend.Status, error) {
	path := "/v1/cost-reports/clusters/" + cluster
	params.Set("timezone", "UTC")
	if detail {
		path += "/namespaces/" + url.PathEscape(namespace) + "/" + url.PathEscape(kind) + "/" + url.PathEscape(name) + "/reliability-metrics"
		switch reliabilityStep(span) {
		case "ONE_MINUTE":
			params.Set("stepSeconds", "60")
		case "FIVE_MINUTES":
			params.Set("stepSeconds", "300")
		case "ONE_HOUR":
			params.Set("stepSeconds", "3600")
		default:
			params.Set("stepSeconds", "86400")
		}
		var report clusterReliabilityReport
		status, err := d.fetch(ctx, http.MethodGet, path, params, &report)
		return &report, status, err
	}
	params.Set("page.limit", "100")
	if namespace != "" {
		params.Set("namespaces", namespace)
	}
	if kind != "" {
		params.Set("workloadTypes", kind)
	}
	if name != "" {
		params.Set("workloadNames", name)
	}
	return collectOperations[workloadReliabilityRow](ctx, d, path+"/reliability-metrics", params, "page.cursor", 0)
}

func workloadReliabilityFrame(report operationsPage[workloadReliabilityRow]) *data.Frame {
	frame := data.NewFrame("Reliability by workload", textField("Namespace"), textField("Kind"), textField("Workload"),
		resourceField("Request rate", "reqps", nil), resourceField("Error rate", "suffix: errors/s", nil),
		resourceField("Error rate (%)", "percent", nil), resourceField("P95 latency", "ms", nil))
	for _, row := range report.Items {
		r := row.Reliability
		frame.AppendRow(row.Namespace, row.WorkloadType, row.WorkloadName, r.RequestRate, r.ErrorRate, errorPercentage(r.RequestRate, r.ErrorRate), milliseconds(r.LatencyP95))
	}
	return frame
}

func namespaceReliabilityFrame(report operationsPage[workloadReliabilityRow]) *data.Frame {
	type rates struct {
		requests, errors decimal
		workloads        int64
	}
	totals := map[string]rates{}
	names := []string{}
	for _, row := range report.Items {
		r, exists := totals[row.Namespace]
		if !exists {
			names = append(names, row.Namespace)
		}
		r.workloads++
		r.requests = sumDecimals(r.requests, decimal{value: row.Reliability.RequestRate})
		r.errors = sumDecimals(r.errors, decimal{value: row.Reliability.ErrorRate})
		totals[row.Namespace] = r
	}
	frame := data.NewFrame("Reliability by namespace", textField("Namespace"), data.NewField("Reported workloads", nil, []int64{}),
		resourceField("Request rate", "reqps", nil), resourceField("Error rate", "suffix: errors/s", nil),
		resourceField("Error rate (%)", "percent", nil))
	for _, name := range names {
		r := totals[name]
		frame.AppendRow(name, r.workloads, r.requests.value, r.errors.value, errorPercentage(r.requests.value, r.errors.value))
	}
	return frame
}

func workloadReliabilityTrendFrame(report clusterReliabilityReport) *data.Frame {
	frame := clusterReliabilityFrame(report)
	frame.Name = "Workload reliability"
	return frame
}
