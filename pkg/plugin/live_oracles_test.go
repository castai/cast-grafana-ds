//go:build live

package plugin

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/data"
)

func frameRowCount(response *backend.DataResponse) int {
	if response == nil {
		return 0
	}
	rows := 0
	for _, frame := range response.Frames {
		if frame != nil {
			rows += frame.Rows()
		}
	}
	return rows
}

func inspectFrames(response *backend.DataResponse, report reportSpec) []string {
	if response == nil {
		return []string{"response=nil"}
	}
	var findings []string
	totalRows := 0
	temporalFields := 0
	for frameIndex, frame := range response.Frames {
		if frame == nil {
			findings = append(findings, fmt.Sprintf("frame=nil index=%d", frameIndex))
			continue
		}
		rows := frame.Rows()
		totalRows += rows
		for fieldIndex, field := range frame.Fields {
			if field == nil {
				findings = append(findings, fmt.Sprintf("field=nil frame=%d index=%d", frameIndex, fieldIndex))
				continue
			}
			if field.Len() != rows {
				findings = append(findings, fmt.Sprintf("field_length_mismatch frame=%d field=%q fieldRows=%d frameRows=%d", frameIndex, field.Name, field.Len(), rows))
				continue
			}
			if rows > 0 && strings.TrimSpace(field.Name) == "" {
				findings = append(findings, fmt.Sprintf("field=empty_name frame=%d index=%d", frameIndex, fieldIndex))
			}
			if field.Type().Time() {
				if isSelectedTimeField(field.Name) {
					temporalFields++
					findings = append(findings, inspectTimeField(field)...)
				}
				continue
			}
			if field.Type().Numeric() {
				findings = append(findings, inspectNumericField(field)...)
			}
		}
	}
	if totalRows > 100000 {
		findings = append(findings, fmt.Sprintf("response=unbounded_row_count rows=%d", totalRows))
	}
	if report.temporal && totalRows > 0 && temporalFields == 0 {
		findings = append(findings, "timestamp=temporal_report_without_selected_time_field")
	}
	return findings
}

func inspectNumericField(field *data.Field) []string {
	var findings []string
	normalized := normalizeName(field.Name)
	for row := 0; row < field.Len(); row++ {
		value := reflect.ValueOf(field.At(row))
		for value.IsValid() && (value.Kind() == reflect.Pointer || value.Kind() == reflect.Interface) {
			if value.IsNil() {
				break
			}
			value = value.Elem()
		}
		if !value.IsValid() || ((value.Kind() == reflect.Pointer || value.Kind() == reflect.Interface) && value.IsNil()) {
			continue
		}
		var number float64
		switch value.Kind() {
		case reflect.Float32, reflect.Float64:
			number = value.Float()
		case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
			number = float64(value.Int())
		case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
			number = float64(value.Uint())
		default:
			continue
		}
		if math.IsNaN(number) || math.IsInf(number, 0) {
			findings = append(findings, fmt.Sprintf("number=non_finite field=%q row=%d", field.Name, row))
		}
		if number < 0 && (strings.Contains(normalized, "bytes") || strings.Contains(normalized, "memoryusage") || strings.Contains(normalized, "cpuusage")) {
			findings = append(findings, fmt.Sprintf("number=negative_physical_quantity field=%q row=%d", field.Name, row))
		}
	}
	return findings
}

func inspectNumericUnit(field *data.Field) []string {
	if field.Len() == 0 {
		return nil
	}
	name := normalizeName(field.Name)
	unit := ""
	if field.Config != nil {
		unit = strings.ToLower(strings.TrimSpace(field.Config.Unit))
	}
	currency := strings.Contains(name, "cost") || strings.Contains(name, "spend") || strings.Contains(name, "savings")
	percentage := strings.Contains(name, "percent") || strings.Contains(name, "efficiency") || strings.Contains(name, "ratio")
	bytes := strings.Contains(name, "bytes") || ((strings.Contains(name, "memory") || strings.Contains(name, "storage")) && !percentage)
	switch {
	case currency && !strings.HasPrefix(unit, "currency") && !strings.Contains(unit, "usd"):
		return []string{fmt.Sprintf("unit=cost_without_currency field=%q unit=%q", field.Name, unit)}
	case percentage && unit != "percent" && unit != "percentunit":
		return []string{fmt.Sprintf("unit=ratio_without_percentage field=%q unit=%q", field.Name, unit)}
	case bytes && !strings.Contains(unit, "byte") && !strings.Contains(unit, "bib") && !strings.Contains(unit, "mib") && !strings.Contains(unit, "gib") && !strings.Contains(unit, "tib"):
		return []string{fmt.Sprintf("unit=byte_quantity_without_byte_unit field=%q unit=%q", field.Name, unit)}
	default:
		return nil
	}
}

