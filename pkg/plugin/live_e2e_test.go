//go:build live

package plugin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
)

const (
	liveEnableEnv       = "CASTAI_RADAR_LIVE_E2E"
	liveAPIKeyEnv       = "CASTAI_RADAR_TEST_API_KEY"
	liveRegionEnv       = "CASTAI_RADAR_TEST_REGION"
	liveOrganizationEnv = "CASTAI_RADAR_TEST_ORGANIZATION_ID"
	liveRunReportsEnv   = "CASTAI_RADAR_TEST_RUN_REPORTS"
	livePerturbEnv      = "CASTAI_RADAR_TEST_PERTURB"
	liveFocusReportEnv  = "CASTAI_RADAR_TEST_FOCUS_REPORT"
	liveSubdayEnv       = "CASTAI_RADAR_TEST_SUBDAY"
	livePaginationEnv   = "CASTAI_RADAR_TEST_DISCOVERY_PAGINATION"
	livePhase0Env       = "CASTAI_RADAR_TEST_PHASE0"
	liveReportSetEnv    = "CASTAI_RADAR_TEST_REPORT_SET"
)

type clusterRule string

const (
	clusterNone     clusterRule = ""
	clusterRequired clusterRule = "required"
	clusterOptional clusterRule = "optional"
	clusterNode     clusterRule = "node"
)

type reportSpec struct {
	name           string
	fields         []string
	requiredFields []string
	cluster        clusterRule
	temporal       bool
	eventStream    bool
}

// reportCatalog is transcribed from the public query interface in src/types.ts
// and src/reportDefinitions.ts. It deliberately contains no backend behavior.
var reportCatalog = []reportSpec{
	{name: "dailyCost", temporal: true},
	{name: "costSummary"},
	{name: "costChange"},
	{name: "clusterCost"},
	{name: "allocationCost"},
	{name: "cpuEfficiency"},
	{name: "memoryEfficiency"},
	{name: "savingsSummary"},
	{name: "dailySavings", temporal: true},
	{name: "reliabilityFleet"},
	{name: "clusterReliability", fields: []string{"clusterId"}, cluster: clusterRequired, temporal: true},
	{name: "workloadReliability", fields: []string{"clusterId", "namespace", "workloadKind", "workloadName"}, cluster: clusterRequired},
	{name: "namespaceReliability", fields: []string{"clusterId", "namespace", "workloadKind", "workloadName"}, cluster: clusterRequired},
	{name: "workloadReliabilityTrend", fields: []string{"clusterId", "namespace", "workloadKind", "workloadName"}, requiredFields: []string{"namespace", "workloadKind", "workloadName"}, cluster: clusterRequired, temporal: true},
	{name: "workloadClusters"},
	{name: "workloadList", fields: []string{"clusterId", "namespace", "labelSelector"}, cluster: clusterRequired},
	{name: "workloadRecommendations", fields: []string{"clusterId", "workloadId", "namespace", "labelSelector"}, requiredFields: []string{"workloadId"}, cluster: clusterRequired},
	{name: "workloadCPU", fields: []string{"clusterId", "workloadId", "namespace", "labelSelector"}, requiredFields: []string{"workloadId"}, cluster: clusterRequired, temporal: true},
	{name: "workloadMemory", fields: []string{"clusterId", "workloadId", "namespace", "labelSelector"}, requiredFields: []string{"workloadId"}, cluster: clusterRequired, temporal: true},
	{name: "workloadCostList", fields: []string{"clusterId", "namespace", "workloadKind", "workloadName", "labelSelector"}, cluster: clusterRequired},
	{name: "workloadCostSummary", fields: []string{"clusterId", "workloadId", "namespace", "labelSelector"}, requiredFields: []string{"workloadId"}, cluster: clusterRequired},
	{name: "workloadCostTrend", fields: []string{"clusterId", "workloadId", "namespace", "labelSelector"}, requiredFields: []string{"workloadId"}, cluster: clusterRequired, temporal: true},
	{name: "workloadSpendChange", fields: []string{"clusterId", "namespace", "workloadKind", "workloadName", "labelSelector"}, cluster: clusterRequired},
	{name: "historicalWorkloadTotal", fields: []string{"clusterId", "namespace", "workloadKind", "workloadName"}, requiredFields: []string{"namespace", "workloadKind", "workloadName"}, cluster: clusterRequired},
	{name: "historicalWorkloadTrend", fields: []string{"clusterId", "namespace", "workloadKind", "workloadName"}, requiredFields: []string{"namespace", "workloadKind", "workloadName"}, cluster: clusterRequired, temporal: true},
	{name: "workloadEvents", fields: []string{"clusterId", "workloadId", "namespace", "labelSelector"}, requiredFields: []string{"workloadId"}, cluster: clusterRequired, temporal: true, eventStream: true},
	{name: "migrationEvents", fields: []string{"clusterId", "namespace", "workloadKind", "workloadName", "migrationStatus"}, cluster: clusterRequired, temporal: true, eventStream: true},
	{name: "migrationWorkloads", fields: []string{"clusterId", "namespace", "workloadKind", "workloadName", "migrationStatus"}, cluster: clusterRequired},
	{name: "migrationTimeline", fields: []string{"clusterId", "migrationId"}, requiredFields: []string{"migrationId"}, cluster: clusterRequired, temporal: true},
	{name: "topClusterCost"},
	{name: "clusterEfficiency"},
	{name: "networkEgressCost", fields: []string{"clusterId"}, cluster: clusterRequired},
	{name: "networkIngressCost", fields: []string{"clusterId"}, cluster: clusterRequired},
	{name: "networkEgressBytes", fields: []string{"clusterId"}, cluster: clusterRequired},
	{name: "estimatedWorkloadSavings", fields: []string{"clusterId", "namespace", "workloadKind", "workloadName"}, cluster: clusterRequired},
	{name: "migrationTotals", fields: []string{"clusterId"}, cluster: clusterRequired},
	{name: "migrationDaily", fields: []string{"clusterId"}, cluster: clusterRequired, temporal: true},
	{name: "inventoryNodes", fields: []string{"clusterId"}, cluster: clusterRequired},
	{name: "nodeStorage", fields: []string{"clusterId"}, cluster: clusterRequired},
	{name: "storageDetail", fields: []string{"clusterId", "workloadKind", "workloadName", "namespace", "labelSelector"}, requiredFields: []string{"workloadKind", "workloadName"}, cluster: clusterNode},
	{name: "idleDisks"},
	{name: "inventoryAllocationGroups", fields: []string{"clusterId"}, cluster: clusterOptional},
	{name: "optimizationConstraints", fields: []string{"clusterId", "namespace"}, cluster: clusterRequired},
	{name: "rebalancingPlans", fields: []string{"clusterId"}, cluster: clusterRequired},
	{name: "auditEvents", fields: []string{"clusterId", "namespace"}, cluster: clusterOptional, temporal: true, eventStream: true},
}

