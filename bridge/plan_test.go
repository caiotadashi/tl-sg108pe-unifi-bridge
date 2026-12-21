package main

import (
	"slices"
	"testing"
)

func TestInspectPlan(t *testing.T) {
	cfg := "switch.port.7.status=enabled\r\n" +
		"switch.port.6.status=disabled\r\n" +
		"switch.port.8.status=disabled\r\n" +
		"switch.port.2.status=enabled\r\n" +
		"switch.port.1.status=disabled\r\n" +
		"unrecognized.option=value\r\n"
	got := InspectPlan(cfg)
	if !slices.Equal(got.Enable, []int{2, 7}) || !slices.Equal(got.Disable, []int{1, 6}) {
		t.Errorf("port lists = %v and %v", got.Enable, got.Disable)
	}
	if !got.Unsupported || !got.Protected || got.Invalid {
		t.Errorf("unexpected flags: %+v", got)
	}
}

func TestInspectPlanOmitted(t *testing.T) {
	got := InspectPlan("")
	if len(got.Enable) != 0 || len(got.Disable) != 0 || got.Invalid || got.Unsupported || got.Protected {
		t.Errorf("unexpected plan: %+v", got)
	}
}

func TestInspectPlanInvalid(t *testing.T) {
	for _, test := range []struct {
		name string
		line string
	}{
		{"duplicate", "switch.port.1.status=disabled"},
		{"duplicate protected", "switch.port.8.status=enabled\nswitch.port.8.status=enabled"},
		{"out of range", "switch.port.9.status=enabled"},
		{"zero", "switch.port.0.status=enabled"},
		{"leading zero", "switch.port.02.status=enabled"},
		{"negative", "switch.port.-2.status=enabled"},
		{"truncated key", "switch.port.2.status"},
		{"truncated value", "switch.port.2.status=enabl"},
		{"empty value", "switch.port.2.status="},
		{"unexpected status", "switch.port.2.status=up"},
		{"control", "unrecognized.option=val\x00ue"},
		{"bare carriage return", "unrecognized.option=value\r"},
		{"invalid UTF-8", "unrecognized.option=\xff"},
		{"garbage", "some text"},
	} {
		t.Run(test.name, func(t *testing.T) {
			got := InspectPlan("switch.port.1.status=enabled\n" + test.line)
			if !got.Invalid || len(got.Enable) != 0 || len(got.Disable) != 0 {
				t.Errorf("unexpected plan: %+v", got)
			}
		})
	}
}
