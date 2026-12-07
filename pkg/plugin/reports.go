package plugin

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/data"
)

type reportDefinition struct {
	family string
	frame  func(any) *data.Frame
}

func reportType[T any](family string, frame func(T) *data.Frame) reportDefinition {
	return reportDefinition{family, func(value any) *data.Frame { return frame(*value.(*T)) }}
}

var reportsByType = map[string]reportDefinition{
	"costNamespaces":            reportType("costNamespaces", costNamespacesFrame),
	"workloadReliability":       reportType("workloadReliability", workloadReliabilityFrame),
	"namespaceReliability":      reportType("workloadReliability", namespaceReliabilityFrame),
	"workloadReliabilityTrend":  reportType("workloadReliabilityTrend", workloadReliabilityTrendFrame),
	"storageDetail":             reportType("storageDetail", storageDetailFrame),
	"nodeStorage":               reportType("nodeStorage", nodeStorageFrame),
	"idleDisks":                 reportType("idleDisks", idleDisksFrame),
	"costChange":                reportType("costChange", costSummaryFrame),
	"inventoryNodes":            reportType("inventoryNodes", inventoryNodesFrame),
	"inventoryAllocationGroups": reportType("inventoryAllocationGroups", inventoryGroupsFrame),
	"optimizationConstraints":   reportType("optimizationConstraints", constraintsFrame),
	"rebalancingPlans":          reportType("rebalancingPlans", rebalancingFrame),
	"auditEvents":               reportType("auditEvents", auditEventsFrame),
	"topClusterCost":            reportType("cost", topClusterCostFrame),
	"clusterEfficiency":         reportType("clusterEfficiency", clusterEfficiencyFrame),
	"networkEgressCost":         reportType("networkCost", networkEgressCostFrame),
	"networkIngressCost":        reportType("networkCost", networkIngressCostFrame),
	"networkEgressBytes":        reportType("networkCost", networkEgressBytesFrame),
	"estimatedWorkloadSavings":  reportType("estimatedWorkloadSavings", estimatedWorkloadSavingsFrame),
	"migrationTotals":           reportType("migrationSummary", migrationTotalsFrame),
	"migrationDaily":            reportType("migrationSummary", migrationDailyFrame),
	"migrationEvents":           reportType("migrationEvents", migrationEventsFrame),
	"migrationWorkloads":        reportType("migrationEvents", migrationWorkloadsFrame),
	"migrationTimeline":         reportType("migrationTimeline", migrationTimelineFrame),
	"workloadEvents":            reportType("workloadEvents", workloadEventsFrame),
	"historicalWorkloadTotal":   reportType("historicalWorkloadCost", workloadCostSummaryFrame),
	"historicalWorkloadTrend":   reportType("historicalWorkloadCost", workloadCostTrendFrame),
	"workloadSpendChange":       reportType("workloadSpendChange", workloadSpendChangeFrame),
	"workloadCostList":          reportType("workloadCostList", workloadCostListFrame),
	"workloadCostSummary":       reportType("workloadCostDetail", workloadCostSummaryFrame),
	"workloadCostTrend":         reportType("workloadCostDetail", workloadCostTrendFrame),
	"workloadClusters":          reportType("workloadClusters", workloadClustersFrame),
	"workloadList":              reportType("workloadList", workloadListFrame),
	"workloadRecommendations":   reportType("workloadDetail", workloadRecommendationsFrame),
	"workloadCPU":               reportType("workloadDetail", workloadCPUFrame),
	"workloadMemory":            reportType("workloadDetail", workloadMemoryFrame),
	"dailyCost":                 reportType("cost", dailyCostFrame),
	"costSummary":               reportType("cost", costSummaryFrame),
	"clusterCost":               reportType("cost", clusterCostFrame),
	"allocationCost":            reportType("allocation", allocationFrame),
	"cpuEfficiency":             reportType("efficiency", cpuFrame),
	"memoryEfficiency":          reportType("efficiency", memoryFrame),
	"savingsSummary":            reportType("savings", savingsSummaryFrame),
	"dailySavings":              reportType("savings", dailySavingsFrame),
	"reliabilityFleet":          reportType("reliabilityFleet", fleetReliabilityFrame),
	"clusterReliability":        reportType("clusterReliability", clusterReliabilityFrame),
}