type liveConfig struct {
	apiKey         string
	region         string
	organizationID string
	apiURL         string
	from           time.Time
	to             time.Time
	runReports     bool
	perturb        bool
	focusReport    string
	subday         bool
	pagination     bool
	phase0         bool
	reportSet      string
	filterFields   []string
	selectors      map[string]string
}

var selectorEnvironment = map[string]string{
	"clusterId":       "CASTAI_RADAR_TEST_CLUSTER_ID",
	"workloadId":      "CASTAI_RADAR_TEST_WORKLOAD_ID",
	"migrationId":     "CASTAI_RADAR_TEST_MIGRATION_ID",
	"migrationStatus": "CASTAI_RADAR_TEST_MIGRATION_STATUS",
	"workloadKind":    "CASTAI_RADAR_TEST_WORKLOAD_KIND",
	"workloadName":    "CASTAI_RADAR_TEST_WORKLOAD_NAME",
	"namespace":       "CASTAI_RADAR_TEST_NAMESPACE",
	"labelSelector":   "CASTAI_RADAR_TEST_LABEL_SELECTOR",
}

func readLiveConfig(t *testing.T) liveConfig {
	t.Helper()
	if os.Getenv(liveEnableEnv) != "1" {
		t.Skipf("missing live prerequisite: set %s=1; no CAST AI request was made", liveEnableEnv)
	}
	cfg := liveConfig{
		apiKey:         os.Getenv(liveAPIKeyEnv),
		region:         strings.TrimSpace(os.Getenv(liveRegionEnv)),
		organizationID: strings.TrimSpace(os.Getenv(liveOrganizationEnv)),
		runReports:     os.Getenv(liveRunReportsEnv) == "1",
		perturb:        os.Getenv(livePerturbEnv) == "1",
		focusReport:    strings.TrimSpace(os.Getenv(liveFocusReportEnv)),
		subday:         os.Getenv(liveSubdayEnv) == "1",
		pagination:     os.Getenv(livePaginationEnv) == "1",
		phase0:         os.Getenv(livePhase0Env) == "1",
		reportSet:      strings.TrimSpace(os.Getenv(liveReportSetEnv)),
		filterFields:   []string{"namespace"},
		selectors:      map[string]string{},
	}
	if cfg.apiKey == "" {
		t.Fatalf("missing live prerequisite: %s must be set when %s=1", liveAPIKeyEnv, liveEnableEnv)
	}
	switch cfg.region {
	case "us", "eu", "india":
	default:
		t.Fatalf("missing live prerequisite: %s must be one of the public region values us, eu, india", liveRegionEnv)
	}
	switch cfg.reportSet {
	case "", "organization", "cluster", "selectors", "filters":
	default:
		t.Fatalf("missing live prerequisite: %s must be organization, cluster, selectors, filters, or unset", liveReportSetEnv)
	}
	if cfg.reportSet == "selectors" && (cfg.perturb || cfg.subday || cfg.pagination) {
		t.Fatalf("selectors report set forbids perturbation, subday, and forced-pagination experiments")
	}
	if fields := strings.TrimSpace(os.Getenv("CASTAI_RADAR_TEST_FILTER_FIELDS")); fields != "" {
		cfg.filterFields = nil
		for _, field := range strings.Split(fields, ",") {
			field = strings.TrimSpace(field)
			switch field {
			case "namespace", "workloadKind", "workloadName":
				cfg.filterFields = append(cfg.filterFields, field)
			default:
				t.Fatalf("unsupported filter field %q in CASTAI_RADAR_TEST_FILTER_FIELDS", field)
			}
		}
	}
	cfg.apiURL = strings.TrimRight(strings.TrimSpace(os.Getenv("CASTAI_RADAR_TEST_API_URL")), "/")
	if cfg.apiURL == "" {
		t.Fatalf("missing live prerequisite: CASTAI_RADAR_TEST_API_URL must be the exact API base URL; region and console hostnames are not used to guess it")
	}
	parsedBase, err := url.Parse(cfg.apiURL)
	if err != nil || parsedBase.Scheme != "https" || parsedBase.Host == "" || parsedBase.User != nil || parsedBase.RawQuery != "" || parsedBase.Fragment != "" {
		t.Fatalf("CASTAI_RADAR_TEST_API_URL must be an exact API HTTPS base URL, including any required path prefix, without user info, query, or fragment")
	}
	day := strings.TrimSpace(os.Getenv("CASTAI_RADAR_TEST_DAY"))
	if day == "" {
		day = time.Now().UTC().Add(-24 * time.Hour).Format("2006-01-02")
	}
	cfg.from, err = time.Parse("2006-01-02", day)
	if err != nil {
		t.Fatalf("CASTAI_RADAR_TEST_DAY must be a UTC calendar day in YYYY-MM-DD form: %v", err)
	}
	cfg.to = cfg.from.Add(24 * time.Hour)
	for field, environment := range selectorEnvironment {
		cfg.selectors[field] = strings.TrimSpace(os.Getenv(environment))
	}
	if cfg.perturb && cfg.focusReport == "" {
		t.Fatalf("missing live prerequisite: %s selects the single report used for parameter perturbation when %s=1", liveFocusReportEnv, livePerturbEnv)
	}
	if cfg.subday && !cfg.perturb {
		t.Fatalf("%s=1 requires %s=1 and a focused report", liveSubdayEnv, livePerturbEnv)
	}
	return cfg
}

