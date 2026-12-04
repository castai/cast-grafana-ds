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

type clusterEfficiencyReport struct {
	Items []struct {
		ClusterID                                                                           string
		CPUOverprovisionedPercent, RAMOverprovisionedPercent, StorageOverprovisionedPercent *float64
	}
	NextCursor string
	Names      map[string]string `json:"-"`
	Notices    []data.Notice     `json:"-"`
}

func (d *Datasource) loadClusterEfficiency(ctx context.Context, params url.Values) (any, backend.Status, error) {
	report := &clusterEfficiencyReport{}
	params.Set("page.limit", "100")
	seen := map[string]bool{}
	for {
		var page clusterEfficiencyReport
		status, err := d.fetch(ctx, http.MethodGet, "/v1/cost-reports/organization/clusters/efficiency", params, &page)
		if err != nil {
			return nil, status, err
		}
		report.Items = append(report.Items, page.Items...)
		if page.NextCursor == "" {
			break
		}
		if seen[page.NextCursor] {
			return nil, backend.StatusBadGateway, fmt.Errorf("repeated cluster efficiency page from Cast AI")
		}
		seen[page.NextCursor] = true
		params.Set("page.cursor", page.NextCursor)
	}
	_, clusters, notices, status, err := d.reportOrganization(ctx, true)
	if err != nil {
		return nil, status, err
	}
	report.Notices = notices
	report.Names = map[string]string{}
	for _, cluster := range clusters {
		report.Names[cluster.ID] = cluster.Name
	}
	return report, backend.StatusOK, nil
}

func clusterEfficiencyFrame(report clusterEfficiencyReport) *data.Frame {
	frame := data.NewFrame("Cluster overprovisioning", data.NewField("Cluster", nil, []string{}), data.NewField("Cluster ID", nil, []string{}),
		resourceField("CPU overprovisioned", "percent", nil), resourceField("Memory overprovisioned", "percent", nil), resourceField("Storage overprovisioned", "percent", nil))
	if len(report.Notices) > 0 {
		frame.AppendNotices(report.Notices...)
	}
	for _, row := range report.Items {
		name := report.Names[row.ClusterID]
		if name == "" {
			name = row.ClusterID
		}
		frame.AppendRow(name, row.ClusterID, row.CPUOverprovisionedPercent, row.RAMOverprovisionedPercent, row.StorageOverprovisionedPercent)
	}
	return frame
}

type networkMeasurements struct {
	InternetCost, InterRegionCost, InterZoneCost, IntraZoneCost, CloudAPICost      decimal
	InternetBytes, InterRegionBytes, InterZoneBytes, IntraZoneBytes, CloudAPIBytes decimal
}

type networkReport struct {
	DailyItems []struct {
		Date                          time.Time
		EgressMetrics, IngressMetrics networkMeasurements
	}
}

func networkEgressCostFrame(report networkReport) *data.Frame {
	return networkFrame(report, "Egress cost", "currencyUSD", func(ingress, egress networkMeasurements) []any {
		return []any{egress.InternetCost.value, egress.InterRegionCost.value, egress.InterZoneCost.value, egress.IntraZoneCost.value, egress.CloudAPICost.value}
	})
}

func networkIngressCostFrame(report networkReport) *data.Frame {
	return networkFrame(report, "Ingress cost", "currencyUSD", func(ingress, egress networkMeasurements) []any {
		return []any{ingress.InternetCost.value, ingress.InterRegionCost.value, ingress.InterZoneCost.value, ingress.IntraZoneCost.value, ingress.CloudAPICost.value}
	})
}

func networkEgressBytesFrame(report networkReport) *data.Frame {
	return networkFrame(report, "Egress volume", "bytes", func(ingress, egress networkMeasurements) []any {
		return []any{egress.InternetBytes.value, egress.InterRegionBytes.value, egress.InterZoneBytes.value, egress.IntraZoneBytes.value, egress.CloudAPIBytes.value}
	})
}

func networkFrame(report networkReport, title, unit string, values func(networkMeasurements, networkMeasurements) []any) *data.Frame {
	sort.SliceStable(report.DailyItems, func(i, j int) bool { return report.DailyItems[i].Date.Before(report.DailyItems[j].Date) })
	frame := data.NewFrame(title, data.NewField("Time", nil, []time.Time{}))
	for _, name := range []string{"Internet", "Inter-region", "Inter-zone", "Intra-zone", "Cloud API"} {
		frame.Fields = append(frame.Fields, resourceField(name, unit, nil))
	}
	for _, day := range report.DailyItems {
		frame.AppendRow(append([]any{day.Date}, values(day.IngressMetrics, day.EgressMetrics)...)...)
	}
	return frame
}

type estimatedWorkloadSavingsReport struct {
	NextPageCursor string
	Items          []struct {
		Namespace, Name, Kind string
		Savings               struct{ EstimatedCPUSavings, EstimatedMemorySavings, EstimatedTotalSavings, SavingsSharePct *float64 }
		Usage                 struct{ CPUOriginalRequestedCores, CPURequestedCores, MemoryOriginalRequestedGibs, MemoryRequestedGibs *float64 }
	}
}