func (d *Datasource) loadReport(ctx context.Context, family, clusterID, workloadID, namespace, workloadKind, workloadName string, labels []workloadLabel, span time.Duration, params url.Values) (any, backend.Status, error) {
	var path string
	var result any
	method := http.MethodGet
	switch family {
	case "costNamespaces":
		body, err := json.Marshal(struct {
			ClusterIDs []string `json:"clusterIds"`
		}{[]string{clusterID}})
		if err != nil {
			return nil, backend.StatusInternal, err
		}
		var report costNamespacesReport
		status, err := d.fetchWithBody(ctx, http.MethodPost, "/v1/cost-reports/namespaces", params, bytes.NewReader(body), &report)
		return &report, status, err
	case "nodeStorage":
		path, result, params = "/v1/cost-reports/clusters/"+clusterID+"/nodes/storage", &nodeStorageReport{}, nil
	case "idleDisks":
		return d.loadIdleDisks(ctx)
	case "inventoryNodes":
		return d.loadInventoryNodes(ctx, clusterID)
	case "inventoryAllocationGroups":
		filter := url.Values{}
		if clusterID != "" {
			filter.Set("clusterIds", clusterID)
		}
		path, result, params = "/v1/cost-reports/allocation-groups", &operationsPage[inventoryAllocationGroup]{}, filter
	case "optimizationConstraints":
		org, _, _, status, err := d.reportOrganization(ctx, false)
		if err != nil {
			return nil, status, err
		}
		filter := url.Values{"page.limit": {"100"}}
		if namespace != "" {
			filter.Set("filter.resourceNamespaces", namespace)
		}
		return collectOperations[optimizationConstraint](ctx, d, "/reporting/v1beta/organizations/"+org+"/clusters/"+clusterID+"/restrictions", filter, "page.cursor", 0)
	case "rebalancingPlans":
		return collectOperations[rebalancingPlan](ctx, d, "/v1/kubernetes/clusters/"+clusterID+"/rebalancing-plans", url.Values{"limit": {"100"}}, "cursor", 100)
	case "auditEvents":
		filter := url.Values{"page.limit": {"100"}, "fromDate": {params.Get("startTime")}, "toDate": {params.Get("endTime")}}
		if clusterID != "" {
			filter.Set("filter.clusters", clusterID)
		}
		if namespace != "" {
			filter.Set("filter.search", namespace)
		}
		return collectOperations[auditEvent](ctx, d, "/v2/audit/events", filter, "page.cursor", 500)
	case "workloadClusters":
		path, result, params = "/v1/kubernetes/external-clusters", &workloadClusters{}, nil
	case "workloadList":
		return d.loadWorkloads(ctx, clusterID, namespace, labels)
	case "workloadSpendChange":
		return d.loadWorkloadSpendChange(ctx, clusterID, namespace, workloadKind, workloadName, labels, span, params)
	case "workloadCostList":
		return d.loadWorkloadCosts(ctx, clusterID, namespace, workloadKind, workloadName, labels, params)
	case "workloadCostDetail":
		return d.loadSingleWorkloadCost(ctx, clusterID, workloadID, namespace, labels, span, params)
	case "workloadEvents":
		return d.loadWorkloadEvents(ctx, clusterID, workloadID, namespace, labels, params)
	case "workloadDetail":
		path, result = workloadPath(clusterID)+"/"+workloadID, &workloadDetail{}
		params = url.Values{"fromTime": {params.Get("startTime")}, "toTime": {params.Get("endTime")}, "includeMetrics": {"true"}}
	case "costChange":
		return d.loadCostChange(ctx, span, params)
	case "cost":
		if span > 0 && span < 24*time.Hour {
			return d.loadIntradayCost(ctx, span, params)
		}
		path, result = costReportPath, &costReport{}
	case "clusterEfficiency":
		return d.loadClusterEfficiency(ctx, params)
	case "networkCost":
		params.Del("useListingPrices")
		path, result = "/v1/cost-reports/clusters/"+clusterID+"/datatransfer-costs/summary", &networkReport{}
	case "migrationSummary":
		org, _, _, status, err := d.reportOrganization(ctx, false)
		if err != nil {
			return nil, status, err
		}
		params.Del("useListingPrices")
		params.Set("step", "ONE_DAY")
		path, result = "/reporting/v1beta/organizations/"+org+"/clusters/"+clusterID+"/container-live-migrations-summary", &migrationSummaryReport{}
	case "allocation":
		if clusterID != "" {
			params.Set("clusterIds", clusterID)
		}
		path, result = "/v1/cost-reports/allocation-group-summaries", &allocationReport{}
	case "efficiency":
		path, result = "/v1/cost-reports/organization/efficiency", &efficiencyReport{}
		params.Set("stepSeconds", "86400")
	case "savings", "reliabilityFleet", "clusterReliability":
		org, clusters, notices, status, err := d.reportOrganization(ctx, family == "reliabilityFleet")
		if err != nil {
			return nil, status, err
		}
		prefix := "/reporting/v1beta/organizations/" + org
		switch family {
		case "savings":
			method = http.MethodPost // Generates a report without modifying Cast AI resources.
			path, result = prefix+":runValueRealizationTimelineReport", &savingsReport{}
			params.Set("step", "ONE_DAY")
			if clusterID != "" {
				body, err := json.Marshal(struct {
					ClusterIDs []string `json:"clusterIds"`
				}{[]string{clusterID}})
				if err != nil {
					return nil, backend.StatusInternal, err
				}
				status, err := d.fetchWithBody(ctx, method, path, params, bytes.NewReader(body), result)
				return result, status, err
			}
		case "reliabilityFleet":
			params.Del("useListingPrices")
			names := make(map[string]string)
			for _, cluster := range clusters {
				if cluster.OrganizationID == org {
					names[cluster.ID] = cluster.Name
				}
			}
			path, result = prefix+"/clusters/reliability-metrics", &fleetReliabilityReport{Names: names, Notices: notices}
		case "clusterReliability":
			params.Del("useListingPrices")
			params.Set("step", reliabilityStep(span))
			path, result = prefix+"/clusters/"+clusterID+"/reliability-metrics", &clusterReliabilityReport{}
		}
	}
	status, err := d.fetch(ctx, method, path, params, result)
	if detail, ok := result.(*workloadDetail); ok && ((namespace != "" && detail.Workload.Namespace != namespace) || !detail.Workload.matchesLabels(labels)) {
		result = &workloadDetail{}
	}
	return result, status, err
}

