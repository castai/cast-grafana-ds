package plugin

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/data"
)

type workloadClusters struct {
	Items []reportCluster `json:"items"`
}

func workloadClustersFrame(report workloadClusters) *data.Frame {
	frame := data.NewFrame("Cast AI clusters", data.NewField("Cluster", nil, []string{}), data.NewField("Cluster ID", nil, []string{}))
	for _, row := range report.Items {
		frame.AppendRow(row.Name, row.ID)
	}
	return frame
}

type workloadIdentity struct {
	ID                   string
	Labels               []struct{ Key, Value string }
	Name                 string
	Namespace            string
	Kind                 string
	ScalingPolicyName    string
	RecommendationStatus struct {
		Type          string
		LowConfidence *bool
	}
	CostsPerHour struct{ Requested, Recommended *float64 }
	Containers   []struct {
		Name           string
		Resources      struct{ Requests workloadQuantity }
		Recommendation struct{ Requests workloadQuantity }
	}
}

type workloadQuantity struct{ CPUCores, MemoryGiB *float64 }

type workloadList struct {
	Workloads  []workloadIdentity
	NextCursor string
}

func workloadPath(cluster string) string {
	return "/v1/workload-autoscaling/clusters/" + cluster + "/workloads"
}

func (d *Datasource) loadWorkloads(ctx context.Context, cluster, namespace string, labels []workloadLabel) (any, backend.Status, error) {
	report := &workloadList{}
	params := url.Values{"page.limit": {"100"}}
	if namespace != "" {
		params.Set("namespaces", namespace)
	}
	seen := map[string]bool{}
	for {
		var page workloadList
		status, err := d.fetch(ctx, http.MethodGet, workloadPath(cluster), params, &page)
		if err != nil {
			return nil, status, err
		}
		for _, workload := range page.Workloads {
			if workload.matchesLabels(labels) {
				report.Workloads = append(report.Workloads, workload)
			}
		}
		if page.NextCursor == "" {
			return report, backend.StatusOK, nil
		}
		if seen[page.NextCursor] {
			return nil, backend.StatusBadGateway, fmt.Errorf("repeated workload page from Cast AI")
		}
		seen[page.NextCursor] = true
		params.Set("page.cursor", page.NextCursor)
	}
}

func workloadListFrame(report workloadList) *data.Frame {
	frame := data.NewFrame("WOOP workload inventory",
		data.NewField("Workload", nil, []string{}), data.NewField("Workload ID", nil, []string{}),
		data.NewField("Namespace", nil, []string{}), data.NewField("Kind", nil, []string{}),
		data.NewField("Scaling policy", nil, []string{}), data.NewField("Recommendation status", nil, []string{}),
		data.NewField("Low confidence", nil, []*bool{}), resourceField("Requested cost per hour", "suffix: USD/h", nil), resourceField("Recommended cost per hour", "suffix: USD/h", nil))
	for _, w := range report.Workloads {
		frame.AppendRow(w.Name, w.ID, w.Namespace, w.Kind, w.ScalingPolicyName, w.RecommendationStatus.Type,
			w.RecommendationStatus.LowConfidence, w.CostsPerHour.Requested, w.CostsPerHour.Recommended)
	}
	return frame
}

type workloadDetail struct {
	Workload workloadIdentity
	Metrics  struct {
		Containers []struct {
			Name                string
			CPUCores, MemoryGiB []workloadPoint
		}
	}
}

type workloadPoint struct {
	Timestamp   time.Time
	Avg         *float64
	Requested   *float64 `json:"req"`
	Recommended *float64 `json:"rec"`
}

func workloadRecommendationsFrame(report workloadDetail) *data.Frame {
	frame := data.NewFrame("WOOP container recommendations",
		data.NewField("Container", nil, []string{}),
		resourceField("Requested CPU", "suffix: cores", nil), resourceField("Recommended CPU", "suffix: cores", nil),
		resourceField("Requested memory", "suffix: GiB", nil), resourceField("Recommended memory", "suffix: GiB", nil))
	for _, c := range report.Workload.Containers {
		current, next := c.Resources.Requests, c.Recommendation.Requests
		frame.AppendRow(c.Name, current.CPUCores, next.CPUCores, current.MemoryGiB, next.MemoryGiB)
	}
	return frame
}

func resourceField(name, unit string, labels data.Labels) *data.Field {
	field := data.NewField(name, labels, []*float64{})
	field.Config = &data.FieldConfig{Unit: unit}
	return field
}

func workloadCPUFrame(report workloadDetail) *data.Frame    { return workloadTrend(report, true) }
func workloadMemoryFrame(report workloadDetail) *data.Frame { return workloadTrend(report, false) }

func workloadTrend(report workloadDetail, cpu bool) *data.Frame {
	name, unit := "WOOP memory", "suffix: GiB"
	if cpu {
		name, unit = "WOOP CPU", "suffix: cores"
	}
	frame := data.NewFrame(name, data.NewField("Time", nil, []time.Time{}))
	buckets := map[time.Time]bool{}
	series := make([]map[time.Time]workloadPoint, 0, len(report.Metrics.Containers))
	for _, c := range report.Metrics.Containers {
		points := c.MemoryGiB
		if cpu {
			points = c.CPUCores
		}
		if len(points) == 0 {
			continue
		}
		byTime := map[time.Time]workloadPoint{}
		for _, p := range points {
			stamp := p.Timestamp.UTC()
			buckets[stamp] = true
			byTime[stamp] = p
		}
		series = append(series, byTime)
		for _, field := range []string{"Average usage", "Requested", "Recommended"} {
			frame.Fields = append(frame.Fields, resourceField(field, unit, data.Labels{"container": c.Name}))
		}
	}
	times := make([]time.Time, 0, len(buckets))
	for stamp := range buckets {
		times = append(times, stamp)
	}
	sort.Slice(times, func(i, j int) bool { return times[i].Before(times[j]) })
	for _, stamp := range times {
		row := []any{stamp}
		for _, byTime := range series {
			p := byTime[stamp]
			row = append(row, p.Avg, p.Requested, p.Recommended)
		}
		frame.AppendRow(row...)
	}
	return frame
}