func inspectTimeField(field *data.Field) []string {
	var findings []string
	for row := 0; row < field.Len(); row++ {
		value := reflect.ValueOf(field.At(row))
		for value.IsValid() && (value.Kind() == reflect.Pointer || value.Kind() == reflect.Interface) {
			if value.IsNil() {
				break
			}
			value = value.Elem()
		}
		if !value.IsValid() || ((value.Kind() == reflect.Pointer || value.Kind() == reflect.Interface) && value.IsNil()) {
			continue
		}
		timestamp, ok := value.Interface().(time.Time)
		if !ok {
			findings = append(findings, fmt.Sprintf("timestamp=unexpected_go_type field=%q row=%d", field.Name, row))
			continue
		}
		if timestamp.IsZero() {
			findings = append(findings, fmt.Sprintf("timestamp=zero field=%q row=%d", field.Name, row))
		}
	}
	return findings
}

func isSelectedTimeField(name string) bool {
	switch normalizeName(name) {
	case "time", "timestamp", "date", "day", "eventtime", "eventtimestamp", "createdat":
		return true
	default:
		return false
	}
}

func hasIncompleteMetadata(frame *data.Frame) bool {
	if frame.Meta == nil {
		return false
	}
	for _, notice := range frame.Meta.Notices {
		text := strings.ToLower(notice.Text)
		for _, marker := range []string{"partial", "truncat", "incomplete", "not complete", "limit", "more data"} {
			if strings.Contains(text, marker) {
				return true
			}
		}
	}
	if frame.Meta.Custom != nil {
		encoded, err := json.Marshal(frame.Meta.Custom)
		if err == nil {
			text := strings.ToLower(string(encoded))
			for _, marker := range []string{"partial", "truncat", "incomplete", "notcomplete", "nextcursor", "hasmore"} {
				if strings.Contains(text, marker) {
					return true
				}
			}
		}
	}
	return false
}

func compareClusterReference(discovery *tenantDiscovery, response *backend.DataResponse) []string {
	if discovery == nil {
		return []string{"reference=missing_discovery"}
	}
	expected := discovery.clusterIDs
	rows := frameRowCount(response)
	if len(expected) > 0 && rows == 0 {
		return []string{fmt.Sprintf("reference=raw_nonempty_plugin_empty rawOnboarded=%d", len(expected))}
	}
	actual, recognized := clusterIDValues(response)
	if !recognized {
		if discovery.completeClusters && rows != len(expected) {
			return []string{fmt.Sprintf("reference=count_mismatch rawOnboarded=%d pluginRows=%d", len(expected), rows)}
		}
		if !discovery.completeClusters && rows < len(expected) {
			return []string{fmt.Sprintf("reference=bounded_subset_dropped rawOnboarded=%d pluginRows=%d", len(expected), rows)}
		}
		return nil
	}
	var findings []string
	actualSet := map[string]struct{}{}
	for _, id := range actual {
		if _, duplicate := actualSet[id]; duplicate {
			findings = append(findings, "pagination=duplicate_cluster_id_in_plugin_response")
		}
		actualSet[id] = struct{}{}
	}
	for _, id := range expected {
		if _, found := actualSet[id]; !found {
			findings = append(findings, "reference=discovered_cluster_missing_from_plugin")
		}
	}
	if discovery.completeClusters && len(actualSet) != len(expected) {
		findings = append(findings, fmt.Sprintf("reference=cluster_identity_count_mismatch raw=%d plugin=%d", len(expected), len(actualSet)))
	}
	return findings
}

func clusterIDValues(response *backend.DataResponse) ([]string, bool) {
	var values []string
	recognized := false
	for _, frame := range response.Frames {
		if frame == nil {
			continue
		}
		for _, field := range frame.Fields {
			if field == nil {
				continue
			}
			switch normalizeName(field.Name) {
			case "clusterid", "castaiid", "castaiclusterid":
			default:
				continue
			}
			recognized = true
			for row := 0; row < field.Len(); row++ {
				value, ok := field.ConcreteAt(row)
				if !ok {
					continue
				}
				if text, ok := value.(string); ok {
					values = append(values, text)
				}
			}
		}
	}
	return values, recognized
}

