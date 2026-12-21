package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"time"
)

const (
	maxSnapshotSize = 8 << 10
	switchModel     = "TL-SG108PE 5.0"
	switchFirmware  = "1.0.0 Build 20220531 Rel.35386"
)

type Snapshot struct {
	Observed int64  `json:"observed"`
	Model    string `json:"model"`
	Firmware string `json:"firmware"`
	Source   string `json:"source,omitempty"`
	Ports    []Port `json:"ports"`
}

type Port struct {
	Index   int    `json:"index"`
	Enabled bool   `json:"enabled"`
	Link    string `json:"link"`
	TxGood  uint64 `json:"tx_good"`
	TxBad   uint64 `json:"tx_bad"`
	RxGood  uint64 `json:"rx_good"`
	RxBad   uint64 `json:"rx_bad"`
}

// Pointers distinguish missing or null fields from valid zero values.
type snapshotPort struct {
	Index   *int    `json:"index"`
	Enabled *bool   `json:"enabled"`
	Link    *string `json:"link"`
	TxGood  *uint64 `json:"tx_good"`
	TxBad   *uint64 `json:"tx_bad"`
	RxGood  *uint64 `json:"rx_good"`
	RxBad   *uint64 `json:"rx_bad"`
}

type linkStatus struct {
	speed      int
	fullDuplex bool
}

var linkStatuses = map[string]linkStatus{
	"Link Down": {},
	"1000Full":  {1000, true},
	"100Full":   {100, true},
	"100Half":   {100, false},
	"10Full":    {10, true},
	"10Half":    {10, false},
}

func ParseSnapshot(data []byte, now time.Time) (Snapshot, error) {
	return parseSnapshotFor(data, now, switchFirmware)
}

func parseSnapshotFor(data []byte, now time.Time, firmware string) (Snapshot, error) {
	if len(data) > maxSnapshotSize {
		return Snapshot{}, errors.New("snapshot exceeds 8 KiB")
	}

	var raw struct {
		Observed *int64          `json:"observed"`
		Model    *string         `json:"model"`
		Firmware *string         `json:"firmware"`
		Source   json.RawMessage `json:"source"`
		Ports    []snapshotPort  `json:"ports"`
	}

	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&raw) != nil || decoder.Decode(new(any)) != io.EOF {
		return Snapshot{}, errors.New("invalid snapshot JSON")
	}
	if raw.Observed == nil || raw.Model == nil || raw.Firmware == nil || len(raw.Ports) != 8 {
		return Snapshot{}, errors.New("snapshot requires an observation time, model, firmware and eight ports")
	}
	if *raw.Model != switchModel || *raw.Firmware != firmware {
		return Snapshot{}, errors.New("unsupported switch model or firmware")
	}
	var source string
	if raw.Source != nil {
		if err := json.Unmarshal(raw.Source, &source); err != nil || (source != "udp" && source != "ardia") {
			return Snapshot{}, errors.New("unsupported snapshot source")
		}
	}
	oldest := now.Add(-120 * time.Second)
	newest := now.Add(5 * time.Second)
	if *raw.Observed < oldest.Unix() || *raw.Observed > newest.Unix() || time.Unix(*raw.Observed, 0).Before(oldest) {
		return Snapshot{}, errors.New("snapshot observation time outside accepted window")
	}

	snapshot := Snapshot{Observed: *raw.Observed, Model: *raw.Model, Firmware: *raw.Firmware, Source: source, Ports: make([]Port, 0, 8)}
	for i, port := range raw.Ports {
		if port.Index == nil || port.Enabled == nil || port.Link == nil || port.TxGood == nil || port.TxBad == nil || port.RxGood == nil || port.RxBad == nil {
			return Snapshot{}, fmt.Errorf("missing fields for port %d", i+1)
		}
		if *port.Index != i+1 {
			return Snapshot{}, fmt.Errorf("incorrect index for port %d", i+1)
		}
		status, ok := linkStatuses[*port.Link]
		if !ok || (!*port.Enabled && status.speed != 0) {
			return Snapshot{}, fmt.Errorf("invalid link state for port %d", i+1)
		}
		snapshot.Ports = append(snapshot.Ports, Port{
			Index: *port.Index, Enabled: *port.Enabled, Link: *port.Link,
			TxGood: *port.TxGood, TxBad: *port.TxBad, RxGood: *port.RxGood, RxBad: *port.RxBad,
		})
	}
	return snapshot, nil
}

func (s Snapshot) PortTable() []map[string]any {
	return s.portTable(8)
}

func (s Snapshot) portTable(uplink int) []map[string]any {
	table := make([]map[string]any, 0, len(s.Ports))
	for _, port := range s.Ports {
		status := linkStatuses[port.Link]
		table = append(table, map[string]any{
			"ifname":      fmt.Sprintf("eth%d", port.Index-1),
			"name":        fmt.Sprintf("Port %d", port.Index),
			"port_idx":    port.Index,
			"media":       "GE",
			"enabled":     port.Enabled,
			"up":          status.speed != 0,
			"full_duplex": status.fullDuplex,
			"speed":       status.speed,
			"is_uplink":   port.Index == uplink,
			"poe_caps":    0,
			"poe_enable":  false,
			"tx_packets":  port.TxGood,
			"rx_packets":  port.RxGood,
			"tx_errors":   port.TxBad,
			"rx_errors":   port.RxBad,
		})
	}
	return table
}
