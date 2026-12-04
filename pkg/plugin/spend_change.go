package plugin

import (
	"context"
	"errors"
	"net/url"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/data"
)

type workloadSpendChange struct {
	current, previous *workloadCostList
}

func (d *Datasource) loadWorkloadSpendChange(ctx context.Context, cluster, namespace, workloadKind, workloadName string, labels []workloadLabel, span time.Duration, params url.Values) (any, backend.Status, error) {
	start, err := time.Parse(time.RFC3339, params.Get("startTime"))
	if err != nil || span < time.Second {
		return nil, backend.StatusBadRequest, errors.New("select a comparison range of at least one second")
	}
	previousParams := url.Values{
		"startTime": {start.Add(-span).Format(time.RFC3339)},
		"endTime":   {params.Get("startTime")},
	}
	if params.Has("useListingPrices") {
		previousParams.Set("useListingPrices", params.Get("useListingPrices"))
	}
	current, status, err := d.loadWorkloadCosts(ctx, cluster, namespace, workloadKind, workloadName, labels, params)
	if err != nil {
		return nil, status, err
	}
	previous, status, err := d.loadWorkloadCosts(ctx, cluster, namespace, workloadKind, workloadName, labels, previousParams)
	if err != nil {
		return nil, status, err
	}
	return &workloadSpendChange{
		current:  scopeWorkloadCosts(current.(*workloadCostList), namespace, workloadKind, workloadName),
		previous: scopeWorkloadCosts(previous.(*workloadCostList), namespace, workloadKind, workloadName),
	}, backend.StatusOK, nil
}

func workloadSpendChangeFrame(report workloadSpendChange) *data.Frame {
	type identity struct{ namespace, kind, name string }
	rows := make(map[identity][2]decimal)
	order := make([]identity, 0)
	zero := 0.0
	for i, period := range []*workloadCostList{report.current, report.previous} {
		for _, item := range period.Items {
			key := identity{item.Namespace, item.WorkloadType, item.WorkloadName}
			values, exists := rows[key]
			if !exists {
				order = append(order, key)
				values = [2]decimal{{value: &zero}, {value: &zero}}
			}
			values[i] = item.Cost.TotalCost
			rows[key] = values
		}
	}
	frame := data.NewFrame("Workload spend change",
		data.NewField("Workload", nil, []string{}), data.NewField("Namespace", nil, []string{}), data.NewField("Kind", nil, []string{}),
		costField("Current spend"), costField("Previous spend"), costField("Change"))
	for _, key := range order {
		values := rows[key]
		var change *float64
		if values[0].value != nil && values[1].value != nil {
			delta := *values[0].value - *values[1].value
			change = &delta
		}
		frame.AppendRow(key.name, key.namespace, key.kind, values[0].value, values[1].value, change)
	}
	return frame
}