func validateCatalog() error {
	if len(reportCatalog) != 45 {
		return fmt.Errorf("public interface has 45 reports, catalog has %d", len(reportCatalog))
	}
	seen := make(map[string]struct{}, len(reportCatalog))
	for _, report := range reportCatalog {
		if report.name == "" {
			return errors.New("catalog contains an empty report name")
		}
		if _, exists := seen[report.name]; exists {
			return fmt.Errorf("catalog contains duplicate report %q", report.name)
		}
		seen[report.name] = struct{}{}
		for _, required := range report.requiredFields {
			found := false
			for _, field := range report.fields {
				if field == required {
					found = true
					break
				}
			}
			if !found {
				return fmt.Errorf("report %s requires undeclared field %s", report.name, required)
			}
		}
	}
	return nil
}

func TestLiveE2E(t *testing.T) {
	if err := validateCatalog(); err != nil {
		t.Fatalf("invalid public report catalog: %v", err)
	}
	cfg := readLiveConfig(t)
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Minute)
	defer cancel()

	var discovery *tenantDiscovery
	t.Run("phase0_exactly_two_approved_gets", func(t *testing.T) {
		if !cfg.phase0 {
			t.Skipf("missing live prerequisite: set %s=1 after explicit approval of exactly two Phase 0 GETs", livePhase0Env)
		}
		var err error
		discovery, err = runApprovedPhase0(ctx, cfg)
		if err != nil {
			liveFail(t, "phase0", redact(err.Error(), cfg.apiKey))
		}
		t.Logf("LIVE_E2E phase=phase0 status=GENERIC_PASS independent_schema_validation=LIMITED clusters=%d", len(discovery.clusterIDs))
	})

	t.Run("cluster_discovery_single_get", func(t *testing.T) {
		if cfg.reportSet != "cluster" && cfg.reportSet != "selectors" && cfg.reportSet != "filters" {
			t.Skip("cluster discovery is enabled only for approved cluster-scoped report sets")
		}
		var err error
		discovery, err = runClusterDiscovery(ctx, cfg)
		if err != nil {
			liveFail(t, "cluster_discovery", redact(err.Error(), cfg.apiKey))
		}
		t.Logf("LIVE_E2E phase=cluster_discovery status=GENERIC_PASS independent_schema_validation=LIMITED clusters=%d", len(discovery.clusterIDs))
	})

	t.Run("selectors_discovery_single_pass", func(t *testing.T) {
		if cfg.reportSet != "selectors" {
			t.Skip("selector discovery is enabled only for the approved selectors report set")
		}
		if !cfg.runReports {
			t.Skipf("missing live prerequisite: set %s=1 to authorize the three baseline report queries and at most one migrationEvents retry", liveRunReportsEnv)
		}
		var err error
		discovery, err = runSelectorsDiscovery(ctx, cfg, discovery)
		if err != nil {
			liveFail(t, "selectors_discovery", redact(err.Error(), cfg.apiKey))
		}
		state := discovery.selectors
		t.Logf("LIVE_E2E phase=selectors_discovery status=GENERIC_PASS independent_schema_validation=LIMITED workloadCostListRows=%d workloadRecord=%t workloadId=%t inventoryNodesRows=%d nodeName=%t migrationEventsRows=%d migrationId=%t", state.workloadCostListRows, state.workload != nil, state.workload != nil && state.workload.id != "", state.inventoryNodesRows, state.nodeName != "", state.migrationEventsRows, state.migrationID != "")
	})

	t.Run("namespace_filter_discovery_single_pass", func(t *testing.T) {
		if cfg.reportSet != "filters" {
			t.Skip("namespace selector discovery is enabled only for the approved filters report set")
		}
		if !cfg.runReports {
			t.Skipf("missing live prerequisite: set %s=1 to authorize workloadCostList discovery and namespace experiments", liveRunReportsEnv)
		}
		var err error
		discovery, err = runFilterDiscovery(ctx, cfg, discovery)
		if err != nil {
			liveFail(t, "namespace_filter_discovery", redact(err.Error(), cfg.apiKey))
		}
		t.Logf("LIVE_E2E phase=namespace_filter_discovery status=GENERIC_PASS rows=%d namespaceSelected=%t", discovery.selectors.workloadCostListRows, discovery.selectors.workload != nil && discovery.selectors.workload.namespace != "")
	})

	for _, report := range reportCatalog {
		report := report
		t.Run("report_"+report.name, func(t *testing.T) {
			if reason := reportPrerequisite(cfg, discovery, report); reason != "" {
				t.Logf("LIVE_E2E report=%s status=MISSING_PREREQUISITE reason=%q", report.name, reason)
				t.Skip(reason)
			}
			handler, err := newLiveQueryHandler(ctx, cfg)
			if err != nil {
				liveFail(t, report.name, redact(err.Error(), cfg.apiKey))
			}
			baselineQuery := baselineReportQuery(cfg, discovery, report)
			baseline, err := executeLiveQuery(ctx, handler, cfg, baselineQuery)
			if err != nil {
				liveFail(t, report.name, redact(err.Error(), cfg.apiKey))
			}
			findings := inspectFrames(baseline, report)
			findings = append(findings, inspectCapturedResponses(handler.recorder.snapshot(), baseline)...)
			if report.name == "workloadClusters" {
				ids := capturedClusterIDs(handler.recorder.snapshot())
				findings = append(findings, compareClusterReference(&tenantDiscovery{clusterIDs: ids, completeClusters: capturesComplete(handler.recorder.snapshot())}, baseline)...)
			}
			for _, finding := range findings {
				t.Errorf("LIVE_E2E report=%s status=FAIL oracle=%s", report.name, finding)
			}
			if cfg.reportSet == "filters" {
				filterFailures, filterNotes := runIdentityFilterPhase(ctx, handler, cfg, discovery, report, baselineQuery, baseline)
				for _, finding := range filterFailures {
					t.Errorf("LIVE_E2E report=%s status=FAIL oracle=%s", report.name, finding)
				}
				for _, note := range filterNotes {
					t.Logf("LIVE_E2E report=%s oracle=identity_filter note=%q", report.name, note)
				}
			}
			if cfg.perturb && cfg.focusReport == report.name {
				perturbationFailures, perturbationMissing := runFocusedPerturbations(ctx, handler, cfg, discovery, report, baseline)
				for _, finding := range perturbationFailures {
					t.Errorf("LIVE_E2E report=%s status=FAIL oracle=%s", report.name, finding)
				}
				for _, reason := range perturbationMissing {
					t.Logf("LIVE_E2E report=%s oracle=perturbation status=MISSING_PREREQUISITE reason=%q", report.name, reason)
				}
			} else if cfg.perturb {
				t.Logf("LIVE_E2E report=%s oracle=perturbation status=MISSING_PREREQUISITE reason=%q", report.name, "only the explicitly focused report receives extra live requests")
			}
			if !t.Failed() {
				t.Logf("LIVE_E2E report=%s status=GENERIC_PASS independent_schema_validation=LIMITED rows=%d scope=%s", report.name, frameRowCount(baseline), oracleScope(report))
			}
		})
	}
}