func runFocusedPerturbations(ctx context.Context, datasource *liveDatasource, cfg liveConfig, discovery *tenantDiscovery, report reportSpec, baseline *backend.DataResponse) (failures, missing []string) {
	baseQuery := baselineReportQuery(cfg, discovery, report)
	for _, field := range report.fields {
		invalidQuery := cloneLiveQuery(baseQuery)
		invalidQuery.selectors[field] = nonexistentSelector(field)
		invalidResponse, err := executeLiveQuery(ctx, datasource, cfg, invalidQuery)
		if err != nil {
			missing = append(missing, fmt.Sprintf("filter=%s nonexistent selector returned an error, not a confirmed empty result: %s", field, redact(err.Error(), cfg.apiKey)))
		}
		if err == nil && frameRowCount(invalidResponse) != 0 {
			failures = append(failures, fmt.Sprintf("filter=%s nonexistent_selector_returned_rows=%d", field, frameRowCount(invalidResponse)))
		}

		selected := cfg.selectors[field]
		if field == "clusterId" && selected == "" && discovery != nil && len(discovery.clusterIDs) > 0 {
			selected = discovery.clusterIDs[0]
		}
		if selected == "" {
			missing = append(missing, fmt.Sprintf("filter=%s valid selector environment is not configured", field))
			continue
		}
		validResponse := (*backend.DataResponse)(nil)
		if baseQuery.selectors[field] == selected {
			validResponse = baseline
		} else {
			validQuery := cloneLiveQuery(baseQuery)
			validQuery.selectors[field] = selected
			validResponse, err = executeLiveQuery(ctx, datasource, cfg, validQuery)
			if err != nil {
				failures = append(failures, fmt.Sprintf("filter=%s valid_selector_error=%q", field, redact(err.Error(), cfg.apiKey)))
				continue
			}
			failures = append(failures, inspectFrames(validResponse, report)...)
		}
		scopeFailures, observable := assertSelectedScope(validResponse, report, field, selected)
		failures = append(failures, scopeFailures...)
		if !observable && frameRowCount(validResponse) > 0 {
			missing = append(missing, fmt.Sprintf("filter=%s returned rows expose no independently recognizable scope column", field))
		}
	}

	previousDay := cloneLiveQuery(baseQuery)
	previousDay.from = cfg.from.Add(-24 * time.Hour)
	previousDay.to = cfg.from
	previousResponse, err := executeLiveQuery(ctx, datasource, cfg, previousDay)
	if err != nil {
		failures = append(failures, fmt.Sprintf("time_range=previous_day_error error=%q", redact(err.Error(), cfg.apiKey)))
	} else {
		failures = append(failures, inspectFrames(previousResponse, report)...)
	}

	if !cfg.subday {
		missing = append(missing, "sub-24h partition/pagination experiment is separately gated by CASTAI_RADAR_TEST_SUBDAY=1")
		return failures, missing
	}
	if !report.eventStream {
		missing = append(missing, "sub-24h partition equality is not defined for this aggregate or latest-snapshot report")
		return failures, missing
	}
	middle := cfg.from.Add(12 * time.Hour)
	halves := make([]*backend.DataResponse, 0, 2)
	for _, bounds := range [][2]time.Time{{cfg.from, middle}, {middle, cfg.to}} {
		halfQuery := cloneLiveQuery(baseQuery)
		halfQuery.from, halfQuery.to = bounds[0], bounds[1]
		halfResponse, err := executeLiveQuery(ctx, datasource, cfg, halfQuery)
		if err != nil {
			failures = append(failures, fmt.Sprintf("pagination=half_day_query_error error=%q", redact(err.Error(), cfg.apiKey)))
			continue
		}
		failures = append(failures, inspectFrames(halfResponse, report)...)
		halves = append(halves, halfResponse)
	}
	if len(halves) == 2 {
		failures = append(failures, comparePartitionedEvents(baseline, halves[0], halves[1])...)
	}
	return failures, missing
}

func nonexistentSelector(field string) string {
	if field == "labelSelector" {
		return "radar-live-e2e.invalid/nonexistent=missing"
	}
	return "__radar_live_e2e_nonexistent_7f3c91__"
}

func cloneLiveQuery(query liveQuery) liveQuery {
	clone := query
	clone.selectors = make(map[string]string, len(query.selectors)+1)
	for field, value := range query.selectors {
		clone.selectors[field] = value
	}
	return clone
}

