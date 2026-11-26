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

type migrationFilters struct {
	Namespaces    []string `json:"namespaces,omitempty"`
	WorkloadKinds []string `json:"workloadKinds,omitempty"`
	WorkloadNames []string `json:"workloadNames,omitempty"`
	Statuses      []string `json:"statuses,omitempty"`
	StartTime     string   `json:"startTime"`
	EndTime       string   `json:"endTime"`
}

type migrationRow struct {
	ID, Namespace, WorkloadName, WorkloadKind, PodName, Status, TriggeredBy, FailureReason string
	InitiateTime                                                                           *time.Time
	WorkloadImpacted                                                                       *bool
}

type migrationReport struct {
	Items          []migrationRow
	NextPageCursor string
}

type migrationTimeline struct {
	Timeline []struct {
		Timestamp                *time.Time
		State, Duration, Message string
	}
}

func (d *Datasource) loadMigrationReport(ctx context.Context, cluster, migrationID string, filter migrationFilters) (any, backend.Status, error) {
	org, _, status, err := d.reportOrganization(ctx, false)
	if err != nil {
		return nil, status, err
	}
	prefix := "/reporting/v1beta/organizations/" + org + "/clusters/" + cluster
	if migrationID != "" {
		var timeline migrationTimeline
		status, err = d.fetch(ctx, http.MethodGet, prefix+"/container-live-migrations/"+url.PathEscape(migrationID), nil, &timeline)
		return &timeline, status, err
	}
	body, err := json.Marshal(filter)
	if err != nil {
		return nil, backend.StatusInternal, err
	}
	report := &migrationReport{}
	params := url.Values{"page.limit": {"100"}}
	seen := map[string]bool{}
	for {
		var page migrationReport
		status, err = d.fetchWithBody(ctx, http.MethodPost, prefix+"/container-live-migration-events", params, bytes.NewReader(body), &page)
		if err != nil {
			return nil, status, err
		}
		report.Items = append(report.Items, page.Items...)
		if page.NextPageCursor == "" {
			return report, backend.StatusOK, nil
		}
		if seen[page.NextPageCursor] {
			return nil, backend.StatusBadGateway, fmt.Errorf("Cast AI returned a repeated migration page")
		}
		seen[page.NextPageCursor] = true
		params.Set("page.cursor", page.NextPageCursor)
	}
}

func migrationEventsFrame(report migrationReport) *data.Frame {
	frame := data.NewFrame("Migration events",
		data.NewField("Migration ID", nil, []string{}), data.NewField("Namespace", nil, []string{}),
		data.NewField("Kind", nil, []string{}), data.NewField("Workload", nil, []string{}), data.NewField("Status", nil, []string{}),
		data.NewField("Started", nil, []*time.Time{}), data.NewField("Pod", nil, []string{}),
		data.NewField("Triggered by", nil, []string{}), data.NewField("Workload impacted", nil, []*bool{}), data.NewField("Failure reason", nil, []string{}))
	for _, row := range report.Items {
		frame.AppendRow(row.ID, row.Namespace, row.WorkloadKind, row.WorkloadName, row.Status, row.InitiateTime, row.PodName, row.TriggeredBy, row.WorkloadImpacted, row.FailureReason)
	}
	return frame
}

func migrationWorkloadsFrame(report migrationReport) *data.Frame {
	type workload struct{ namespace, kind, name string }
	counts := map[workload][3]int64{}
	order := []workload{}
	for _, row := range report.Items {
		key := workload{row.Namespace, row.WorkloadKind, row.WorkloadName}
		count, found := counts[key]
		if !found {
			order = append(order, key)
		}
		count[0]++
		switch strings.TrimPrefix(row.Status, "CONTAINER_LIVE_MIGRATION_STATUS_") {
		case "COMPLETED":
			count[1]++
		case "FAILED":
			count[2]++
		}
		counts[key] = count
	}
	frame := data.NewFrame("Migrations by workload",
		data.NewField("Namespace", nil, []string{}), data.NewField("Kind", nil, []string{}), data.NewField("Workload", nil, []string{}),
		data.NewField("Migrations", nil, []int64{}), data.NewField("Completed", nil, []int64{}), data.NewField("Failed", nil, []int64{}))
	for _, key := range order {
		count := counts[key]
		frame.AppendRow(key.namespace, key.kind, key.name, count[0], count[1], count[2])
	}
	return frame
}

func migrationTimelineFrame(report migrationTimeline) *data.Frame {
	frame := data.NewFrame("Migration timeline", data.NewField("Time", nil, []*time.Time{}),
		data.NewField("State", nil, []string{}), data.NewField("Duration", nil, []string{}), data.NewField("Message", nil, []string{}))
	sort.SliceStable(report.Timeline, func(i, j int) bool {
		a, b := report.Timeline[i].Timestamp, report.Timeline[j].Timestamp
		return a != nil && (b == nil || a.Before(*b))
	})
	for _, row := range report.Timeline {
		frame.AppendRow(row.Timestamp, row.State, row.Duration, row.Message)
	}
	return frame
}

func migrationFilterValue(value string) []string {
	if value = optionalWorkloadFilter(value); value != "" {
		return []string{value}
	}
	return nil
}
