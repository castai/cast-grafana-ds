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

type nodeStorageReport struct {
	Nodes []struct {
		NodeName                                                string
		AllocatableBytes, UsedBytes, RequestedBytes, TotalBytes decimal
	}
}

func nodeStorageFrame(report nodeStorageReport) *data.Frame {
	frame := data.NewFrame("Node storage", textField("Node"), resourceField("Capacity", "bytes", nil),
		resourceField("Allocatable", "bytes", nil), resourceField("Requested", "bytes", nil), resourceField("Used", "bytes", nil))
	for _, node := range report.Nodes {
		frame.AppendRow(node.NodeName, node.TotalBytes.value, node.AllocatableBytes.value, node.RequestedBytes.value, node.UsedBytes.value)
	}
	return frame
}

type idleDiskRow struct {
	Project, IntegrationID                  string
	CreatedAt                               *time.Time
	Name, Cloud, Region, Zone, Type, Status string
	StorageSizeBytes, StorageCostMonthly    decimal
	LastAttach, LastDetach                  *time.Time
}
type idleDiskReport struct {
	IdleDisks []idleDiskRow
	NextPage  struct{ Cursor string }
}

func (d *Datasource) loadIdleDisks(ctx context.Context) (any, backend.Status, error) {
	result := &idleDiskReport{}
	params := url.Values{"page.limit": {"100"}}
	seen := map[string]bool{}
	for {
		var page idleDiskReport
		status, err := d.fetch(ctx, http.MethodGet, "/v1/cost-reports/idle-resources/disks", params, &page)
		if err != nil {
			return nil, status, err
		}
		result.IdleDisks = append(result.IdleDisks, page.IdleDisks...)
		cursor := page.NextPage.Cursor
		if cursor == "" {
			return result, backend.StatusOK, nil
		}
		if seen[cursor] {
			return nil, backend.StatusBadGateway, fmt.Errorf("repeated idle disk page from Cast AI")
		}
		seen[cursor] = true
		params.Set("page.cursor", cursor)
	}
}

func idleDisksFrame(report idleDiskReport) *data.Frame {
	frame := data.NewFrame("Idle cloud disks", textField("Disk"), textField("Cloud"), textField("Region"), textField("Zone"), textField("Type"),
		textField("Status"), resourceField("Size", "bytes", nil), resourceField("Monthly cost", "suffix: USD/month", nil),
		data.NewField("Last attached", nil, []*time.Time{}), data.NewField("Last detached", nil, []*time.Time{}))
	for _, disk := range report.IdleDisks {
		frame.AppendRow(disk.Name, disk.Cloud, disk.Region, disk.Zone, disk.Type, disk.Status, disk.StorageSizeBytes.value, disk.StorageCostMonthly.value, disk.LastAttach, disk.LastDetach)
	}
	return frame
}

type storageDetail struct{ frame *data.Frame }

func storageDetailFrame(report storageDetail) *data.Frame { return report.frame }

func (d *Datasource) loadStorageDetail(ctx context.Context, cluster, kind, name, region, zone string) (any, backend.Status, error) {
	if kind == "disk" {
		raw, status, err := d.loadIdleDisks(ctx)
		if err != nil {
			return nil, status, err
		}
		report := idleDiskReport{}
		for _, disk := range raw.(*idleDiskReport).IdleDisks {
			if disk.Name == name && (region == "" || disk.Region == region) && (zone == "" || disk.Zone == zone) {
				report.IdleDisks = append(report.IdleDisks, disk)
			}
		}
		frame := idleDisksFrame(report)
		projects, integrations, created := []string{}, []string{}, []*time.Time{}
		for _, disk := range report.IdleDisks {
			projects = append(projects, disk.Project)
			integrations = append(integrations, disk.IntegrationID)
			created = append(created, disk.CreatedAt)
		}
		frame.Fields = append(frame.Fields, data.NewField("Project", nil, projects), data.NewField("Integration ID", nil, integrations), data.NewField("Created", nil, created))
		return &storageDetail{frame}, backend.StatusOK, nil
	}
	if kind != "node" || !organizationIDPattern.MatchString(cluster) {
		return nil, backend.StatusBadRequest, fmt.Errorf("select a node with its cluster or select an idle disk")
	}
	var report nodeStorageReport
	status, err := d.fetch(ctx, http.MethodGet, "/v1/cost-reports/clusters/"+cluster+"/nodes/storage", nil, &report)
	if err != nil {
		return nil, status, err
	}
	selected := nodeStorageReport{}
	for _, node := range report.Nodes {
		if node.NodeName == name {
			selected.Nodes = append(selected.Nodes, node)
		}
	}
	frame := nodeStorageFrame(selected)
	utilization := resourceField("Allocatable storage used", "percent", nil)
	remaining := resourceField("Remaining allocatable storage", "bytes", nil)
	for _, node := range selected.Nodes {
		var pct, free *float64
		if a, u := node.AllocatableBytes.value, node.UsedBytes.value; a != nil && u != nil && *a > 0 {
			percentage := *u / *a * 100
			available := *a - *u
			pct, free = &percentage, &available
		}
		utilization.Append(pct)
		remaining.Append(free)
	}
	frame.Fields = append(frame.Fields, utilization, remaining)
	return &storageDetail{frame}, backend.StatusOK, nil
}
