package plugin

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/data"
)

// Cast AI serializes decimal cost values as JSON strings.
type decimal struct {
	value *float64
}

func (d *decimal) UnmarshalJSON(raw []byte) error {
	text := strings.Trim(string(raw), "\"")
	d.value = nil
	if text == "" || string(raw) == "null" {
		return nil
	}
	var number json.Number
	if err := json.Unmarshal([]byte(text), &number); err != nil {
		return err
	}
	value, err := strconv.ParseFloat(string(number), 64)
	if err != nil || math.IsNaN(value) || math.IsInf(value, 0) {
		return fmt.Errorf("invalid decimal")
	}
	d.value = &value
	return nil
}

type costSummary struct {
	Change             decimal `json:"totalCostPercentChange"`
	CPUProvisioned     decimal `json:"cpuProvisioned"`
	MemoryProvisioned  decimal `json:"ramProvisioned"`
	GPUProvisioned     decimal `json:"gpuProvisioned"`
	StorageProvisioned decimal `json:"storageProvisioned"`
	Total              decimal `json:"totalCost"`
	CPU                decimal `json:"cpuCost"`
	Memory             decimal `json:"ramCost"`
	Storage            decimal `json:"storageCost"`
	GPU                decimal `json:"gpuCost"`
	TPU                decimal `json:"tpuCost"`
	Demand             decimal `json:"costOnDemand"`
	Spot               decimal `json:"costSpot"`
	Fallback           decimal `json:"costFallback"`
}

type datedCost struct {
	Time time.Time `json:"timestamp"`
	Cost decimal   `json:"value"`
}

type clusterCostRow struct {
	ID      string `json:"clusterId"`
	Name    string `json:"clusterName"`
	Summary costSummary
}

type clusterCostSeries struct {
	ClusterID string
	Items     []datedCost
}

type costReport struct {
	Intraday    bool                `json:"-"`
	TopClusters []clusterCostSeries `json:"topClustersCost"`
	Summary     *costSummary
	Clusters    []clusterCostRow
	Daily       []datedCost   `json:"totalDailyCost"`
	Notices     []data.Notice `json:"-"`
}

func costTrendField(report costReport, labels data.Labels) *data.Field {
	if report.Intraday {
		return resourceField("Compute cost rate", "suffix: USD/h", labels)
	}
	return resourceField("Compute cost", "currencyUSD", labels)
}

func newCostFrame(report costReport, name string, fields ...*data.Field) *data.Frame {
	frame := data.NewFrame(name, fields...)
	if len(report.Notices) > 0 {
		frame.AppendNotices(report.Notices...)
	}
	return frame
}

func dailyCostFrame(report costReport) *data.Frame {
	report.Daily = append([]datedCost(nil), report.Daily...)
	sort.SliceStable(report.Daily, func(i, j int) bool {
		return report.Daily[i].Time.Before(report.Daily[j].Time)
	})
	frame := newCostFrame(report, "Daily compute cost",
		data.NewField("Time", nil, []time.Time{}),
		costTrendField(report, nil),
	)
	for _, day := range report.Daily {
		frame.AppendRow(day.Time, day.Cost.value)
	}
	return frame
}

func costSummaryFrame(report costReport) *data.Frame {
	frame := newCostFrame(report, "Organization cost", costFields()...)
	if report.Summary != nil {
		frame.AppendRow(report.Summary.values()...)
	}
	return frame
}

func clusterCostFrame(report costReport) *data.Frame {
	fields := []*data.Field{
		data.NewField("Cluster", nil, []string{}),
		data.NewField("Cluster ID", nil, []string{}),
	}
	frame := newCostFrame(report, "Cost by cluster", append(fields, costFields()...)...)
	for _, cluster := range report.Clusters {
		name := cluster.Name
		if name == "" {
			name = cluster.ID
		}
		frame.AppendRow(append([]any{name, cluster.ID}, cluster.Summary.values()...)...)
	}
	return frame
}

func costFields() []*data.Field {
	return []*data.Field{
		costField("Compute cost"), costField("CPU cost"), costField("Memory cost"),
		costField("Storage cost"), costField("GPU cost"), costField("TPU cost"),
		costField("On-demand cost"), costField("Spot cost"), costField("Spot fallback cost"),
		resourceField("Spend change vs. prior period", "percent", nil),
		resourceField("Provisioned CPU", "suffix: cores", nil),
		resourceField("Provisioned memory", "suffix: GiB", nil),
		resourceField("Provisioned GPUs", "none", nil),
		resourceField("Provisioned storage", "suffix: GiB", nil),
	}
}

func costField(name string) *data.Field {
	field := data.NewField(name, nil, []*float64{})
	field.Config = &data.FieldConfig{Unit: "currencyUSD"}
	return field
}

func (s costSummary) values() []any {
	return []any{s.Total.value, s.CPU.value, s.Memory.value, s.Storage.value, s.GPU.value,
		s.TPU.value, s.Demand.value, s.Spot.value, s.Fallback.value, s.Change.value, s.CPUProvisioned.value, s.MemoryProvisioned.value, s.GPUProvisioned.value, s.StorageProvisioned.value}
}

func topClusterCostFrame(report costReport) *data.Frame {
	names := map[string]string{}
	for _, cluster := range report.Clusters {
		names[cluster.ID] = cluster.Name
	}
	frame := newCostFrame(report, "Top cluster spend", data.NewField("Time", nil, []time.Time{}))
	dates := map[time.Time]bool{}
	series := make([]map[time.Time]*float64, 0, len(report.TopClusters))
	for _, cluster := range report.TopClusters {
		name := names[cluster.ClusterID]
		if name == "" {
			name = cluster.ClusterID
		}
		frame.Fields = append(frame.Fields, costTrendField(report, data.Labels{"cluster": name, "cluster_id": cluster.ClusterID}))
		values := map[time.Time]*float64{}
		for _, item := range cluster.Items {
			timestamp := item.Time.UTC()
			dates[timestamp] = true
			values[timestamp] = item.Cost.value
		}
		series = append(series, values)
	}
	ordered := make([]time.Time, 0, len(dates))
	for date := range dates {
		ordered = append(ordered, date)
	}
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].Before(ordered[j]) })
	for _, date := range ordered {
		row := []any{date}
		for _, values := range series {
			row = append(row, values[date])
		}
		frame.AppendRow(row...)
	}
	return frame
}