func runApprovedPhase0(ctx context.Context, cfg liveConfig) (*tenantDiscovery, error) {
	names := []string{"workloadClusters", "costSummary"}
	expectedPaths := []string{"/v1/kubernetes/external-clusters", "/v1/cost-reports/organization/clusters/report"}
	var allCalls []capturedResponse
	var failures []string
	for _, name := range names {
		handler, err := newLiveQueryHandler(ctx, cfg)
		if err != nil {
			return nil, err
		}
		response, queryErr := executeLiveQuery(ctx, handler, cfg, baselineReportQuery(cfg, nil, reportSpec{name: name}))
		calls := handler.recorder.snapshot()
		allCalls = append(allCalls, calls...)
		if queryErr != nil {
			failures = append(failures, fmt.Sprintf("%s query error: %v", name, queryErr))
			continue
		}
		findings := inspectFrames(response, reportSpec{name: name})
		findings = append(findings, inspectCapturedResponses(calls, response)...)
		failures = append(failures, findings...)
		if len(calls) != 1 || calls[0].Method != http.MethodGet {
			failures = append(failures, fmt.Sprintf("%s did not make exactly one GET", name))
		}
	}
	if len(allCalls) != 2 {
		failures = append(failures, fmt.Sprintf("Phase 0 captured %d HTTP requests instead of exactly two", len(allCalls)))
	}
	base, _ := url.Parse(cfg.apiURL)
	for index, call := range allCalls {
		if index >= len(expectedPaths) {
			break
		}
		expectedPath := strings.TrimRight(base.Path, "/") + expectedPaths[index]
		if call.Scheme != base.Scheme || call.Host != base.Host || call.Path != expectedPath || call.Method != http.MethodGet {
			failures = append(failures, fmt.Sprintf("Phase 0 request %d did not match the approved GET destination", index+1))
		}
	}
	if len(allCalls) == 2 {
		if got := allCalls[1].Query.Get("startTime"); got != cfg.from.Format(time.RFC3339) {
			failures = append(failures, "Phase 0 cost query startTime does not match the previous complete UTC day")
		}
		if got := allCalls[1].Query.Get("endTime"); got != cfg.to.Format(time.RFC3339) {
			failures = append(failures, "Phase 0 cost query endTime does not match the previous complete UTC day")
		}
	}
	if len(failures) > 0 {
		return nil, errors.New(strings.Join(failures, "; "))
	}
	return &tenantDiscovery{clusterIDs: capturedClusterIDs(allCalls[:1]), completeClusters: capturesComplete(allCalls[:1])}, nil
}

