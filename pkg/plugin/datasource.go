package plugin

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/backend/httpclient"
	"github.com/grafana/grafana-plugin-sdk-go/backend/instancemgmt"
	"github.com/grafana/grafana-plugin-sdk-go/data"
)

const costReportPath = "/v1/cost-reports/organization/clusters/report"

type Datasource struct {
	host           string
	organizationID string
	apiKey         string
	client         *http.Client
	intraday       intradayCostCache
}

func NewDatasource(_ context.Context, settings backend.DataSourceInstanceSettings) (instancemgmt.Instance, error) {
	var config struct {
		Region         string `json:"region"`
		OrganizationID string `json:"organizationId"`
	}
	if len(settings.JSONData) > 0 {
		if err := json.Unmarshal(settings.JSONData, &config); err != nil {
			return nil, fmt.Errorf("invalid Cast AI data source settings: %w", err)
		}
	}
	hosts := map[string]string{
		"":      "https://api.cast.ai",
		"us":    "https://api.cast.ai",
		"eu":    "https://api.eu.cast.ai",
		"india": "https://api.india.cast.ai",
	}
	host, ok := hosts[config.Region]
	if !ok {
		return nil, fmt.Errorf("unsupported Cast AI region")
	}
	org := strings.TrimSpace(config.OrganizationID)
	if org != "" && !organizationIDPattern.MatchString(org) {
		return nil, fmt.Errorf("organization ID must be a Cast AI UUID")
	}
	client, err := httpclient.New(httpclient.Options{
		Timeouts: &httpclient.TimeoutOptions{Timeout: 30 * time.Second},
		ConfigureClient: func(_ httpclient.Options, client *http.Client) {
			client.CheckRedirect = func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			}
		},
	})
	if err != nil {
		return nil, fmt.Errorf("could not create HTTP client: %w", err)
	}
	return &Datasource{
		organizationID: org,
		host:           host,
		apiKey:         strings.TrimSpace(settings.DecryptedSecureJSONData["apiKey"]),
		client:         client,
	}, nil
}

var organizationIDPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

func reportParams(start, end time.Time, listingPrices bool) url.Values {
	params := url.Values{
		"startTime": {start.UTC().Format(time.RFC3339)},
		"endTime":   {end.UTC().Format(time.RFC3339)},
	}
	if listingPrices {
		params.Set("useListingPrices", "true")
	}
	return params
}

func (d *Datasource) fetch(ctx context.Context, method, path string, params url.Values, target any) (backend.Status, error) {
	var body io.Reader
	if method == http.MethodPost {
		body = bytes.NewBufferString("{}")
	}
	return d.fetchWithBody(ctx, method, path, params, body, target)
}

func (d *Datasource) fetchWithBody(ctx context.Context, method, path string, params url.Values, body io.Reader, target any) (backend.Status, error) {
	if d.apiKey == "" {
		return backend.StatusBadRequest, fmt.Errorf("enter a Cast AI API key in the data source settings")
	}

	endpoint := d.host + path
	if len(params) != 0 {
		endpoint += "?" + params.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return backend.StatusInternal, fmt.Errorf("could not build the Cast AI request")
	}
	req.Header.Set("X-API-Key", d.apiKey)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	res, err := d.client.Do(req)
	if err != nil {
		return backend.StatusBadGateway, backend.DownstreamErrorf("could not reach the Cast AI API: %w", redactTransportError(err))
	}
	defer func() { _ = res.Body.Close() }()
	switch res.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized, http.StatusForbidden:
		return backend.Status(res.StatusCode), backend.DownstreamErrorf("access denied by Cast AI. Check the API key, region, and organization report permissions")
	default:
		return backend.StatusBadGateway, backend.DownstreamErrorf("unexpected HTTP %d from Cast AI", res.StatusCode)
	}

	const maxResponseBytes = 32 << 20
	responseBody, readErr := io.ReadAll(io.LimitReader(res.Body, maxResponseBytes+1))
	if readErr != nil || len(responseBody) > maxResponseBytes {
		return backend.StatusBadGateway, backend.DownstreamErrorf("invalid report response from Cast AI")
	}
	if err := json.Unmarshal(responseBody, target); err != nil {
		return backend.StatusBadGateway, backend.DownstreamErrorf("invalid report response from Cast AI")
	}
	return backend.StatusOK, nil
}

func redactTransportError(err error) error {
	var requestErr *url.Error
	if errors.As(err, &requestErr) && requestErr.Err != nil {
		return requestErr.Err
	}
	return err
}

func castAIErrorSource(err error) backend.ErrorSource {
	if backend.IsDownstreamError(err) {
		return backend.ErrorSourceDownstream
	}
	return backend.ErrorSourcePlugin
}

