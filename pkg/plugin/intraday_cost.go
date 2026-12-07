package plugin

import (
	"context"
	"math"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"sync"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/data"
)

type intradayClusterCost struct {
	Summary *struct {
		TotalCost, TotalCPUCost, TotalRAMCost, TotalGPUCost, TotalTPUCost, TotalStorageCost decimal
		TotalCostOnDemand, TotalCostSpot, TotalCostSpotFallback                             decimal
		AvgCPUCount, AvgRAMGib, AvgGPUCount, AvgStorageGib                                  decimal
	}
	Items []struct {
		Timestamp                                             time.Time
		CostOnDemand, CostSpot, CostSpotFallback, StorageCost decimal
	}
}

func sumDecimals(values ...decimal) decimal {
	var result *float64
	for _, value := range values {
		if value.value == nil {
			continue
		}
		if result == nil {
			result = new(float64)
		}
		*result += *value.value
	}
	return decimal{value: result}
}

func sumCostDecimals(values ...decimal) (decimal, error) {
	var result *float64
	for _, value := range values {
		if value.value == nil {
			continue
		}
		if result == nil {
			result = new(float64)
		}
		*result += *value.value
		if math.IsNaN(*result) || math.IsInf(*result, 0) {
			return decimal{}, backend.DownstreamErrorf("invalid aggregated values from Cast AI")
		}
	}
	return decimal{value: result}, nil
}

func addCostSummaries(a, b costSummary) (costSummary, error) {
	result := costSummary{}
	fields := []struct {
		target *decimal
		a, b   decimal
	}{
		{&result.Total, a.Total, b.Total}, {&result.CPU, a.CPU, b.CPU}, {&result.Memory, a.Memory, b.Memory},
		{&result.Storage, a.Storage, b.Storage}, {&result.GPU, a.GPU, b.GPU}, {&result.TPU, a.TPU, b.TPU},
		{&result.Demand, a.Demand, b.Demand}, {&result.Spot, a.Spot, b.Spot}, {&result.Fallback, a.Fallback, b.Fallback},
		{&result.CPUProvisioned, a.CPUProvisioned, b.CPUProvisioned}, {&result.MemoryProvisioned, a.MemoryProvisioned, b.MemoryProvisioned},
		{&result.GPUProvisioned, a.GPUProvisioned, b.GPUProvisioned}, {&result.StorageProvisioned, a.StorageProvisioned, b.StorageProvisioned},
	}
	for _, field := range fields {
		value, err := sumCostDecimals(field.a, field.b)
		if err != nil {
			return costSummary{}, err
		}
		*field.target = value
	}
	return result, nil
}

type intradayCostCache struct {
	mu      sync.Mutex
	key     string
	report  any
	status  backend.Status
	err     error
	expires time.Time
}

func (d *Datasource) loadIntradayCost(ctx context.Context, span time.Duration, params url.Values) (any, backend.Status, error) {
	key := params.Encode()
	cache := &d.intraday
	cache.mu.Lock()
	defer cache.mu.Unlock()
	if cache.key == key && time.Now().Before(cache.expires) {
		return cache.report, cache.status, cache.err
	}
	if err := ctx.Err(); err != nil {
		return nil, backend.StatusBadGateway, err
	}
	report, status, err := d.fetchIntradayCost(ctx, span, params)
	if ctx.Err() == nil {
		cache.key, cache.report, cache.status, cache.err = key, report, status, err
		cache.expires = time.Now().Add(10 * time.Second)
	}
	return report, status, err
}