type reportCluster struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	OrganizationID string `json:"organizationId"`
}

func (d *Datasource) reportOrganization(ctx context.Context, needNames bool) (string, []reportCluster, []data.Notice, backend.Status, error) {
	if d.organizationID != "" && !needNames {
		return d.organizationID, nil, nil, backend.StatusOK, nil
	}
	var clusters struct {
		Items []reportCluster `json:"items"`
	}
	status, err := d.fetch(ctx, http.MethodGet, "/v1/kubernetes/external-clusters", nil, &clusters)
	if d.organizationID != "" {
		var notices []data.Notice
		if needNames && err != nil {
			notices = append(notices, data.Notice{Severity: data.NoticeSeverityWarning, Text: "Cluster names are unavailable; showing cluster IDs instead."})
		}
		return d.organizationID, clusters.Items, notices, backend.StatusOK, nil
	}
	if err != nil {
		return "", nil, nil, status, fmt.Errorf("could not detect the organization. Set Organization ID in the data source settings: %w", err)
	}
	ids := make(map[string]bool)
	for _, cluster := range clusters.Items {
		if organizationIDPattern.MatchString(cluster.OrganizationID) {
			ids[cluster.OrganizationID] = true
		}
	}
	if len(ids) == 1 {
		for id := range ids {
			return id, clusters.Items, nil, backend.StatusOK, nil
		}
	}
	return "", nil, nil, backend.StatusBadRequest, fmt.Errorf("set Organization ID in the data source settings to use this report")
}

type allocationReport struct {
	Items []struct {
		ID      string `json:"groupId"`
		Name    string `json:"groupName"`
		Summary struct {
			Demand    decimal `json:"totalCostOnDemand"`
			Spot      decimal `json:"totalCostSpot"`
			Fallback  decimal `json:"totalCostSpotFallback"`
			Workloads decimal `json:"workloadCount"`
		} `json:"summary"`
	} `json:"items"`
}

