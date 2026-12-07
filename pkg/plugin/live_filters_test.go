//go:build live

package plugin

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
)

func namespaceFilterReportEnabled(name string) bool {
	switch name {
	case "workloadCostList", "workloadSpendChange", "estimatedWorkloadSavings":
		return true
	default:
		return false
	}
}

func namespaceFilterPrerequisite(discovery *tenantDiscovery) string {
	if discovery == nil || discovery.selectors == nil || !discovery.selectors.ready {
		return "namespace filter discovery did not complete successfully"
	}
	workload := discovery.selectors.workload
	if workload == nil || workload.namespace == "" || workload.kind == "" || workload.name == "" {
		return "workloadCostList returned no coherent workload selector"
	}
	return ""
}

func runFilterDiscovery(ctx context.Context, cfg liveConfig, discovery *tenantDiscovery) (*tenantDiscovery, error) {
	if discovery == nil || len(discovery.clusterIDs) == 0 {
		return discovery, errors.New("namespace filter discovery requires the selected external-clusters result")
	}
	report, ok := catalogReport("workloadCostList")
	if !ok {
		return discovery, errors.New("workloadCostList is absent from the public report catalog")
	}
	handler, err := newLiveQueryHandler(ctx, cfg)
	if err != nil {
		return discovery, err
	}
	response, err := executeLiveQuery(ctx, handler, cfg, baselineReportQuery(cfg, discovery, report))
	calls := handler.recorder.snapshot()
	if err != nil {
		return discovery, fmt.Errorf("workloadCostList discovery: %w", err)
	}
	findings := inspectFrames(response, report)
	findings = append(findings, inspectCapturedResponses(calls, response)...)
	if len(findings) > 0 {
		return discovery, errors.New(strings.Join(findings, "; "))
	}
	discovery.selectors = &discoveredSelectorState{
		ready:                true,
		workload:             capturedWorkloadIdentity(calls),
		workloadCostListRows: frameRowCount(response),
	}
	return discovery, nil
}

func runIdentityFilterPhase(ctx context.Context, datasource *liveDatasource, cfg liveConfig, discovery *tenantDiscovery, report reportSpec, baselineQuery liveQuery, baseline *backend.DataResponse) (failures, notes []string) {
	for _, field := range cfg.filterFields {
		fieldFailures, fieldNotes := runSingleIdentityFilter(ctx, datasource, cfg, discovery, report, baselineQuery, baseline, field)
		failures = append(failures, fieldFailures...)
		notes = append(notes, fieldNotes...)
	}
	return failures, notes
}

func runSingleIdentityFilter(ctx context.Context, datasource *liveDatasource, cfg liveConfig, discovery *tenantDiscovery, report reportSpec, baselineQuery liveQuery, baseline *backend.DataResponse, field string) (failures, notes []string) {
	workload := discovery.selectors.workload
	selected := workload.namespace
	if field == "workloadKind" {
		selected = workload.kind
	} else if field == "workloadName" {
		selected = workload.name
	}
	baselineRows := canonicalRows(baseline)
	capturedBefore := len(datasource.recorder.snapshot())

	validQuery := cloneLiveQuery(baselineQuery)
	validQuery.selectors[field] = selected
	validResponse, err := executeLiveQuery(ctx, datasource, cfg, validQuery)
	validCalls := capturedAfter(datasource.recorder.snapshot(), capturedBefore)
	capturedBefore = len(datasource.recorder.snapshot())
	if err != nil {
		failures = append(failures, fmt.Sprintf("filter=existing_%s error=%q", field, redact(err.Error(), cfg.apiKey)))
	} else {
		findings := inspectCapturedResponses(validCalls, validResponse)
		failures = append(failures, findings...)
		scopeFailures, observable := assertSelectedScope(validResponse, report, field, selected)
		failures = append(failures, scopeFailures...)
		for row := range canonicalRows(validResponse) {
			if _, found := baselineRows[row]; !found {
				failures = append(failures, fmt.Sprintf("filter=existing_%s returned row outside the unfiltered baseline", field))
				break
			}
		}
		if !observable && frameRowCount(validResponse) > 0 {
			notes = append(notes, fmt.Sprintf("valid %s has no independently observable output scope column", field))
		}
		if frameRowCount(validResponse) == 0 {
			notes = append(notes, fmt.Sprintf("valid %s produced an empty result; baseline contained the selector but current live data may be inconclusive", field))
		}
		if capturedParameterPresent(validCalls, selected) {
			notes = append(notes, fmt.Sprintf("%s was observed in the outgoing API request", field))
		} else {
			notes = append(notes, fmt.Sprintf("%s was not observed in the outgoing request; correct output could only come from client-side filtering", field))
		}
	}

	invalidQuery := cloneLiveQuery(baselineQuery)
	invalidQuery.selectors[field] = nonexistentSelector(field)
	invalidResponse, err := executeLiveQuery(ctx, datasource, cfg, invalidQuery)
	capturedAfter(datasource.recorder.snapshot(), capturedBefore)
	if err != nil {
		notes = append(notes, fmt.Sprintf("nonexistent %s returned an explicit error, not baseline data: %q", field, redact(err.Error(), cfg.apiKey)))
	} else if frameRowCount(invalidResponse) != 0 {
		failures = append(failures, fmt.Sprintf("filter=nonexistent_%s returned rows=%d", field, frameRowCount(invalidResponse)))
	} else {
		notes = append(notes, fmt.Sprintf("nonexistent %s returned an empty result", field))
	}
	return failures, notes
}

func capturedAfter(calls []capturedResponse, previous int) []capturedResponse {
	if len(calls) <= previous {
		return nil
	}
	return calls[previous:]
}

func capturedParameterPresent(calls []capturedResponse, expected string) bool {
	for _, call := range calls {
		for _, values := range call.Query {
			for _, value := range values {
				if value == expected {
					return true
				}
			}
		}
		if strings.Contains(call.Path, "/"+expected+"/") {
			return true
		}
		found := false
		walkCapturedJSON(call.RequestJSON, func(value any) {
			if text, ok := value.(string); ok && text == expected {
				found = true
			}
		})
		if found {
			return true
		}
	}
	return false
}
