package main

import (
	"encoding/json"
	"math"
	"strings"
	"testing"
	"time"
)

func TestSnapshotSource(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	legacy := string(loopSnapshot(t, now))
	for _, test := range []struct {
		name, value, want string
		valid             bool
	}{
		{name: "legacy", valid: true},
		{name: "udp", value: `"udp"`, want: "udp", valid: true},
		{name: "ardia", value: `"ardia"`, want: "ardia", valid: true},
		{name: "unknown", value: `"http"`},
		{name: "empty", value: `""`},
		{name: "null", value: "null"},
		{name: "number", value: "1"},
	} {
		t.Run(test.name, func(t *testing.T) {
			input := legacy
			if test.value != "" {
				input = `{"source":` + test.value + "," + legacy[1:]
			}
			result, err := ParseSnapshot([]byte(input), now)
			if (err == nil) != test.valid || result.Source != test.want {
				t.Fatalf("source = %q, error = %v", result.Source, err)
			}
		})
	}
}

func TestParseSnapshot(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	snapshot := Snapshot{
		Observed: now.Unix(), Model: switchModel, Firmware: switchFirmware,
		Ports: []Port{
			{Index: 1, Link: "Link Down"},
			{Index: 2, Enabled: true, Link: "10Half"},
			{Index: 3, Enabled: true, Link: "10Full"},
			{Index: 4, Enabled: true, Link: "100Half"},
			{Index: 5, Enabled: true, Link: "100Full"},
			{Index: 6, Enabled: true, Link: "Link Down"},
			{Index: 7, Link: "Link Down"},
			{Index: 8, Enabled: true, Link: "1000Full", TxGood: math.MaxUint64, TxBad: 2, RxGood: 3, RxBad: 4},
		},
	}
	data, err := json.Marshal(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	valid := string(data)
	for _, test := range []struct {
		name  string
		input string
		at    time.Time
		valid bool
	}{
		{"valid", valid, now, true},
		{"oldest", valid, now.Add(120 * time.Second), true},
		{"stale", valid, now.Add(120*time.Second + time.Nanosecond), false},
		{"newest", valid, now.Add(-5 * time.Second), true},
		{"future", valid, now.Add(-5*time.Second - time.Nanosecond), false},
		{"missing", strings.Replace(valid, `,"enabled":false`, "", 1), now, false},
		{"null", strings.Replace(valid, `"tx_bad":0`, `"tx_bad":null`, 1), now, false},
		{"negative", strings.Replace(valid, `"rx_good":0`, `"rx_good":-1`, 1), now, false},
		{"disabled link", strings.Replace(valid, `"Link Down"`, `"100Full"`, 1), now, false},
		{"invalid link", strings.Replace(valid, `"10Half"`, `"1000Half"`, 1), now, false},
		{"duplicate port", strings.Replace(valid, `"index":8`, `"index":7`, 1), now, false},
		{"firmware", strings.Replace(valid, "20220531", "20260929", 1), now, false},
		{"unknown", strings.Replace(valid, `"index":1`, `"index":1,"other":true`, 1), now, false},
		{"trailing", valid + "{}", now, false},
		{"oversized", valid + strings.Repeat(" ", maxSnapshotSize-len(valid)+1), now, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			result, err := ParseSnapshot([]byte(test.input), test.at)
			if (err == nil) != test.valid {
				t.Fatalf("unexpected outcome: %v", err)
			}
			if !test.valid {
				return
			}
			table := result.PortTable()
			speeds := []int{0, 10, 10, 100, 100, 0, 0, 1000}
			fullDuplex := []bool{false, false, true, false, true, false, false, true}
			for i, port := range table {
				if port["port_idx"] != i+1 || port["speed"] != speeds[i] || port["full_duplex"] != fullDuplex[i] || port["up"] != (speeds[i] != 0) || port["is_uplink"] != (i == 7) || port["enabled"] != snapshot.Ports[i].Enabled || port["poe_caps"] != 0 || port["poe_enable"] != false {
					t.Errorf("incorrect port %d: %v", i+1, port)
				}
				if _, ok := port["rx_bytes"]; ok {
					t.Error("unexpected RX byte counter")
				}
				if _, ok := port["tx_bytes"]; ok {
					t.Error("unexpected TX byte counter")
				}
			}
			uplink := table[7]
			if uplink["tx_packets"] != uint64(math.MaxUint64) || uplink["tx_errors"] != uint64(2) || uplink["rx_packets"] != uint64(3) || uplink["rx_errors"] != uint64(4) {
				t.Errorf("incorrect uplink counters: %v", uplink)
			}
		})
	}
}