func assertSelectedScope(response *backend.DataResponse, report reportSpec, selector, expected string) ([]string, bool) {
	candidates := scopeFieldNames(report, selector)
	if len(candidates) == 0 {
		return nil, false
	}
	recognized := false
	var failures []string
	for _, frame := range response.Frames {
		if frame == nil {
			continue
		}
		for _, field := range frame.Fields {
			if field == nil || !candidates[normalizeName(field.Name)] {
				continue
			}
			recognized = true
			for row := 0; row < field.Len(); row++ {
				value, ok := field.ConcreteAt(row)
				if !ok {
					failures = append(failures, fmt.Sprintf("filter_scope=%s null_scope_value row=%d", selector, row))
					continue
				}
				actual, ok := value.(string)
				if !ok || actual != expected {
					failures = append(failures, fmt.Sprintf("filter_scope=%s row_outside_selected_scope row=%d", selector, row))
				}
			}
		}
	}
	return failures, recognized
}

func scopeFieldNames(report reportSpec, selector string) map[string]bool {
	var names []string
	switch selector {
	case "clusterId":
		names = []string{"clusterid", "castaiclusterid"}
	case "workloadId":
		names = []string{"workloadid"}
	case "migrationId":
		names = []string{"migrationid"}
	case "migrationStatus":
		names = []string{"migrationstatus", "status"}
	case "workloadKind":
		names = []string{"workloadkind", "kind"}
	case "workloadName":
		names = []string{"workloadname", "workload"}
	case "namespace":
		names = []string{"namespace"}
	}
	if report.name == "storageDetail" {
		switch selector {
		case "namespace":
			names = []string{"region"}
		case "workloadKind":
			names = []string{"storagekind", "kind"}
		case "workloadName":
			names = []string{"nodeordiskname", "nodename", "diskname", "name"}
		}
	}
	if report.name == "auditEvents" && selector == "namespace" {
		names = nil
	}
	result := make(map[string]bool, len(names))
	for _, name := range names {
		result[name] = true
	}
	return result
}

func comparePartitionedEvents(full, first, second *backend.DataResponse) []string {
	fullRows := canonicalRows(full)
	union := map[string]struct{}{}
	for _, half := range []map[string]struct{}{canonicalRows(first), canonicalRows(second)} {
		for row := range half {
			union[row] = struct{}{}
		}
	}
	var findings []string
	for row := range union {
		if _, found := fullRows[row]; !found {
			findings = append(findings, "pagination=partition_row_missing_from_full_day")
			break
		}
	}
	for row := range fullRows {
		if _, found := union[row]; !found {
			findings = append(findings, "pagination=full_day_row_missing_from_partition_union")
			break
		}
	}
	if len(fullRows) != len(union) {
		findings = append(findings, fmt.Sprintf("pagination=partition_cardinality_mismatch full=%d union=%d", len(fullRows), len(union)))
	}
	return findings
}

func canonicalRows(response *backend.DataResponse) map[string]struct{} {
	rows := map[string]struct{}{}
	if response == nil {
		return rows
	}
	for _, frame := range response.Frames {
		if frame == nil {
			continue
		}
		fieldLengthsOK := true
		for _, field := range frame.Fields {
			if field == nil || field.Len() != frame.Rows() {
				fieldLengthsOK = false
			}
		}
		if !fieldLengthsOK {
			continue
		}
		for row := 0; row < frame.Rows(); row++ {
			parts := make([]string, 0, len(frame.Fields))
			for _, field := range frame.Fields {
				value := field.At(row)
				parts = append(parts, field.Name+"="+canonicalValue(value))
			}
			sort.Strings(parts)
			rows[strings.Join(parts, "|")] = struct{}{}
		}
	}
	return rows
}

func canonicalValue(value any) string {
	if value == nil {
		return "null"
	}
	switch typed := value.(type) {
	case time.Time:
		return typed.UTC().Format(time.RFC3339Nano)
	case *time.Time:
		if typed == nil {
			return "null"
		}
		return typed.UTC().Format(time.RFC3339Nano)
	case float64:
		return strconv.FormatFloat(typed, 'g', -1, 64)
	case float32:
		return strconv.FormatFloat(float64(typed), 'g', -1, 32)
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		return fmt.Sprintf("%T", value)
	}
	return string(encoded)
}

func inspectCapturedResponses(calls []capturedResponse, response *backend.DataResponse) []string {
	var findings []string
	if len(calls) == 0 {
		return []string{"capture=no_http_requests"}
	}
	nonemptyArrays := 0
	seenCursors := map[string]struct{}{}
	for index, call := range calls {
		if call.JSONError != "" && call.Status >= 200 && call.Status < 300 {
			findings = append(findings, fmt.Sprintf("capture=invalid_success_json request=%d", index+1))
			continue
		}
		walkCapturedJSON(call.JSON, func(value any) {
			if array, ok := value.([]any); ok && len(array) > 0 {
				nonemptyArrays++
			}
		})
		for _, cursor := range capturedCursors(call.JSON) {
			if _, duplicate := seenCursors[cursor]; duplicate {
				findings = append(findings, "pagination=repeated_next_cursor")
			}
			seenCursors[cursor] = struct{}{}
			if index == len(calls)-1 {
				findings = append(findings, "pagination=unfetched_next_cursor_on_last_captured_page")
			}
		}
	}
	if nonemptyArrays > 0 && frameRowCount(response) == 0 {
		findings = append(findings, fmt.Sprintf("capture=raw_nonempty_arrays_plugin_empty arrays=%d", nonemptyArrays))
	}
	findings = append(findings, inspectCapturedTimestamps(calls, response)...)
	return findings
}