func (d *Datasource) fetchIntradayCost(ctx context.Context, span time.Duration, params url.Values) (any, backend.Status, error) {
	var roster struct{ Items []struct{ ClusterID string } }
	status, err := d.fetch(ctx, http.MethodGet, "/v1/cost-reports/organization/daily-cost", params, &roster)
	if err != nil {
		return nil, status, err
	}
	_, clusters, notices, _, _ := d.reportOrganization(ctx, true)
	names := map[string]string{}
	for _, cluster := range clusters {
		names[cluster.ID] = cluster.Name
	}
	step := 3600
	if span < 3*time.Hour {
		step = 300
	}

	params.Set("stepSeconds", strconv.Itoa(step))

	type result struct {
		cost   intradayClusterCost
		status backend.Status
		err    error
	}
	results := make([]result, len(roster.Items))
	slots := make(chan struct{}, 3)
	workerCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	var workers sync.WaitGroup
	var failureOnce sync.Once
	var firstStatus backend.Status
	var firstErr error
schedule:
	for index, cluster := range roster.Items {
		select {
		case slots <- struct{}{}:
		case <-workerCtx.Done():
			break schedule
		}
		workers.Go(func() {
			defer func() { <-slots }()
			output := &results[index]
			output.status, output.err = d.fetch(workerCtx, http.MethodGet, "/v1/cost-reports/clusters/"+url.PathEscape(cluster.ClusterID)+"/cost", params, &output.cost)
			if output.err != nil {
				failureOnce.Do(func() {
					firstStatus = output.status
					firstErr = output.err
					cancel()
				})
			}
		})
	}
	workers.Wait()
	if firstErr != nil {
		return nil, firstStatus, firstErr
	}
	if err := ctx.Err(); err != nil {
		return nil, backend.StatusBadGateway, err
	}
	report := &costReport{Intraday: true, Notices: notices}
	totals := map[time.Time]decimal{}
	missingSummary := false
	for index, result := range results {
		if result.err != nil {
			return nil, result.status, result.err
		}
		if len(result.cost.Items) == 0 {
			continue
		}
		cluster := roster.Items[index]
		summary := costSummary{}
		if s := result.cost.Summary; s != nil {
			summary = costSummary{
				Total: s.TotalCost, CPU: s.TotalCPUCost, Memory: s.TotalRAMCost, GPU: s.TotalGPUCost, TPU: s.TotalTPUCost, Storage: s.TotalStorageCost,
				Demand: s.TotalCostOnDemand, Spot: s.TotalCostSpot, Fallback: s.TotalCostSpotFallback,
				CPUProvisioned: s.AvgCPUCount, MemoryProvisioned: s.AvgRAMGib, GPUProvisioned: s.AvgGPUCount, StorageProvisioned: s.AvgStorageGib,
			}
			if report.Summary == nil {
				report.Summary = &costSummary{}
			}
			combined, err := addCostSummaries(*report.Summary, summary)
			if err != nil {
				return nil, backend.StatusBadGateway, err
			}
			*report.Summary = combined
		} else {
			missingSummary = true
		}
		report.Clusters = append(report.Clusters, clusterCostRow{ID: cluster.ClusterID, Name: names[cluster.ClusterID], Summary: summary})
		trend := clusterCostSeries{ClusterID: cluster.ClusterID}
		for _, item := range result.cost.Items {
			rate, err := sumCostDecimals(item.CostOnDemand, item.CostSpot, item.CostSpotFallback, item.StorageCost)
			if err != nil {
				return nil, backend.StatusBadGateway, err
			}
			timestamp := item.Timestamp.UTC()
			trend.Items = append(trend.Items, datedCost{Time: timestamp, Cost: rate})
			total, err := sumCostDecimals(totals[timestamp], rate)
			if err != nil {
				return nil, backend.StatusBadGateway, err
			}
			totals[timestamp] = total
		}
		report.TopClusters = append(report.TopClusters, trend)
	}
	for timestamp, rate := range totals {
		report.Daily = append(report.Daily, datedCost{Time: timestamp, Cost: rate})
	}
	if missingSummary {
		report.Summary = nil
		report.Notices = append(report.Notices, data.Notice{Severity: data.NoticeSeverityWarning, Text: "Some cluster cost summaries are unavailable; organization totals are unknown. Trends contain reported samples."})
	}
	sort.SliceStable(report.TopClusters, func(i, j int) bool {
		totalsByID := func(id string) float64 {
			for _, row := range report.Clusters {
				if row.ID == id && row.Summary.Total.value != nil {
					return *row.Summary.Total.value
				}
			}
			return 0
		}
		return totalsByID(report.TopClusters[i].ClusterID) > totalsByID(report.TopClusters[j].ClusterID)
	})
	if len(report.TopClusters) > 5 {
		report.TopClusters = report.TopClusters[:5]
	}
	return report, backend.StatusOK, nil
}

func costPercentChange(current, baseline float64) (float64, error) {
	change := (current - baseline) / baseline * 100
	if math.IsNaN(change) || math.IsInf(change, 0) {
		return 0, backend.DownstreamErrorf("invalid aggregated values from Cast AI")
	}
	return change, nil
}

func (d *Datasource) loadCostChange(ctx context.Context, span time.Duration, params url.Values) (any, backend.Status, error) {
	start, err := time.Parse(time.RFC3339, params.Get("startTime"))
	if err != nil {
		return nil, backend.StatusBadRequest, err
	}
	listing := params.Get("useListingPrices") == "true"
	previousParams := reportParams(start.Add(-span), start, listing)
	raw, status, err := d.loadReport(ctx, "cost", "", "", "", "", "", nil, span, params)
	if err != nil {
		return nil, status, err
	}
	current := *raw.(*costReport)
	if current.Summary == nil || current.Summary.Total.value == nil || current.Summary.Change.value != nil {
		return &current, backend.StatusOK, nil
	}
	raw, status, err = d.loadReport(ctx, "cost", "", "", "", "", "", nil, span, previousParams)
	if err != nil {
		return nil, status, err
	}
	previous := raw.(*costReport).Summary
	if previous == nil || previous.Total.value == nil || *previous.Total.value == 0 {
		return &current, backend.StatusOK, nil
	}
	summary := *current.Summary
	baseline := *previous.Total.value
	change, err := costPercentChange(*summary.Total.value, baseline)
	if err != nil {
		return nil, backend.StatusBadGateway, err
	}
	summary.Change.value = &change
	current.Summary = &summary
	return &current, backend.StatusOK, nil
}