func runClusterDiscovery(ctx context.Context, cfg liveConfig) (*tenantDiscovery, error) {
	handler, err := newLiveQueryHandler(ctx, cfg)
	if err != nil {
		return nil, err
	}
	report := reportSpec{name: "workloadClusters"}
	response, queryErr := executeLiveQuery(ctx, handler, cfg, baselineReportQuery(cfg, nil, report))
	calls := handler.recorder.snapshot()
	if queryErr != nil {
		return nil, fmt.Errorf("workloadClusters discovery query: %w", queryErr)
	}
	findings := inspectFrames(response, report)
	findings = append(findings, inspectCapturedResponses(calls, response)...)
	discovery := &tenantDiscovery{clusterIDs: capturedClusterIDs(calls), completeClusters: capturesComplete(calls)}
	findings = append(findings, compareClusterReference(discovery, response)...)
	if len(calls) != 1 || calls[0].Method != http.MethodGet {
		findings = append(findings, fmt.Sprintf("cluster discovery made %d requests instead of exactly one GET", len(calls)))
	}
	base, _ := url.Parse(cfg.apiURL)
	if len(calls) == 1 {
		expectedPath := strings.TrimRight(base.Path, "/") + "/v1/kubernetes/external-clusters"
		if calls[0].Scheme != base.Scheme || calls[0].Host != base.Host || calls[0].Path != expectedPath {
			findings = append(findings, "cluster discovery did not match the approved external-clusters GET destination")
		}
	}
	if len(findings) > 0 {
		return nil, errors.New(strings.Join(findings, "; "))
	}
	if len(discovery.clusterIDs) == 0 {
		return nil, errors.New("external-clusters returned no usable cluster ID for the cluster-scoped phase")
	}
	return discovery, nil
}