func inspectCapturedTimestamps(calls []capturedResponse, response *backend.DataResponse) []string {
	rawTimestamps := map[time.Time]struct{}{}
	for _, call := range calls {
		walkCapturedObjects(call.JSON, func(object map[string]any) {
			for key, value := range object {
				switch normalizeName(key) {
				case "time", "timestamp", "createdat", "occurredat", "starttime", "endtime", "date", "day":
					text, ok := value.(string)
					if !ok {
						continue
					}
					timestamp, err := time.Parse(time.RFC3339Nano, text)
					if err == nil {
						rawTimestamps[timestamp.UTC()] = struct{}{}
					}
				}
			}
		})
	}
	if len(rawTimestamps) == 0 || response == nil {
		return nil
	}
	missing := map[time.Time]struct{}{}
	for _, frame := range response.Frames {
		if frame == nil {
			continue
		}
		for _, field := range frame.Fields {
			if field == nil || !field.Type().Time() || !isSelectedTimeField(field.Name) {
				continue
			}
			for row := 0; row < field.Len(); row++ {
				value := reflect.ValueOf(field.At(row))
				for value.IsValid() && (value.Kind() == reflect.Pointer || value.Kind() == reflect.Interface) {
					if value.IsNil() {
						break
					}
					value = value.Elem()
				}
				if !value.IsValid() || ((value.Kind() == reflect.Pointer || value.Kind() == reflect.Interface) && value.IsNil()) {
					continue
				}
				timestamp, ok := value.Interface().(time.Time)
				if !ok || timestamp.IsZero() {
					continue
				}
				timestamp = timestamp.UTC()
				if _, found := rawTimestamps[timestamp]; !found {
					missing[timestamp] = struct{}{}
				}
			}
		}
	}
	findings := make([]string, 0, len(missing))
	for timestamp := range missing {
		findings = append(findings, fmt.Sprintf("timestamp=plugin_time_missing_from_raw_api_response value=%s", timestamp.Format(time.RFC3339Nano)))
	}
	return findings
}

func capturesComplete(calls []capturedResponse) bool {
	if len(calls) == 0 {
		return false
	}
	return len(capturedCursors(calls[len(calls)-1].JSON)) == 0
}

func walkCapturedJSON(value any, visit func(any)) {
	visit(value)
	switch typed := value.(type) {
	case map[string]any:
		for _, child := range typed {
			walkCapturedJSON(child, visit)
		}
	case []any:
		for _, child := range typed {
			walkCapturedJSON(child, visit)
		}
	}
}

func capturedCursors(value any) []string {
	var cursors []string
	walkCapturedJSON(value, func(value any) {
		object, ok := value.(map[string]any)
		if !ok {
			return
		}
		for key, raw := range object {
			normalized := normalizeName(key)
			if normalized != "nextcursor" && normalized != "nextpagecursor" {
				continue
			}
			if cursor, ok := raw.(string); ok && cursor != "" {
				cursors = append(cursors, cursor)
			}
		}
	})
	return cursors
}

func normalizeName(value string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'A' && r <= 'Z' {
			return r + ('a' - 'A')
		}
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, value)
}

func TestCapturedTimestampComparison(t *testing.T) {
	source := time.Date(2026, 11, 21, 0, 0, 0, 0, time.UTC)
	calls := []capturedResponse{{JSON: map[string]any{"values": []any{
		map[string]any{"timestamp": "2026-11-20T23:00:00-01:00", "value": 1},
	}}}}
	frame := data.NewFrame("reliability", data.NewField("Time", nil, []time.Time{source}))
	response := &backend.DataResponse{Frames: data.Frames{frame}}
	if findings := inspectCapturedTimestamps(calls, response); len(findings) != 0 {
		t.Fatalf("unchanged API timestamp was rejected: %v", findings)
	}
	frame.Fields[0].Set(0, source.Add(time.Hour))
	if findings := inspectCapturedTimestamps(calls, response); len(findings) != 1 {
		t.Fatalf("changed plugin timestamp was not detected: %v", findings)
	}
}
