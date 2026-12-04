package plugin

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/data"
)

type operationsPage[T any] struct {
	Items                      []T
	Events                     []T
	NextCursor, NextPageCursor string
	Notices                    []data.Notice `json:"-"`
}

func collectOperations[T any](ctx context.Context, d *Datasource, path string, params url.Values, cursorParam string, limit int) (any, backend.Status, error) {
	result := &operationsPage[T]{}
	seen := map[string]bool{}
	for {
		var page operationsPage[T]
		status, err := d.fetch(ctx, http.MethodGet, path, params, &page)
		if err != nil {
			return nil, status, err
		}
		result.Items = append(result.Items, page.Items...)
		result.Items = append(result.Items, page.Events...)
		if limit > 0 && len(result.Items) >= limit {
			result.Items = result.Items[:limit]
			result.Notices = append(result.Notices, data.Notice{Severity: data.NoticeSeverityWarning, Text: fmt.Sprintf("This report is limited to %d results. Additional matching items may be omitted.", limit)})
			return result, backend.StatusOK, nil
		}
		cursor := page.NextCursor
		if cursor == "" {
			cursor = page.NextPageCursor
		}
		if cursor == "" {
			return result, backend.StatusOK, nil
		}
		if seen[cursor] {
			return nil, backend.StatusBadGateway, fmt.Errorf("repeated page from Cast AI")
		}
		seen[cursor] = true
		params.Set(cursorParam, cursor)
	}
}

type inventoryNode struct {
	ID, Name, InstanceType, Zone, InstanceArchitecture string
	State                                              struct{ Phase string }
	SpotConfig                                         *struct{ IsSpot bool }
	Unschedulable                                      *bool
	InstancePrice                                      decimal
	Resources                                          struct {
		CPUAllocatableMilli, CPURequestsMilli, MemAllocatableMib, MemRequestsMib *float64
	}
}

type nodePrice struct {
	ID            string
	TotalPrice    decimal
	PricingPeriod struct {
		StartTime time.Time
		EndTime   *time.Time
	}
}

func (d *Datasource) loadInventoryNodes(ctx context.Context, cluster string) (any, backend.Status, error) {
	raw, status, err := collectOperations[inventoryNode](ctx, d, "/v1/kubernetes/external-clusters/"+cluster+"/nodes", url.Values{"page.limit": {"100"}}, "page.cursor", 0)
	if err != nil {
		return nil, status, err
	}
	inventory := raw.(*operationsPage[inventoryNode])
	var pricing struct{ Nodes []nodePrice }
	if _, err := d.fetch(ctx, http.MethodGet, "/v1/pricing/clusters/"+cluster+"/nodes", nil, &pricing); err != nil {
		inventory.Notices = append(inventory.Notices, data.Notice{Severity: data.NoticeSeverityWarning, Text: "Node prices are unavailable; inventory is shown without current prices."})
		return inventory, backend.StatusOK, nil
	}
	byID := map[string]nodePrice{}
	for _, price := range pricing.Nodes {
		if price.ID == "" || price.TotalPrice.value == nil || price.PricingPeriod.EndTime != nil {
			continue
		}
		if current, ok := byID[price.ID]; !ok || price.PricingPeriod.StartTime.After(current.PricingPeriod.StartTime) {
			byID[price.ID] = price
		}
	}
	for i := range inventory.Items {
		if price, ok := byID[inventory.Items[i].ID]; ok {
			inventory.Items[i].InstancePrice = price.TotalPrice
		}
	}
	return inventory, backend.StatusOK, nil
}

func scaledValue(value *float64, divisor float64) *float64 {
	if value == nil {
		return nil
	}
	scaled := *value / divisor
	return &scaled
}

func inventoryNodesFrame(report operationsPage[inventoryNode]) *data.Frame {
	frame := data.NewFrame("Nodes", textField("Node"), textField("State"), textField("Instance type"), textField("Zone"), textField("Architecture"),
		data.NewField("Spot", nil, []*bool{}), data.NewField("Unschedulable", nil, []*bool{}), resourceField("Instance price", "suffix: USD/h", nil),
		resourceField("Allocatable CPU", "suffix: cores", nil), resourceField("Requested CPU", "suffix: cores", nil),
		resourceField("Allocatable memory", "suffix: GiB", nil), resourceField("Requested memory", "suffix: GiB", nil))
	if len(report.Notices) > 0 {
		frame.AppendNotices(report.Notices...)
	}
	for _, n := range report.Items {
		var spot *bool
		if n.SpotConfig != nil {
			spot = &n.SpotConfig.IsSpot
		}
		r := n.Resources
		frame.AppendRow(n.Name, n.State.Phase, n.InstanceType, n.Zone, n.InstanceArchitecture, spot, n.Unschedulable, n.InstancePrice.value,
			scaledValue(r.CPUAllocatableMilli, 1000), scaledValue(r.CPURequestsMilli, 1000), scaledValue(r.MemAllocatableMib, 1024), scaledValue(r.MemRequestsMib, 1024))
	}
	return frame
}