func reportPrerequisite(cfg liveConfig, discovery *tenantDiscovery, report reportSpec) string {
	if cfg.phase0 {
		return "Phase 0 stops after its exactly two approved GETs; use a separate invocation for any later report fan-out"
	}
	if cfg.reportSet == "selectors" && !selectorsReportEnabled(report.name) {
		return "outside selectors set"
	}
	if cfg.reportSet == "filters" && !namespaceFilterReportEnabled(report.name) {
		return "outside namespace filters set"
	}
	if !cfg.runReports {
		return fmt.Sprintf("set %s=1 to authorize separately approved baseline plugin queries", liveRunReportsEnv)
	}
	if cfg.reportSet == "organization" && (report.cluster == clusterRequired || report.cluster == clusterNode) {
		return "outside the approved organization-only report set; run a separate cluster-scoped phase"
	}
	if cfg.reportSet == "cluster" && (report.cluster == clusterNone || report.cluster == clusterOptional) {
		return "outside the approved cluster-scoped report set"
	}
	if cfg.reportSet == "selectors" {
		return selectorsReportPrerequisite(discovery, report)
	}
	if cfg.reportSet == "filters" {
		return namespaceFilterPrerequisite(discovery)
	}
	if report.cluster == clusterRequired || report.cluster == clusterNode {
		if cfg.selectors["clusterId"] == "" && (discovery == nil || len(discovery.clusterIDs) == 0) {
			return "set CASTAI_RADAR_TEST_CLUSTER_ID or run the approved Phase 0 cluster query"
		}
	}
	for _, required := range report.requiredFields {
		if cfg.selectors[required] == "" {
			return fmt.Sprintf("set %s to select data required by this public report interface", selectorEnvironment[required])
		}
	}
	return ""
}

func selectorsReportEnabled(name string) bool {
	switch name {
	case "historicalWorkloadTotal", "historicalWorkloadTrend", "workloadReliabilityTrend",
		"storageDetail", "migrationTimeline", "workloadRecommendations", "workloadCPU",
		"workloadMemory", "workloadCostSummary", "workloadCostTrend", "workloadEvents":
		return true
	default:
		return false
	}
}

