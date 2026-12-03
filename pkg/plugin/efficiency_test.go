package plugin

import (
	"testing"
	"time"
)

func floatPointer(value float64) *float64 { return &value }

func TestEfficiencyFramePreservesSeparateCPUAndRAMUnits(t *testing.T) {
	timestamp := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	report := efficiencyReport{}
	report.Items = append(report.Items, struct {
		Time   time.Time          `json:"timestamp"`
		CPU    resourceEfficiency `json:"cpuResources"`
		Memory resourceEfficiency `json:"ramResources"`
	}{
		Time:   timestamp,
		CPU:    resourceEfficiency{Provisioned: floatPointer(100), Requested: floatPointer(80), Used: floatPointer(60)},
		Memory: resourceEfficiency{Provisioned: floatPointer(200), Requested: floatPointer(150), Used: floatPointer(100)},
	})

	memory := memoryFrame(report)
	for index, value := range []float64{200, 150, 100} {
		field := memory.Fields[index+1]
		if field.Config == nil || field.Config.Unit != "suffix: GiB" {
			t.Errorf("RAM field %q unit = %+v; want suffix: GiB", field.Name, field.Config)
		}
		got := field.At(0).(*float64)
		if got == nil || *got != value {
			t.Errorf("RAM field %q = %+v; want %v", field.Name, got, value)
		}
	}

	cpu := cpuFrame(report)
	for index, value := range []float64{100, 80, 60} {
		field := cpu.Fields[index+1]
		if field.Config == nil || field.Config.Unit != "cores" {
			t.Errorf("CPU field %q unit = %+v; want cores", field.Name, field.Config)
		}
		got := field.At(0).(*float64)
		if got == nil || *got != value {
			t.Errorf("CPU field %q = %+v; want %v", field.Name, got, value)
		}
	}
}