func (d *Datasource) QueryData(ctx context.Context, req *backend.QueryDataRequest) (*backend.QueryDataResponse, error) {
	response := backend.NewQueryDataResponse()
	type reportKey struct {
		from, to                     time.Time
		listing                      bool
		family                       string
		cluster                      string
		workload                     string
		namespace                    string
		labels                       string
		kind, name                   string
		migrationID, migrationStatus string
	}
	type result struct {
		report any
		status backend.Status
		err    error
	}
	reports := make(map[reportKey]result)
	for _, query := range req.Queries {
		var model struct {
			QueryType        string `json:"queryType"`
			UseListingPrices bool   `json:"useListingPrices"`
			ClusterID        string `json:"clusterId"`
			WorkloadID       string `json:"workloadId"`
			Namespace        string `json:"namespace"`
			LabelSelector    string `json:"labelSelector"`
			WorkloadKind     string `json:"workloadKind"`
			WorkloadName     string `json:"workloadName"`
			MigrationID      string `json:"migrationId"`
			MigrationStatus  string `json:"migrationStatus"`
		}
		if err := json.Unmarshal(query.JSON, &model); err != nil {
			response.Responses[query.RefID] = backend.ErrDataResponseWithSource(backend.StatusBadRequest, backend.ErrorSourcePlugin, "Invalid Cast AI query")
			continue
		}
		definition, ok := reportsByType[model.QueryType]
		if !ok {
			response.Responses[query.RefID] = backend.ErrDataResponseWithSource(backend.StatusBadRequest, backend.ErrorSourcePlugin, "Select a Cast AI report")
			continue
		}
		if !query.TimeRange.To.After(query.TimeRange.From) {
			response.Responses[query.RefID] = backend.ErrDataResponseWithSource(backend.StatusBadRequest, backend.ErrorSourcePlugin, "Select a valid time range")
			continue
		}
		if (definition.family == "savings" || definition.family == "auditEvents" || definition.family == "inventoryAllocationGroups") && model.ClusterID != "" && !organizationIDPattern.MatchString(model.ClusterID) {
			response.Responses[query.RefID] = backend.ErrDataResponseWithSource(backend.StatusBadRequest, backend.ErrorSourcePlugin, "Select a Cast AI cluster")
			continue
		}
		if (definition.family == "costNamespaces" || definition.family == "nodeStorage" || definition.family == "inventoryNodes" || definition.family == "optimizationConstraints" || definition.family == "rebalancingPlans" || definition.family == "networkCost" || definition.family == "migrationSummary" || definition.family == "estimatedWorkloadSavings" || definition.family == "clusterReliability" || definition.family == "workloadList" || definition.family == "workloadDetail" || definition.family == "workloadEvents" || definition.family == "workloadCostList" || definition.family == "workloadSpendChange" || definition.family == "workloadCostDetail") && !organizationIDPattern.MatchString(model.ClusterID) {
			response.Responses[query.RefID] = backend.ErrDataResponseWithSource(backend.StatusBadRequest, backend.ErrorSourcePlugin, "Select a Cast AI cluster")
			continue
		}
		if (definition.family == "workloadDetail" || definition.family == "workloadEvents" || definition.family == "workloadCostDetail") && !organizationIDPattern.MatchString(model.WorkloadID) {
			response.Responses[query.RefID] = backend.ErrDataResponseWithSource(backend.StatusBadRequest, backend.ErrorSourcePlugin, "Select a Cast AI workload")
			continue
		}
		var labels []workloadLabel
		var err error
		if definition.family != "storageDetail" {
			labels, err = parseWorkloadLabels(model.LabelSelector)
		}
		if err != nil {
			response.Responses[query.RefID] = backend.ErrDataResponseWithSource(backend.StatusBadRequest, backend.ErrorSourcePlugin, err.Error())
			continue
		}
		key := reportKey{query.TimeRange.From, query.TimeRange.To, model.UseListingPrices, definition.family, model.ClusterID, model.WorkloadID, optionalWorkloadFilter(model.Namespace), model.LabelSelector, optionalWorkloadFilter(model.WorkloadKind), optionalWorkloadFilter(model.WorkloadName), optionalWorkloadFilter(model.MigrationID), optionalWorkloadFilter(model.MigrationStatus)}
		fetched, cached := reports[key]
		if !cached {
			if key.family == "workloadReliability" || key.family == "workloadReliabilityTrend" {
				detail := key.family == "workloadReliabilityTrend"
				if !organizationIDPattern.MatchString(key.cluster) || (detail && (!workloadPathSegment(key.namespace) || !workloadPathSegment(key.kind) || !workloadPathSegment(key.name))) {
					response.Responses[query.RefID] = backend.ErrDataResponseWithSource(backend.StatusBadRequest, backend.ErrorSourcePlugin, "Select a cluster and, for workload trends, a namespace, kind, and workload")
					continue
				}
				fetched.report, fetched.status, fetched.err = d.loadWorkloadReliability(ctx, key.cluster, key.namespace, key.kind, key.name, detail, key.to.Sub(key.from), reportParams(key.from, key.to, key.listing))
			} else if key.family == "storageDetail" {
				fetched.report, fetched.status, fetched.err = d.loadStorageDetail(ctx, key.cluster, key.kind, key.name, key.namespace, key.labels)
			} else if key.family == "migrationEvents" || key.family == "migrationTimeline" {
				if !organizationIDPattern.MatchString(key.cluster) || (key.family == "migrationTimeline" && !workloadPathSegment(key.migrationID)) {
					response.Responses[query.RefID] = backend.ErrDataResponseWithSource(backend.StatusBadRequest, backend.ErrorSourcePlugin, "Select a cluster and, for the timeline, a migration")
					continue
				}
				times := reportParams(key.from, key.to, false)
				filter := migrationFilters{Namespaces: migrationFilterValue(key.namespace), WorkloadKinds: migrationFilterValue(key.kind),
					WorkloadNames: migrationFilterValue(key.name), Statuses: migrationFilterValue(key.migrationStatus),
					StartTime: times.Get("startTime"), EndTime: times.Get("endTime")}
				migrationID := ""
				if key.family == "migrationTimeline" {
					migrationID = key.migrationID
				}
				fetched.report, fetched.status, fetched.err = d.loadMigrationReport(ctx, key.cluster, migrationID, filter)
			} else if key.family == "estimatedWorkloadSavings" {
				fetched.report, fetched.status, fetched.err = d.loadEstimatedWorkloadSavings(ctx, key.cluster, key.namespace, key.kind, key.name, reportParams(key.from, key.to, key.listing))
			} else if key.family == "historicalWorkloadCost" {
				if !organizationIDPattern.MatchString(key.cluster) || !workloadPathSegment(key.namespace) || !workloadPathSegment(key.kind) || !workloadPathSegment(key.name) {
					response.Responses[query.RefID] = backend.ErrDataResponseWithSource(backend.StatusBadRequest, backend.ErrorSourcePlugin, "Provide cluster, namespace, kind, and workload name")
					continue
				}
				fetched.report, fetched.status, fetched.err = d.loadHistoricalWorkloadCost(ctx, key.cluster, key.namespace, key.kind, key.name, key.to.Sub(key.from), reportParams(key.from, key.to, key.listing))
			} else {
				fetched.report, fetched.status, fetched.err = d.loadReport(ctx, key.family, key.cluster, key.workload, key.namespace, labels, key.to.Sub(key.from), reportParams(key.from, key.to, key.listing))
			}
			reports[key] = fetched
		}
		if fetched.err != nil {
			response.Responses[query.RefID] = backend.ErrDataResponseWithSource(fetched.status, castAIErrorSource(fetched.err), fetched.err.Error())
			continue
		}
		report := fetched.report
		if costs, ok := report.(*workloadCostList); ok && (key.kind != "" || key.name != "") {
			scoped := &workloadCostList{}
			for _, item := range costs.Items {
				if (key.kind == "" || strings.EqualFold(item.WorkloadType, key.kind)) && (key.name == "" || item.WorkloadName == key.name) {
					scoped.Items = append(scoped.Items, item)
				}
			}
			report = scoped
		}
		response.Responses[query.RefID] = backend.DataResponse{Frames: data.Frames{definition.frame(report)}}
	}
	return response, nil
}

func (d *Datasource) CheckHealth(ctx context.Context, _ *backend.CheckHealthRequest) (*backend.CheckHealthResult, error) {
	end := time.Now().UTC().Truncate(24 * time.Hour)
	_, _, err := d.loadReport(ctx, "cost", "", "", "", nil, 0, reportParams(end.AddDate(0, 0, -1), end, false))
	if err != nil {
		return &backend.CheckHealthResult{Status: backend.HealthStatusError, Message: err.Error(), ErrorSource: castAIErrorSource(err)}, nil
	}
	return &backend.CheckHealthResult{Status: backend.HealthStatusOk, Message: "Connected to the Cast AI organization cost report"}, nil
}

func workloadPathSegment(value string) bool {
	return value != "" && value != "." && value != ".." && !strings.ContainsAny(value, "/\\")
}

func optionalWorkloadFilter(value string) string {
	value = strings.TrimSpace(value)
	if value == "*" || value == "$__all" {
		return ""
	}
	return value
}