func allocationFrame(report allocationReport) *data.Frame {
	frame := data.NewFrame("Allocation group spend",
		data.NewField("Allocation group", nil, []string{}),
		data.NewField("Group ID", nil, []string{}),
		costField("On-demand cost"), costField("Spot cost"), costField("Spot fallback cost"),
		data.NewField("Workloads", nil, []*float64{}),
	)
	for _, row := range report.Items {
		name := row.Name
		if name == "" {
			name = row.ID
		}
		s := row.Summary
		frame.AppendRow(name, row.ID, s.Demand.value, s.Spot.value, s.Fallback.value, s.Workloads.value)
	}
	return frame
}

type resourceEfficiency struct {
	Provisioned *float64 `json:"provisioned"`
	Requested   *float64 `json:"requested"`
	Used        *float64 `json:"used"`
}

type efficiencyReport struct {
	Items []struct {
		Time   time.Time          `json:"timestamp"`
		CPU    resourceEfficiency `json:"cpuResources"`
		Memory resourceEfficiency `json:"ramResources"`
	} `json:"items"`
}

func cpuFrame(report efficiencyReport) *data.Frame {
	return efficiencyFrame(report, "CPU efficiency", "cores", false)
}

func memoryFrame(report efficiencyReport) *data.Frame {
	return efficiencyFrame(report, "Memory efficiency", "suffix: GiB", true)
}

func efficiencyFrame(report efficiencyReport, name, unit string, memory bool) *data.Frame {
	sort.SliceStable(report.Items, func(i, j int) bool { return report.Items[i].Time.Before(report.Items[j].Time) })
	frame := data.NewFrame(name, data.NewField("Time", nil, []time.Time{}))
	for _, label := range []string{"Provisioned", "Requested", "Used"} {
		field := data.NewField(label, nil, []*float64{})
		field.Config = &data.FieldConfig{Unit: unit}
		frame.Fields = append(frame.Fields, field)
	}
	for _, row := range report.Items {
		m := row.CPU
		if memory {
			m = row.Memory
		}
		frame.AppendRow(row.Time, m.Provisioned, m.Requested, m.Used)
	}
	return frame
}

type savingsCost struct {
	Actual      *float64 `json:"actualCost"`
	Baseline    *float64 `json:"projectedCost"`
	Total       *float64 `json:"totalSavings"`
	Nodes       *float64 `json:"autoscalerSavings"`
	Workloads   *float64 `json:"workloadAutoscalerSavings"`
	Hibernation *float64 `json:"hibernationSavings"`
}

type savingsReport struct {
	Summary *struct {
		Cost *savingsCost `json:"cost"`
	} `json:"summary"`
	Daily []struct {
		Time time.Time   `json:"timestamp"`
		Cost savingsCost `json:"cost"`
	} `json:"timelineItems"`
}

func savingsFrame(name string, fields ...*data.Field) *data.Frame {
	for _, label := range []string{"Actual cost", "Baseline cost", "Autoscaler savings", "Node autoscaler savings", "Workload autoscaler savings", "Hibernation savings"} {
		fields = append(fields, costField(label))
	}
	return data.NewFrame(name, fields...)
}

func (cost savingsCost) values() []any {
	return []any{cost.Actual, cost.Baseline, cost.Total, cost.Nodes, cost.Workloads, cost.Hibernation}
}

func savingsSummaryFrame(report savingsReport) *data.Frame {
	frame := savingsFrame("Savings over the selected range")
	if report.Summary != nil && report.Summary.Cost != nil {
		frame.AppendRow(report.Summary.Cost.values()...)
	}
	return frame
}

func dailySavingsFrame(report savingsReport) *data.Frame {
	sort.SliceStable(report.Daily, func(i, j int) bool { return report.Daily[i].Time.Before(report.Daily[j].Time) })
	frame := savingsFrame("Daily savings", data.NewField("Time", nil, []time.Time{}))
	for _, row := range report.Daily {
		frame.AppendRow(append([]any{row.Time}, row.Cost.values()...)...)
	}
	return frame
}

type costNamespacesReport struct {
	ClusterNamespaces []struct{ Namespaces []string }
}

func costNamespacesFrame(report costNamespacesReport) *data.Frame {
	frame := data.NewFrame("Cost namespaces", textField("Namespace"))
	for _, cluster := range report.ClusterNamespaces {
		for _, namespace := range cluster.Namespaces {
			frame.AppendRow(namespace)
		}
	}
	return frame
}
