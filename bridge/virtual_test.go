package main

import (
	"bytes"
	"context"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"oddparts.dev/unifi-emu/informtest"
)

func TestBridgeVirtualPortProfile(t *testing.T) {
	controller := informtest.New(t)
	const key = "0102030405060708090a0b0c0d0e0f10"
	const ip = "192.0.2.8"
	path := filepath.Join(t.TempDir(), "session.json")
	b, err := newBridge(controller.URL(), ip, path)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	raw := loopSnapshot(t, now)
	tick := func(reply string) {
		t.Helper()
		controller.Reply(informtest.JSON(reply))
		b.tick(context.Background(), raw, now)
		if b.status.LastHTTP != http.StatusOK {
			t.Fatalf("inform HTTP status = %d, want 200", b.status.LastHTTP)
		}
		if b.status.Snapshot == nil || !b.status.Snapshot.Ports[2].Enabled || !b.status.Snapshot.Ports[7].Enabled {
			t.Fatal("virtual profile changed the observed port state")
		}
	}
	checkAnnouncement := func(version string, port3Enabled bool) {
		t.Helper()
		last, ok := controller.LastInform()
		if !ok || last.Key != key || last.Fields["cfgversion"] != version {
			t.Fatalf("adopted inform cfgversion = %v, want %s", last.Fields["cfgversion"], version)
		}
		checkUS8Announcement(t, last.Fields)
		table, ok := last.Fields["port_table"].([]any)
		if !ok || len(table) != 8 {
			t.Fatalf("invalid port table: %v", last.Fields["port_table"])
		}
		port3, ok := table[2].(map[string]any)
		if !ok || port3["port_idx"] != float64(3) || port3["enabled"] != port3Enabled {
			t.Fatalf("port 3 announcement = %v, want enabled=%t", table[2], port3Enabled)
		}
		uplink, ok := table[7].(map[string]any)
		if !ok || uplink["port_idx"] != float64(8) || uplink["enabled"] != true || uplink["up"] != true {
			t.Fatalf("invalid uplink announcement: %v", table[7])
		}
	}
	tick(`{"_type":"cmd","cmd":"set-adopt","key":"` + key + `"}`)
	tick(`{"_type":"setparam","cfgversion":"profile-1","system_cfg":"lab.unsupported=fake-value\nswitch.port.3.status=disabled"}`)
	plan := b.status.Plan
	if plan == nil || plan.Invalid || plan.Protected || !plan.Unsupported || !slices.Equal(plan.Disable, []int{3}) {
		t.Fatalf("unexpected administrative profile: %+v", plan)
	}
	if b.state.Version != "profile-1" {
		t.Fatalf("stored cfgversion = %q, want profile-1", b.state.Version)
	}
	state, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(state, []byte("fake-value")) || bytes.Contains(state, []byte("lab.unsupported")) {
		t.Fatal("stored session retained unsupported configuration")
	}

	b, err = newBridge(controller.URL(), ip, path)
	if err != nil {
		t.Fatal(err)
	}
	if !b.status.Adopted || b.state.Version != "profile-1" || b.state.Virtual == nil ||
		!slices.Equal(b.state.Virtual.Disable, []int{3}) {
		t.Fatal("adopted configuration did not survive restart")
	}
	tick(`{"_type":"noop"}`)
	checkAnnouncement("profile-1", false)

	tick(`{"_type":"setparam","cfgversion":"profile-2","system_cfg":"switch.port.3.status=enabled"}`)
	tick(`{"_type":"noop"}`)
	checkAnnouncement("profile-2", true)

	tick(`{"_type":"setparam","cfgversion":"profile-3","system_cfg":"switch.port.3.status=disabled\nswitch.port.8.status=disabled"}`)
	if b.status.Plan == nil || !b.status.Plan.Protected || b.state.Version != "profile-2" {
		t.Fatal("configuration targeting the uplink was accepted")
	}
	tick(`{"_type":"noop"}`)
	checkAnnouncement("profile-2", true)

	// In the local Network 10.6.109 lab, returning a port to Active
	// removed its status override from the next full profile.
	tick(`{"_type":"setparam","cfgversion":"profile-4","system_cfg":"switch.port.3.status=disabled"}`)
	tick(`{"_type":"noop"}`)
	checkAnnouncement("profile-4", false)
	tick(`{"_type":"setparam","cfgversion":"profile-5","system_cfg":"other.setting=ignored"}`)
	if b.status.Virtual == nil || len(b.status.Virtual.Disable) != 0 || len(b.status.Virtual.Enable) != 0 {
		t.Fatal("omitted override left a port disabled")
	}
	tick(`{"_type":"noop"}`)
	checkAnnouncement("profile-5", true)
	tick(`{"_type":"setparam","cfgversion":"profile-5","system_cfg":"switch.port.3.status=disabled"}`)
	tick(`{"_type":"noop"}`)
	checkAnnouncement("profile-5", true)
	tick(`{"_type":"cmd","cmd":"upgrade","url":"https://invalid.example/"}`)
	tick(`{"_type":"noop"}`)
	checkAnnouncement("profile-5", true)
}
