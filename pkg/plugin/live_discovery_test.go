//go:build live

package plugin

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
)

const maximumCapturedResponseBytes = 32 << 20

type capturedResponse struct {
	Method      string
	Scheme      string
	Host        string
	Path        string
	Query       url.Values
	Status      int
	Body        []byte
	JSON        any
	RequestJSON any
	JSONError   string
}

type responseRecorder struct {
	base  *url.URL
	mu    sync.Mutex
	calls []capturedResponse
}

func newResponseRecorder(rawBase string) (*responseRecorder, error) {
	base, err := url.Parse(rawBase)
	if err != nil {
		return nil, err
	}
	return &responseRecorder{base: base}, nil
}

func (r *responseRecorder) RoundTrip(request *http.Request) (*http.Response, error) {
	if request.URL.Scheme != r.base.Scheme || request.URL.Host != r.base.Host ||
		!strings.HasPrefix(request.URL.Path, strings.TrimRight(r.base.Path, "/")+"/") {
		return nil, fmt.Errorf("live E2E fail-closed routing rejected host=%q path=%q", request.URL.Host, request.URL.Path)
	}
	requestJSON, err := decodeRequestJSON(request)
	if err != nil {
		return nil, err
	}
	response, err := http.DefaultTransport.RoundTrip(request)
	if err != nil {
		return nil, err
	}
	body, readErr := io.ReadAll(io.LimitReader(response.Body, maximumCapturedResponseBytes+1))
	_ = response.Body.Close()
	if readErr != nil {
		return nil, readErr
	}
	if len(body) > maximumCapturedResponseBytes {
		return nil, fmt.Errorf("captured response exceeds %d-byte safety limit", maximumCapturedResponseBytes)
	}
	captured := capturedResponse{
		Method: request.Method, Scheme: request.URL.Scheme, Host: request.URL.Host,
		Path: request.URL.Path, Query: request.URL.Query(), Status: response.StatusCode, Body: body, RequestJSON: requestJSON,
	}
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.UseNumber()
	if err := decoder.Decode(&captured.JSON); err != nil {
		captured.JSONError = err.Error()
	}
	r.mu.Lock()
	r.calls = append(r.calls, captured)
	r.mu.Unlock()
	response.Body = io.NopCloser(bytes.NewReader(body))
	return response, nil
}

func decodeRequestJSON(request *http.Request) (any, error) {
	if request.Body == nil {
		return nil, nil
	}
	requestBody, err := io.ReadAll(io.LimitReader(request.Body, 1<<20+1))
	_ = request.Body.Close()
	if err != nil {
		return nil, fmt.Errorf("read bounded request body: %w", err)
	}
	if len(requestBody) > 1<<20 {
		return nil, fmt.Errorf("request body exceeds 1 MiB safety limit")
	}
	request.Body = io.NopCloser(bytes.NewReader(requestBody))
	var decoded any
	decoder := json.NewDecoder(bytes.NewReader(requestBody))
	decoder.UseNumber()
	if err := decoder.Decode(&decoded); err != nil {
		return nil, fmt.Errorf("decode request JSON: %w", err)
	}
	return decoded, nil
}

func (r *responseRecorder) snapshot() []capturedResponse {
	r.mu.Lock()
	defer r.mu.Unlock()
	result := make([]capturedResponse, len(r.calls))
	copy(result, r.calls)
	for i := range result {
		result[i].Body = append([]byte(nil), result[i].Body...)
	}
	return result
}

type tenantDiscovery struct {
	clusterIDs       []string
	completeClusters bool
	selectors        *discoveredSelectorState
}

type discoveredSelectorState struct {
	ready                bool
	workload             *discoveredWorkloadIdentity
	nodeName             string
	migrationID          string
	migrationAttempted   bool
	workloadCostListRows int
	inventoryNodesRows   int
	migrationEventsRows  int
}

type discoveredWorkloadIdentity struct {
	namespace string
	kind      string
	name      string
	id        string
}

func capturedWorkloadIdentity(calls []capturedResponse) *discoveredWorkloadIdentity {
	var selected *discoveredWorkloadIdentity
	for _, call := range calls {
		walkCapturedObjects(call.JSON, func(object map[string]any) {
			fields := normalizedStringFields(object)
			identity := &discoveredWorkloadIdentity{
				namespace: fields["namespace"],
				kind:      firstNonempty(fields["workloadtype"], fields["workloadkind"], fields["kind"]),
				name:      fields["workloadname"],
				id:        fields["workloadid"],
			}
			if identity.namespace == "" || identity.kind == "" || identity.name == "" {
				return
			}
			if selected == nil || selected.id == "" && identity.id != "" {
				selected = identity
			}
		})
	}
	return selected
}

func capturedNodeName(calls []capturedResponse) string {
	selected := ""
	for _, call := range calls {
		walkCapturedObjects(call.JSON, func(object map[string]any) {
			if selected == "" {
				fields := normalizedStringFields(object)
				selected = firstNonempty(fields["nodename"], fields["name"])
			}
		})
	}
	return selected
}

func capturedMigrationID(calls []capturedResponse) string {
	selected := ""
	for _, call := range calls {
		walkCapturedObjects(call.JSON, func(object map[string]any) {
			if selected != "" {
				return
			}
			fields := normalizedStringFields(object)
			selected = firstNonempty(fields["migrationid"], fields["containerlivemigrationid"])
		})
	}
	return selected
}

func normalizedStringFields(object map[string]any) map[string]string {
	fields := make(map[string]string, len(object))
	keys := make([]string, 0, len(object))
	for key := range object {
		keys = append(keys, key)
	}
	sortStrings(keys)
	for _, key := range keys {
		value, ok := object[key].(string)
		if !ok {
			continue
		}
		if value = strings.TrimSpace(value); value != "" {
			fields[normalizeName(key)] = value
		}
	}
	return fields
}

func firstNonempty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}

func walkCapturedObjects(value any, visit func(map[string]any)) {
	switch typed := value.(type) {
	case map[string]any:
		visit(typed)
		keys := make([]string, 0, len(typed))
		for key := range typed {
			keys = append(keys, key)
		}
		sortStrings(keys)
		for _, key := range keys {
			walkCapturedObjects(typed[key], visit)
		}
	case []any:
		for _, child := range typed {
			walkCapturedObjects(child, visit)
		}
	}
}

func capturedClusterIDs(calls []capturedResponse) []string {
	seen := map[string]struct{}{}
	for _, call := range calls {
		for _, item := range arrayAt(call.JSON, "items") {
			object, ok := item.(map[string]any)
			if !ok {
				continue
			}
			id, _ := object["castAiId"].(string)
			if id == "" {
				id, _ = object["id"].(string)
			}
			if id != "" {
				seen[id] = struct{}{}
			}
		}
	}
	ids := make([]string, 0, len(seen))
	for id := range seen {
		ids = append(ids, id)
	}
	sortStrings(ids)
	return ids
}

func arrayAt(value any, key string) []any {
	object, ok := value.(map[string]any)
	if !ok {
		return nil
	}
	array, _ := object[key].([]any)
	return array
}

func sortStrings(values []string) {
	for i := 1; i < len(values); i++ {
		for j := i; j > 0 && values[j] < values[j-1]; j-- {
			values[j], values[j-1] = values[j-1], values[j]
		}
	}
}
