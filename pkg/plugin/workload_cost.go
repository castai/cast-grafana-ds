package plugin

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/data"
)

type workloadCostList struct {
	NextCursor string
	Items      []struct {
		WorkloadName, WorkloadType, Namespace string
		Cost                                  struct {
			TotalCost, CPUCost, RAMCost, GPUCost, TPUCost, StorageCost decimal
		}
	}
}

func (d *Datasource) loadWorkloadCosts(ctx context.Context, cluster, namespace, workloadKind, workloadName string, labels []workloadLabel, params url.Values) (any, backend.Status, error) {
	report := &workloadCostList{}
	path := "/v1/cost-reports/clusters/" + cluster + "/workload-cost-summaries"
	params.Set("page.limit", "100")
	filter := struct {
		Namespaces    []string        `json:"namespaces,omitempty"`
		WorkloadTypes []string        `json:"workloadTypes,omitempty"`
		WorkloadNames []string        `json:"workloadNames,omitempty"`
		Labels        []workloadLabel `json:"labels,omitempty"`
		Operator      string          `json:"labelsOperator,omitempty"`
	}{}
	if namespace != "" {
		filter.Namespaces = []string{namespace}
	}
	if workloadKind != "" {
		filter.WorkloadTypes = []string{workloadKind}
	}
	if workloadName != "" {
		filter.WorkloadNames = []string{workloadName}
	}
	if len(labels) > 0 {
		filter.Labels = labels
		filter.Operator = "AND"
	}
	body, err := json.Marshal(filter)
	if err != nil {
		return nil, backend.StatusInternal, err
	}
	seen := map[string]bool{}
	for {
		var page workloadCostList
		status, err := d.fetchWithBody(ctx, http.MethodPost, path, params, bytes.NewReader(body), &page)
		if err != nil {
			return nil, status, err
		}
		report.Items = append(report.Items, page.Items...)
		if page.NextCursor == "" {
			return report, backend.StatusOK, nil
		}
		if seen[page.NextCursor] {
			return nil, backend.StatusBadGateway, fmt.Errorf("repeated workload cost page from Cast AI")
		}
		seen[page.NextCursor] = true
		params.Set("page.cursor", page.NextCursor)
	}
}

func scopeWorkloadCosts(costs *workloadCostList, namespace, workloadKind, workloadName string) *workloadCostList {
	if costs == nil {
		return nil
	}
	scoped := &workloadCostList{NextCursor: costs.NextCursor}
	for _, item := range costs.Items {
		if (namespace == "" || item.Namespace == namespace) &&
			(workloadKind == "" || strings.EqualFold(item.WorkloadType, workloadKind)) &&
			(workloadName == "" || item.WorkloadName == workloadName) {
			scoped.Items = append(scoped.Items, item)
		}
	}
	return scoped
}

func workloadCostListFrame(report workloadCostList) *data.Frame {
	frame := data.NewFrame("Attributed workload costs",
		data.NewField("Workload", nil, []string{}), data.NewField("Namespace", nil, []string{}), data.NewField("Kind", nil, []string{}),
		costField("Total cost"), costField("CPU cost"), costField("Memory cost"), costField("GPU cost"), costField("TPU cost"), costField("Storage cost"))
	for _, row := range report.Items {
		c := row.Cost
		frame.AppendRow(row.WorkloadName, row.Namespace, row.WorkloadType, c.TotalCost.value, c.CPUCost.value, c.RAMCost.value, c.GPUCost.value, c.TPUCost.value, c.StorageCost.value)
	}
	return frame
}

type workloadCostDetail struct {
	Item *struct {
		Summary     *struct{ TotalCost, TotalCostOnDemand, TotalCostSpot, TotalCostSpotFallback, TotalStorageCost decimal }
		CostMetrics []struct {
			Timestamp                                             time.Time
			CostOnDemand, CostSpot, CostSpotFallback, StorageCost decimal
		}
	}
}

func (d *Datasource) loadSingleWorkloadCost(ctx context.Context, cluster, workload, namespace string, labels []workloadLabel, span time.Duration, params url.Values) (any, backend.Status, error) {
	var identity workloadDetail
	status, err := d.fetch(ctx, http.MethodGet, workloadPath(cluster)+"/"+workload, nil, &identity)
	if err != nil {
		return nil, status, err
	}
	w := identity.Workload
	if (namespace != "" && w.Namespace != namespace) || !w.matchesLabels(labels) {
		return &workloadCostDetail{}, backend.StatusOK, nil
	}
	if w.Namespace == "" || w.Kind == "" || w.Name == "" {
		return nil, backend.StatusBadGateway, fmt.Errorf("missing workload name, kind, or namespace in the Cast AI response")
	}
	return d.loadHistoricalWorkloadCost(ctx, cluster, w.Namespace, w.Kind, w.Name, span, params)
}

func (d *Datasource) loadHistoricalWorkloadCost(ctx context.Context, cluster, namespace, kind, name string, span time.Duration, params url.Values) (any, backend.Status, error) {
	path := "/v1/cost-reports/clusters/" + cluster + "/namespaces/" + url.PathEscape(namespace) + "/" + url.PathEscape(kind) + "/" + url.PathEscape(name) + "/cost"
	step := "3600"
	if span > 14*24*time.Hour {
		step = "86400"
	}
	params.Set("stepSeconds", step)
	var report workloadCostDetail
	status, err := d.fetch(ctx, http.MethodGet, path, params, &report)
	return &report, status, err
}

func workloadCostSummaryFrame(report workloadCostDetail) *data.Frame {
	frame := data.NewFrame("Selected workload attributed spend",
		costField("Total cost"), costField("On-demand cost"), costField("Spot cost"), costField("Spot fallback cost"), costField("Storage cost"))
	if report.Item != nil && report.Item.Summary != nil {
		s := report.Item.Summary
		frame.AppendRow(s.TotalCost.value, s.TotalCostOnDemand.value, s.TotalCostSpot.value, s.TotalCostSpotFallback.value, s.TotalStorageCost.value)
	}
	return frame
}

func workloadCostTrendFrame(report workloadCostDetail) *data.Frame {
	frame := data.NewFrame("Workload cost rate", data.NewField("Time", nil, []time.Time{}))
	for _, name := range []string{"On-demand", "Spot", "Spot fallback", "Storage"} {
		frame.Fields = append(frame.Fields, resourceField(name, "suffix: USD/h", nil))
	}
	if report.Item == nil {
		return frame
	}
	rows := report.Item.CostMetrics
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].Timestamp.Before(rows[j].Timestamp) })
	for _, row := range rows {
		frame.AppendRow(row.Timestamp, row.CostOnDemand.value, row.CostSpot.value, row.CostSpotFallback.value, row.StorageCost.value)
	}
	return frame
}
