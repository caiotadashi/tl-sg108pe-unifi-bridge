package main

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type sampleResult struct {
	raw  json.RawMessage
	code string
}
type simulatedReader struct {
	requests  chan udpRequest
	responses chan sampleResult
}

func (s *simulatedReader) Read(ctx context.Context, req udpRequest) (json.RawMessage, string) {
	select {
	case s.requests <- req:
	case <-ctx.Done():
		return nil, "timeout"
	}
	if req.Forget {
		return nil, ""
	}
	select {
	case resp := <-s.responses:
		return resp.raw, resp.code
	case <-ctx.Done():
		return nil, "timeout"
	}
}
func (s *simulatedReader) request(t *testing.T) udpRequest {
	t.Helper()
	select {
	case req := <-s.requests:
		return req
	case <-time.After(2 * time.Second):
		t.Fatal("missing reader request")
		return udpRequest{}
	}
}
func TestRoutedTarget(t *testing.T) {
	const ip, mac = "10.2.0.5", "02:ab:00:00:00:05"
	const list = "10.9.0.2@02:ab:00:00:00:02, 10.2.0.5@02:AB:00:00:00:05"
	if !routedTarget(list, ip, mac) || routedTarget("", ip, mac) ||
		routedTarget(list, "10.9.0.2", mac) || routedTarget(list, ip, "02:ab:00:00:00:02") ||
		routedTarget("8.8.8.8@"+mac, "8.8.8.8", mac) || routedTarget("*", ip, mac) {
		t.Fatal("routed permissions must match an explicit private IP and MAC pair")
	}
}

func TestMonitorLifecycle(t *testing.T) {
	t.Setenv("FLEET_ROUTED_TARGETS", "10.77.55.11@02:00:00:77:55:11")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	dir := t.TempDir()
	reader := &simulatedReader{make(chan udpRequest, 4), make(chan sampleResult)}
	f, err := newFleet(ctx, dir, "", "test0", reader)
	if err != nil {
		t.Fatal(err)
	}
	f.interval = 2 * time.Millisecond
	id := fleetTestCreate(t, f, fleetFirstDevice)
	path := "/api/devices/" + id
	action := func(op string, ok bool) {
		body := "{}"
		if op == "start" {
			body = `{"username":"dummy-fixture","password":"private-fixture"}`
		}
		fleetTestCall(t, f, http.MethodPost, path+"/"+op, body, ok)
	}
	state := func() view { f.mu.Lock(); defer f.mu.Unlock(); return f.list()[0] }
	wait := func(name string) {
		t.Helper()
		deadline := time.Now().Add(time.Second)
		for state().State != name && time.Now().Before(deadline) {
			time.Sleep(time.Millisecond)
		}
		if st := state(); st.State != name {
			t.Fatalf("expected %s, received %s", name, st.State)
		}
	}
	sample := func(age int) {
		raw := loopSnapshot(t, time.Now().Add(-time.Duration(age)*time.Second))
		raw = []byte(strings.Replace(string(raw), `"ports":`, `"source":"udp","ports":`, 1))
		reader.responses <- sampleResult{raw: raw}
	}
	action("publish", false)
	action("start", true)
	action("start", false)
	req := reader.request(t)
	if req.ID != id || req.Iface != "test0" || !req.Routed || req.Username != "dummy-fixture" || req.Password != "private-fixture" {
		t.Fatal("wrong account or interface")
	}
	action("publish", false)
	fleetTestCall(t, f, http.MethodDelete, path, "{}", false)
	sample(4)
	reader.request(t)
	action("publish", false)
	sample(3)
	reader.request(t)
	wait("online")
	if state().Publishing {
		t.Fatal("unexpected publication")
	}
	reader.responses <- sampleResult{code: "timeout"}
	reader.request(t)
	wait("retrying")
	action("publish", false)
	sample(2)
	reader.request(t)
	action("publish", false)
	sample(1)
	reader.request(t)
	action("publish", true)
	if !state().Publishing {
		t.Fatal("publication not armed")
	}
	// Blocked on next reader response, so no network send is possible.
	action("pause", true)
	if !reader.request(t).Forget {
		t.Fatal("session not forgotten")
	}
	wait("paused")
	if s := state(); s.Monitoring || s.Publishing || !s.Status.Stale {
		t.Fatal("session still active")
	}
	action("start", true)
	reader.request(t)
	reader.responses <- sampleResult{code: "auth"}
	if !reader.request(t).Forget {
		t.Fatal("unexpected retry of login")
	}
	wait("failed")
	disk, err := os.ReadFile(filepath.Join(dir, "devices.json"))
	response := fleetTestCall(t, f, http.MethodGet, "/api/devices", "", true)
	if err != nil || strings.Contains(string(disk)+response.Body.String(), "fixture") {
		t.Fatal("credential exposed or inventory unavailable")
	}
}
func TestFleetSessionBinding(t *testing.T) {
	dir := t.TempDir()
	f, err := newFleet(context.Background(), dir, "", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	id := fleetTestCreate(t, f, fleetFirstDevice)
	path := "/api/devices/" + id
	state := savedState{MAC: f.devices[0].VirtualMAC, Key: "0102030405060708090a0b0c0d0e0f10"}
	if err = save(f.session(id), state); err != nil {
		t.Fatal(err)
	}
	fleetTestCall(t, f, "PUT", path, strings.Replace(fleetFirstDevice, ".100", ".110", 1), false)
	fleetTestCall(t, f, "PUT", path, strings.Replace(fleetFirstDevice, ":11", ":12", 1), false)
	fleetTestCall(t, f, "DELETE", path, "{}", false)
	fleetTestCall(t, f, "PUT", path, strings.Replace(fleetFirstDevice, "Sala", "Casa", 1), true)
	if got := f.list()[0]; !got.Status.Adopted || got.Publishing || got.Monitoring {
		t.Fatal("pairing must survive while monitoring stays paused")
	}
}
