package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"oddparts.dev/unifi-emu/informtest"
)

func TestBridgeProfileSequence(t *testing.T) {
	controller := informtest.New(t)
	const key = "0102030405060708090a0b0c0d0e0f10"
	const ip = "192.0.2.8"
	path := filepath.Join(t.TempDir(), "session.json")
	b, err := newBridge(controller.URL(), ip, path)
	if err != nil {
		t.Fatal(err)
	}
	run := b.status.BridgeRun
	now := time.Now()
	raw := loopSnapshot(t, now)
	check := func(wantRun string, wantSeq uint64) {
		t.Helper()
		data, err := json.Marshal(b.status)
		if err != nil {
			t.Fatal(err)
		}
		var event struct {
			Run string  `json:"bridge_run"`
			Seq *uint64 `json:"profile_seq"`
		}
		if err := json.Unmarshal(data, &event); err != nil {
			t.Fatal(err)
		}
		if event.Run == "" || event.Run != wantRun || event.Seq == nil || *event.Seq != wantSeq {
			t.Fatalf("status event = %s, want run %q and sequence %d", data, wantRun, wantSeq)
		}
		for _, secret := range []string{key, "test-version-", "private-value"} {
			if bytes.Contains(data, []byte(secret)) {
				t.Fatal("status event exposed session or profile data")
			}
		}
	}
	tick := func(reply string, wantSeq uint64) {
		t.Helper()
		controller.Reply(informtest.JSON(reply))
		b.tick(context.Background(), raw, now)
		if b.status.LastHTTP != http.StatusOK {
			t.Fatalf("inform HTTP status = %d, want 200", b.status.LastHTTP)
		}
		check(run, wantSeq)
	}

	check(run, 0)
	tick(`{"_type":"cmd","cmd":"set-adopt","key":"`+key+`"}`, 0)
	const first = `{"_type":"setparam","cfgversion":"test-version-1","system_cfg":"switch.port.3.status=disabled"}`
	tick(first, 1)
	tick(`{"_type":"noop"}`, 1)
	tick(first, 1)
	tick(`{"_type":"setparam","cfgversion":"test-version-1","system_cfg":"switch.port.3.status=enabled"}`, 1)
	tick(`{"_type":"setparam","cfgversion":"test-version-2","system_cfg":"switch.port.8.status=disabled"}`, 1)
	tick(`{"_type":"setparam","system_cfg":"switch.port.3.status=enabled"}`, 1)
	tick(`{"_type":"setparam","cfgversion":"test-version-2"}`, 1)

	const noOverrides = `{"_type":"setparam","cfgversion":"test-version-2","system_cfg":"other.setting=private-value"}`
	b.statePath = filepath.Join(t.TempDir(), "missing", "session.json")
	tick(noOverrides, 1)
	b.statePath = path
	tick(noOverrides, 2)
	if b.status.Virtual == nil || len(b.status.Virtual.Enable) != 0 || len(b.status.Virtual.Disable) != 0 {
		t.Fatal("profile without port overrides was not applied")
	}

	b, err = newBridge(controller.URL(), ip, path)
	if err != nil {
		t.Fatal(err)
	}
	if b.status.BridgeRun == run {
		t.Fatal("new bridge reused the previous run identifier")
	}
	run = b.status.BridgeRun
	check(run, 0)
	tick(noOverrides, 0)
	tick(first, 1)
}