type inventoryAllocationGroup struct {
	ID, Name  string
	UpdatedAt *time.Time
	Filter    struct {
		ClusterIDs, Namespaces             []string
		Labels, NodeLabels                 []struct{ Label, Value string }
		LabelsOperator, NodeLabelsOperator string
	}
}

func inventoryGroupsFrame(report operationsPage[inventoryAllocationGroup]) *data.Frame {
	frame := data.NewFrame("Allocation group definitions", textField("Group"), textField("ID"), textField("Cluster IDs"), textField("Namespaces"),
		textField("Workload labels"), textField("Workload label operator"), textField("Node labels"), textField("Node label operator"), data.NewField("Updated", nil, []*time.Time{}))
	for _, g := range report.Items {
		f := g.Filter
		format := func(labels []struct{ Label, Value string }) string {
			values := make([]string, 0, len(labels))
			for _, label := range labels {
				values = append(values, label.Label+"="+label.Value)
			}
			return strings.Join(values, ", ")
		}
		frame.AppendRow(g.Name, g.ID, strings.Join(f.ClusterIDs, ", "), strings.Join(f.Namespaces, ", "), format(f.Labels), f.LabelsOperator, format(f.NodeLabels), f.NodeLabelsOperator, g.UpdatedAt)
	}
	return frame
}

type optimizationConstraint struct {
	Resource       struct{ ResourceName, ResourceKind, ResourceNamespace string }
	RestrictionIDs []string
}

func constraintsFrame(report operationsPage[optimizationConstraint]) *data.Frame {
	frame := data.NewFrame("Optimization constraints", textField("Namespace"), textField("Kind"), textField("Resource"),
		data.NewField("Constraint count", nil, []int64{}), textField("Restriction IDs"))
	for _, row := range report.Items {
		r := row.Resource
		frame.AppendRow(r.ResourceNamespace, r.ResourceKind, r.ResourceName, int64(len(row.RestrictionIDs)), strings.Join(row.RestrictionIDs, ", "))
	}
	return frame
}

type rebalancingPlan struct {
	RebalancingPlanID, Status, ScheduleID string
	CreatedAt, TriggeredAt, FinishedAt    *time.Time
	RebalancingNodeIDs                    []string
}

func rebalancingFrame(report operationsPage[rebalancingPlan]) *data.Frame {
	frame := data.NewFrame("Rebalancing plans", textField("Plan ID"), textField("Status"),
		data.NewField("Created", nil, []*time.Time{}), data.NewField("Triggered", nil, []*time.Time{}), data.NewField("Finished", nil, []*time.Time{}),
		data.NewField("Selected nodes", nil, []int64{}), textField("Schedule ID"))
	if len(report.Notices) > 0 {
		frame.AppendNotices(report.Notices...)
	}
	for _, row := range report.Items {
		frame.AppendRow(row.RebalancingPlanID, row.Status, row.CreatedAt, row.TriggeredAt, row.FinishedAt, int64(len(row.RebalancingNodeIDs)), row.ScheduleID)
	}
	return frame
}

type auditEvent struct {
	EventID, ClusterID, SourceService, EventDomainText, EventActionText, EventResourceText, EventSeverityText, Description string
	OccurredAt                                                                                                             *time.Time
}

func auditEventsFrame(report operationsPage[auditEvent]) *data.Frame {
	sort.SliceStable(report.Items, func(i, j int) bool {
		a, b := report.Items[i].OccurredAt, report.Items[j].OccurredAt
		return a != nil && (b == nil || a.After(*b))
	})
	frame := data.NewFrame("Cast AI event logs", data.NewField("Time", nil, []*time.Time{}), textField("Severity"), textField("Domain"), textField("Action"),
		textField("Resource"), textField("Description"), textField("Source"), textField("Cluster ID"), textField("Event ID"))
	if len(report.Notices) > 0 {
		frame.AppendNotices(report.Notices...)
	}
	for _, e := range report.Items {
		frame.AppendRow(e.OccurredAt, e.EventSeverityText, e.EventDomainText, e.EventActionText, e.EventResourceText, e.Description, e.SourceService, e.ClusterID, e.EventID)
	}
	return frame
}

func textField(name string) *data.Field { return data.NewField(name, nil, []string{}) }
