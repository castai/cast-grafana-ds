package plugin

import (
	"testing"
)

func TestSumCostDecimalsPreservesFiniteValues(t *testing.T) {
	zero := 0.0
	one := 1.0
	large := 1e308
	for _, test := range []struct {
		name   string
		values []decimal
		want   *float64
	}{
		{name: "all unknown", values: []decimal{{}, {}}, want: nil},
		{name: "actual zero", values: []decimal{{}, {value: &zero}}, want: &zero},
		{name: "ordinary sum", values: []decimal{{value: &one}, {value: &one}}, want: func() *float64 { value := 2.0; return &value }()},
		{name: "opposite large finite values", values: []decimal{{value: &large}, {value: func() *float64 { value := -large; return &value }()}}, want: &zero},
	} {
		t.Run(test.name, func(t *testing.T) {
			result, err := sumCostDecimals(test.values...)
			if err != nil {
				t.Fatal(err)
			}
			if test.want == nil && result.value != nil {
				t.Fatalf("result = %v; want unknown", *result.value)
			}
			if test.want != nil && (result.value == nil || *result.value != *test.want) {
				t.Fatalf("result = %+v; want %v", result.value, *test.want)
			}
		})
	}
}

func TestCostPercentChangePreservesFinitePercentage(t *testing.T) {
	change, err := costPercentChange(1.5, 1)
	if err != nil || change != 50 {
		t.Fatalf("change = %v, error = %v; want 50%%", change, err)
	}
}
