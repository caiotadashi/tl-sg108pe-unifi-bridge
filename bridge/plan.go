package main

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

type Plan struct {
	Enable      []int `json:"enable"`
	Disable     []int `json:"disable"`
	Unsupported bool  `json:"unsupported"`
	Protected   bool  `json:"protected"`
	Invalid     bool  `json:"invalid"`
}

var planKey = regexp.MustCompile(`^[a-zA-Z0-9_.-]+$`)

// The emulated switch implements administrative status only. Never retain
// unrelated contents such as site credentials or the original system_cfg.
func virtualProfile(cfg string) Plan {
	var supported strings.Builder
	other := false
	for _, raw := range strings.Split(cfg, "\n") {
		line := strings.TrimSuffix(raw, "\r")
		if line == "" {
			continue
		}
		key, _, _ := strings.Cut(line, "=")
		if strings.HasPrefix(key, "switch.port.") && strings.Contains(key, ".status") {
			supported.WriteString(line)
			supported.WriteByte('\n')
		} else {
			other = true
		}
	}
	plan := InspectPlan(supported.String())
	plan.Unsupported = plan.Unsupported || other
	return plan
}

// Computed from the unmodified physical sample for each inform. Never
// simulate a link or change a port on the actual TP-Link.
func (p Plan) overlay(src Snapshot) Snapshot {
	dst := src
	dst.Ports = append([]Port(nil), src.Ports...)
	for _, port := range p.Disable {
		if port > 0 && port < 8 && !p.Invalid && !p.Protected {
			dst.Ports[port-1].Enabled = false
			dst.Ports[port-1].Link = "Link Down"
		}
	}
	for _, port := range p.Enable {
		if port > 0 && port < 8 && !p.Invalid && !p.Protected {
			dst.Ports[port-1].Enabled = true
		}
	}
	return dst
}

func InspectPlan(cfg string) Plan {
	plan := Plan{Enable: []int{}, Disable: []int{}}
	var status [9]string
	seen := make(map[string]bool)
	lines := strings.Split(cfg, "\n")
	for i, line := range lines {
		if i < len(lines)-1 {
			line = strings.TrimSuffix(line, "\r")
		}
		if line == "" {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok || !planKey.MatchString(key) || strings.TrimSpace(value) == "" ||
			!utf8.ValidString(line) || strings.ContainsFunc(line, unicode.IsControl) || seen[key] {
			plan.Invalid = true
			continue
		}
		seen[key] = true
		if !strings.HasPrefix(key, "switch.port.") || !strings.HasSuffix(key, ".status") {
			plan.Unsupported = true
			continue
		}
		number := strings.TrimSuffix(strings.TrimPrefix(key, "switch.port."), ".status")
		if len(number) != 1 || number[0] < '1' || number[0] > '8' {
			plan.Invalid = true
			continue
		}
		if value != "enabled" && value != "disabled" {
			plan.Invalid = true
			continue
		}
		port := int(number[0] - '0')
		if port == 8 {
			plan.Protected = true
			continue
		}
		status[port] = value
	}
	if plan.Invalid {
		return plan
	}
	for port, value := range status {
		switch value {
		case "enabled":
			plan.Enable = append(plan.Enable, port)
		case "disabled":
			plan.Disable = append(plan.Disable, port)
		}
	}
	return plan
}