func (d *Datasource) loadEstimatedWorkloadSavings(ctx context.Context, cluster, namespace, kind, name string, params url.Values) (any, backend.Status, error) {
	org, _, _, status, err := d.reportOrganization(ctx, false)
	if err != nil {
		return nil, status, err
	}
	filter := struct {
		ClusterIDs    []string `json:"clusterIds"`
		Namespaces    []string `json:"namespaces,omitempty"`
		Kinds         []string `json:"kinds,omitempty"`
		WorkloadNames []string `json:"workloadNames,omitempty"`
	}{[]string{cluster}, migrationFilterValue(namespace), migrationFilterValue(kind), migrationFilterValue(name)}
	body, err := json.Marshal(filter)
	if err != nil {
		return nil, backend.StatusInternal, err
	}
	params.Set("page.limit", "100")
	params.Set("sort.field", "savings.estimatedTotalSavings")
	params.Set("sort.order", "DESC")
	var report estimatedWorkloadSavingsReport
	seen := map[string]bool{}
	for {
		var page estimatedWorkloadSavingsReport
		status, err = d.fetchWithBody(ctx, http.MethodPost, "/reporting/v1beta/organizations/"+org+"/workloads:runValueRealizationReport", params, bytes.NewReader(body), &page)
		if err != nil {
			return nil, status, err
		}
		report.Items = append(report.Items, page.Items...)
		if page.NextPageCursor == "" {
			return &report, backend.StatusOK, nil
		}
		if seen[page.NextPageCursor] {
			return nil, backend.StatusBadGateway, fmt.Errorf("repeated estimated savings page from Cast AI")
		}
		seen[page.NextPageCursor] = true
		params.Set("page.cursor", page.NextPageCursor)
	}
}

func estimatedWorkloadSavingsFrame(report estimatedWorkloadSavingsReport) *data.Frame {
	frame := data.NewFrame("Estimated workload optimization impact",
		data.NewField("Namespace", nil, []string{}), data.NewField("Kind", nil, []string{}), data.NewField("Workload", nil, []string{}),
		costField("Estimated total savings"), costField("Estimated CPU savings"), costField("Estimated memory savings"),
		resourceField("Savings share", "percent", nil), resourceField("Original CPU requests", "suffix: cores", nil), resourceField("CPU requests", "suffix: cores", nil),
		resourceField("Original memory requests", "suffix: GiB", nil), resourceField("Memory requests", "suffix: GiB", nil))
	for _, row := range report.Items {
		s, u := row.Savings, row.Usage
		frame.AppendRow(row.Namespace, row.Kind, row.Name, s.EstimatedTotalSavings, s.EstimatedCPUSavings, s.EstimatedMemorySavings, s.SavingsSharePct, u.CPUOriginalRequestedCores, u.CPURequestedCores, u.MemoryOriginalRequestedGibs, u.MemoryRequestedGibs)
	}
	return frame
}

type migrationSummaryReport struct {
	Summary *struct {
		migrationCounts
		EligibleWorkloads, NotEligibleWorkloads    decimal
		AvgColdStartDuration, AvgWarmStartDuration string
		EligibilityDataTimestamp                   *time.Time
	}
	Savings *struct {
		TotalStartupTimeSaved string
		QualifyingMigrations  decimal
	}
	Items []struct {
		Timestamp time.Time
		migrationCounts
	}
}

type migrationCounts struct {
	AttemptedMigrations, SuccessfulMigrations, FailedMigrations, DisruptedMigrations decimal
}

func (counts migrationCounts) values() []any {
	return []any{counts.AttemptedMigrations.value, counts.SuccessfulMigrations.value, counts.FailedMigrations.value, counts.DisruptedMigrations.value}
}

func migrationCountFields() []*data.Field {
	return []*data.Field{resourceField("Attempted", "none", nil), resourceField("Successful", "none", nil), resourceField("Failed", "none", nil), resourceField("Disrupted", "none", nil)}
}

func durationSeconds(value string) *float64 {
	duration, err := time.ParseDuration(value)
	if err != nil {
		return nil
	}
	seconds := duration.Seconds()
	return &seconds
}

func migrationTotalsFrame(report migrationSummaryReport) *data.Frame {
	frame := data.NewFrame("Cluster migration outcomes", append(migrationCountFields(),
		resourceField("Eligible workloads", "none", nil), resourceField("Ineligible workloads", "none", nil),
		resourceField("Average cold startup", "s", nil), resourceField("Average warm startup", "s", nil),
		resourceField("Startup time saved", "s", nil), resourceField("Qualifying migrations", "none", nil),
		data.NewField("Eligibility measured at", nil, []*time.Time{}))...)
	if s := report.Summary; s != nil {
		var saved, qualifying *float64
		if report.Savings != nil {
			saved = durationSeconds(report.Savings.TotalStartupTimeSaved)
			qualifying = report.Savings.QualifyingMigrations.value
		}
		frame.AppendRow(append(s.values(), s.EligibleWorkloads.value, s.NotEligibleWorkloads.value, durationSeconds(s.AvgColdStartDuration), durationSeconds(s.AvgWarmStartDuration), saved, qualifying, s.EligibilityDataTimestamp)...)
	}
	return frame
}

func migrationDailyFrame(report migrationSummaryReport) *data.Frame {
	frame := data.NewFrame("Daily cluster migration outcomes", append([]*data.Field{data.NewField("Time", nil, []time.Time{})}, migrationCountFields()...)...)
	sort.SliceStable(report.Items, func(i, j int) bool { return report.Items[i].Timestamp.Before(report.Items[j].Timestamp) })
	for _, day := range report.Items {
		frame.AppendRow(append([]any{day.Timestamp}, day.values()...)...)
	}
	return frame
}
