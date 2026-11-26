package plugin

import (
	"fmt"
	"strings"
)

type workloadLabel struct {
	Key   string `json:"label"`
	Value string `json:"value"`
}

// Parse comma-separated equality requirements. All requirements must match.
func parseWorkloadLabels(selector string) ([]workloadLabel, error) {
	if strings.TrimSpace(selector) == "" {
		return nil, nil
	}
	var labels []workloadLabel
	for _, term := range strings.Split(selector, ",") {
		key, value, found := strings.Cut(strings.TrimSpace(term), "=")
		key, value = strings.TrimSpace(key), strings.TrimSpace(value)
		if !found || key == "" || strings.ContainsAny(key, "!() \t") || strings.ContainsAny(value, "=() \t") {
			return nil, fmt.Errorf("use label selectors like app=checkout,team=platform")
		}
		labels = append(labels, workloadLabel{key, value})
	}
	return labels, nil
}

func (w workloadIdentity) matchesLabels(selector []workloadLabel) bool {
	for _, required := range selector {
		matched := false
		for _, label := range w.Labels {
			if label.Key == required.Key && label.Value == required.Value {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}
	return true
}
