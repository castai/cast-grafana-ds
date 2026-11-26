package plugin

import (
	"encoding/json"
	"testing"
)

func TestClusterReliabilityPreservesMissingSamplesAndUnits(t *testing.T) {
	var report clusterReliabilityReport
	payload := `{
		"requestRate":{"values":[{"timestamp":"2026-11-25T01:00:00Z","value":0},{"timestamp":"2026-11-25T00:00:00Z","value":20}]},
		"errorRate":{"values":[{"timestamp":"2026-11-25T00:00:00Z","value":1},{"timestamp":"2026-11-25T01:00:00Z","value":0}]},
		"latencyP95":{"values":[{"timestamp":"2026-11-24T19:00:00-05:00","value":0.1}]}
	}`
	if err := json.Unmarshal([]byte(payload), &report); err != nil {
		t.Fatal(err)
	}
	frame := clusterReliabilityFrame(report)
	if frame.Rows() != 2 {
		t.Fatalf("got %d rows, want 2 joined and sorted time buckets", frame.Rows())
	}
	if rate := frame.Fields[3].At(0).(*float64); rate == nil || *rate != 5 {
		t.Errorf("first bucket error percentage should be 5")
	}
	if rate := frame.Fields[3].At(1).(*float64); rate != nil {
		t.Errorf("zero traffic should leave error percentage null")
	}
	if latency := frame.Fields[5].At(0).(*float64); latency == nil || *latency != 100 {
		t.Errorf("first bucket P95 should be 100 milliseconds")
	}
	if latency := frame.Fields[5].At(1).(*float64); latency != nil {
		t.Errorf("omitted P95 must remain null")
	}
}