func selectorsReportPrerequisite(discovery *tenantDiscovery, report reportSpec) string {
	if discovery == nil || len(discovery.clusterIDs) == 0 {
		return "selectors discovery did not select an available cluster"
	}
	if discovery.selectors == nil || !discovery.selectors.ready {
		return "selectors baseline discovery did not complete successfully"
	}
	state := discovery.selectors
	switch report.name {
	case "workloadRecommendations", "workloadCPU", "workloadMemory", "workloadCostSummary", "workloadCostTrend", "workloadEvents":
		if state.workload == nil || state.workload.id == "" {
			return "raw workloadCostList record has no workloadId; this WOOP detail report is skipped"
		}
	case "historicalWorkloadTotal", "historicalWorkloadTrend", "workloadReliabilityTrend":
		if state.workload == nil {
			return "raw workloadCostList has no coherent namespace, workload kind, and workload name record"
		}
	case "storageDetail":
		if state.nodeName == "" {
			return "raw inventoryNodes has no actual nodeName; storageDetail is skipped"
		}
	case "migrationTimeline":
		if state.migrationID == "" {
			return "migrationEvents retry failed or exposed no recognized migrationId/containerLiveMigrationId"
		}
	}
	return ""
}

func runSelectorsDiscovery(ctx context.Context, cfg liveConfig, discovery *tenantDiscovery) (*tenantDiscovery, error) {
	if discovery == nil || len(discovery.clusterIDs) == 0 {
		return discovery, errors.New("selectors discovery requires the selected external-clusters result")
	}
	state := &discoveredSelectorState{migrationAttempted: true}
	discovery.selectors = state
	var failures []string

	runBaseline := func(name string) (*backend.DataResponse, []capturedResponse, error) {
		report, found := catalogReport(name)
		if !found {
			return nil, nil, fmt.Errorf("%s is absent from the public report catalog", name)
		}
		handler, err := newLiveQueryHandler(ctx, cfg)
		if err != nil {
			return nil, nil, err
		}
		response, queryErr := executeLiveQuery(ctx, handler, cfg, baselineReportQuery(cfg, discovery, report))
		calls := handler.recorder.snapshot()
		if queryErr != nil {
			return nil, calls, queryErr
		}
		findings := inspectFrames(response, report)
		findings = append(findings, inspectCapturedResponses(calls, response)...)
		if len(findings) > 0 {
			return response, calls, errors.New(strings.Join(findings, "; "))
		}
		return response, calls, nil
	}

	response, calls, err := runBaseline("workloadCostList")
	if response != nil {
		state.workloadCostListRows = frameRowCount(response)
	}
	if err != nil {
		failures = append(failures, fmt.Sprintf("workloadCostList baseline: %v", err))
	} else {
		state.workload = capturedWorkloadIdentity(calls)
	}

	response, calls, err = runBaseline("inventoryNodes")
	if response != nil {
		state.inventoryNodesRows = frameRowCount(response)
	}
	if err != nil {
		failures = append(failures, fmt.Sprintf("inventoryNodes baseline: %v", err))
	} else {
		state.nodeName = capturedNodeName(calls)
	}

	response, calls, err = runBaseline("migrationEvents")
	if response != nil {
		state.migrationEventsRows = frameRowCount(response)
	}
	if err == nil {
		state.migrationID = capturedMigrationID(calls)
	}

	if len(failures) > 0 {
		return discovery, errors.New(strings.Join(failures, "; "))
	}
	state.ready = true
	return discovery, nil
}

func catalogReport(name string) (reportSpec, bool) {
	for _, report := range reportCatalog {
		if report.name == name {
			return report, true
		}
	}
	return reportSpec{}, false
}

type liveDatasource struct {
	handler  *Datasource
	recorder *responseRecorder
}

