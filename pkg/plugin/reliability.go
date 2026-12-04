package plugin

import (
	"sort"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/data"
)

type fleetReliabilityReport struct {
	Names   map[string]string `json:"-"`
	Notices []data.Notice     `json:"-"`
	Items   []struct {
		ClusterID string   `json:"clusterId"`
		Requests  *float64 `json:"requestRate"`
		Errors    *float64 `json:"errorRate"`
		P50       *float64 `json:"latencyP50"`
		P95       *float64 `json:"latencyP95"`
		P99       *float64 `json:"latencyP99"`
	} `json:"items"`
}

func fleetReliabilityFrame(report fleetReliabilityReport) *data.Frame {
	frame := data.NewFrame("Reliability by cluster",
		data.NewField("Cluster", nil, []string{}),
		data.NewField("Cluster ID", nil, []string{}),
	)
	if len(report.Notices) > 0 {
		frame.AppendNotices(report.Notices...)
	}
	appendReliabilityFields(frame)
	for _, row := range report.Items {
		name := report.Names[row.ClusterID]
		if name == "" {
			name = row.ClusterID
		}
		frame.AppendRow(name, row.ClusterID, row.Requests, row.Errors, errorPercentage(row.Requests, row.Errors),
			milliseconds(row.P50), milliseconds(row.P95), milliseconds(row.P99))
	}
	return frame
}

type reliabilityMetric struct {
	Values []struct {
		Time  time.Time `json:"timestamp"`
		Value *float64  `json:"value"`
	} `json:"values"`
}

type clusterReliabilityReport struct {
	Requests     reliabilityMetric `json:"requestRate"`
	Errors       reliabilityMetric `json:"errorRate"`
	P50          reliabilityMetric `json:"latencyP50"`
	P95          reliabilityMetric `json:"latencyP95"`
	P99          reliabilityMetric `json:"latencyP99"`
	NoDataReason string            `json:"noDataReason"`
}

func clusterReliabilityFrame(report clusterReliabilityReport) *data.Frame {
	frame := data.NewFrame("Cluster reliability", data.NewField("Time", nil, []time.Time{}))
	appendReliabilityFields(frame)
	if report.NoDataReason == "NO_DATA_REASON_MISSING_RELIABILITY_METRICS" || report.NoDataReason == "NoDataReasonMissingReliabilityMetrics" {
		frame.AppendNotices(data.Notice{Severity: data.NoticeSeverityInfo, Text: "Enable Cast AI Reliability Metrics on this cluster to see traffic, errors, and latency."})
	}
	// Metrics can omit different buckets. Join by timestamp and keep missing samples null.
	rows := make(map[time.Time][5]*float64)
	for index, metric := range []reliabilityMetric{report.Requests, report.Errors, report.P50, report.P95, report.P99} {
		for _, point := range metric.Values {
			timestamp := point.Time.UTC()
			row := rows[timestamp]
			row[index] = point.Value
			rows[timestamp] = row
		}
	}
	times := make([]time.Time, 0, len(rows))
	for timestamp := range rows {
		times = append(times, timestamp)
	}
	sort.Slice(times, func(i, j int) bool { return times[i].Before(times[j]) })
	for _, timestamp := range times {
		row := rows[timestamp]
		frame.AppendRow(timestamp, row[0], row[1], errorPercentage(row[0], row[1]),
			milliseconds(row[2]), milliseconds(row[3]), milliseconds(row[4]))
	}
	return frame
}

func appendReliabilityFields(frame *data.Frame) {
	for _, m := range []struct{ name, unit string }{
		{"Request rate", "reqps"}, {"Error rate", "suffix: errors/s"}, {"Error rate (%)", "percent"},
		{"P50 latency", "ms"}, {"P95 latency", "ms"}, {"P99 latency", "ms"},
	} {
		field := data.NewField(m.name, nil, []*float64{})
		field.Config = &data.FieldConfig{Unit: m.unit}
		frame.Fields = append(frame.Fields, field)
	}
}

func errorPercentage(requests, errors *float64) *float64 {
	if requests == nil || *requests <= 0 || errors == nil {
		return nil
	}
	result := *errors / *requests * 100
	return &result
}

func milliseconds(seconds *float64) *float64 {
	if seconds == nil {
		return nil
	}
	result := *seconds * 1000
	return &result
}

func reliabilityStep(span time.Duration) string {
	switch {
	case span <= time.Hour:
		return "ONE_MINUTE"
	case span <= 24*time.Hour:
		return "FIVE_MINUTES"
	case span <= 14*24*time.Hour:
		return "ONE_HOUR"
	default:
		return "ONE_DAY"
	}
}
