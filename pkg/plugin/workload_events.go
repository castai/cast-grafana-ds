package plugin

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/data"
)

type workloadEvents struct {
	Items []struct {
		CreatedAt time.Time
		Type      string
	}
	NextCursor string
}

func (d *Datasource) loadWorkloadEvents(ctx context.Context, cluster, workload, namespace string, labels []workloadLabel, rangeParams url.Values) (any, backend.Status, error) {
	events := &workloadEvents{}
	if namespace != "" || len(labels) != 0 {
		var detail workloadDetail
		status, err := d.fetch(ctx, http.MethodGet, workloadPath(cluster)+"/"+workload, nil, &detail)
		if err != nil {
			return nil, status, err
		}
		if (namespace != "" && detail.Workload.Namespace != namespace) || !detail.Workload.matchesLabels(labels) {
			return events, backend.StatusOK, nil
		}
	}
	params := url.Values{
		"workloadId": {workload},
		"fromDate":   {rangeParams.Get("startTime")},
		"toDate":     {rangeParams.Get("endTime")},
		"page.limit": {"100"},
	}
	seen := map[string]bool{}
	for {
		var page workloadEvents
		status, err := d.fetch(ctx, http.MethodGet, "/v1/workload-autoscaling/clusters/"+cluster+"/workload-events", params, &page)
		if err != nil {
			return nil, status, err
		}
		events.Items = append(events.Items, page.Items...)
		if page.NextCursor == "" {
			return events, backend.StatusOK, nil
		}
		if seen[page.NextCursor] {
			return nil, backend.StatusBadGateway, fmt.Errorf("Cast AI returned a repeated workload event page")
		}
		seen[page.NextCursor] = true
		params.Set("page.cursor", page.NextCursor)
	}
}

func workloadEventsFrame(report workloadEvents) *data.Frame {
	frame := data.NewFrame("WOOP workload events", data.NewField("Time", nil, []time.Time{}), data.NewField("Event", nil, []string{}))
	for _, event := range report.Items {
		frame.AppendRow(event.CreatedAt, event.Type)
	}
	return frame
}