func newLiveQueryHandler(_ context.Context, cfg liveConfig) (*liveDatasource, error) {
	recorder, err := newResponseRecorder(cfg.apiURL)
	if err != nil {
		return nil, err
	}
	client := &http.Client{
		Transport: recorder,
		Timeout:   30 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	handler := &Datasource{host: cfg.apiURL, organizationID: cfg.organizationID, apiKey: cfg.apiKey, client: client}
	return &liveDatasource{handler: handler, recorder: recorder}, nil
}

type liveQuery struct {
	report    reportSpec
	from      time.Time
	to        time.Time
	selectors map[string]string
}

func baselineReportQuery(cfg liveConfig, discovery *tenantDiscovery, report reportSpec) liveQuery {
	if cfg.reportSet == "selectors" {
		return selectorsBaselineReportQuery(cfg, discovery, report)
	}
	selectors := map[string]string{}
	if report.cluster != clusterNone {
		selectors["clusterId"] = cfg.selectors["clusterId"]
		if selectors["clusterId"] == "" && discovery != nil && len(discovery.clusterIDs) > 0 {
			selectors["clusterId"] = discovery.clusterIDs[0]
		}
	}
	for _, required := range report.requiredFields {
		selectors[required] = cfg.selectors[required]
	}
	from, to := cfg.from, cfg.to
	if cfg.reportSet == "organization" && report.name == "auditEvents" {
		from = to.Add(-time.Hour)
	}
	return liveQuery{report: report, from: from, to: to, selectors: selectors}
}

func selectorsBaselineReportQuery(cfg liveConfig, discovery *tenantDiscovery, report reportSpec) liveQuery {
	query := liveQuery{report: report, from: cfg.from, to: cfg.to, selectors: map[string]string{}}
	if report.cluster != clusterNone && discovery != nil && len(discovery.clusterIDs) > 0 {
		query.selectors["clusterId"] = discovery.clusterIDs[0]
	}
	if discovery == nil || discovery.selectors == nil {
		return query
	}
	state := discovery.selectors
	for _, field := range report.fields {
		switch field {
		case "workloadId":
			if state.workload != nil {
				query.selectors[field] = state.workload.id
			}
		case "namespace":
			if report.name != "storageDetail" && state.workload != nil {
				query.selectors[field] = state.workload.namespace
			}
		case "workloadKind":
			if report.name == "storageDetail" && state.nodeName != "" {
				query.selectors[field] = "node"
			} else if state.workload != nil {
				query.selectors[field] = state.workload.kind
			}
		case "workloadName":
			if report.name == "storageDetail" {
				query.selectors[field] = state.nodeName
			} else if state.workload != nil {
				query.selectors[field] = state.workload.name
			}
		case "migrationId":
			query.selectors[field] = state.migrationID
		}
	}
	switch report.name {
	case "workloadRecommendations", "workloadCPU", "workloadMemory", "workloadCostSummary", "workloadCostTrend", "workloadEvents":
		query.from = cfg.to.Add(-time.Hour)
	}
	return query
}

func executeLiveQuery(ctx context.Context, datasource *liveDatasource, cfg liveConfig, query liveQuery) (*backend.DataResponse, error) {
	queryJSON := map[string]any{"queryType": query.report.name}
	for field, value := range query.selectors {
		if value != "" {
			queryJSON[field] = value
		}
	}
	encoded, err := json.Marshal(queryJSON)
	if err != nil {
		return nil, fmt.Errorf("encode public query: %w", err)
	}
	queryContext, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	response, err := datasource.handler.QueryData(queryContext, &backend.QueryDataRequest{
		PluginContext: backend.PluginContext{PluginID: "largefish978-radar-datasource"},
		Queries: []backend.DataQuery{{
			RefID:         "A",
			QueryType:     query.report.name,
			MaxDataPoints: 1000,
			Interval:      time.Hour,
			TimeRange:     backend.TimeRange{From: query.from, To: query.to},
			JSON:          encoded,
		}},
	})
	if err != nil {
		return nil, fmt.Errorf("QueryData transport error: %w", err)
	}
	if response == nil {
		return nil, errors.New("QueryData returned a nil response")
	}
	dataResponse, ok := response.Responses["A"]
	if !ok {
		return nil, errors.New("QueryData response has no result for RefID A")
	}
	if dataResponse.Error != nil {
		return nil, fmt.Errorf("QueryData returned response error: %w", dataResponse.Error)
	}
	return &dataResponse, nil
}

func liveFail(t *testing.T, report, message string) {
	t.Helper()
	t.Logf("LIVE_E2E report=%s status=FAIL error=%q", report, message)
	t.Fatalf("live report failed: %s", message)
}

func oracleScope(report reportSpec) string {
	if report.name == "workloadClusters" {
		return "generic+independent_cluster_reference"
	}
	return "captured_json_generic; numeric_and_schema_bindings_unavailable"
}

func redact(message, apiKey string) string {
	if apiKey != "" {
		return strings.ReplaceAll(message, apiKey, "[REDACTED]")
	}
	return message
}
