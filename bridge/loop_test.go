package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"oddparts.dev/unifi-emu/informtest"
)

func loopSnapshot(t *testing.T, now time.Time) []byte {
	t.Helper()
	sample := Snapshot{Observed: now.Unix(), Model: switchModel, Firmware: switchFirmware}
	for index := 1; index <= 8; index++ {
		sample.Ports = append(sample.Ports, Port{Index: index, Enabled: true, Link: "Link Down"})
	}
	sample.Ports[7] = Port{Index: 8, Enabled: true, Link: "1000Full", TxGood: 420, RxGood: 371, TxBad: 2, RxBad: 3}
	raw, err := json.Marshal(sample)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestBridgeLoop(t *testing.T) {
	controller := informtest.New(t)
	const key = "0102030405060708090a0b0c0d0e0f10"
	const config = "switch.port.3.status=disabled"
	path := filepath.Join(t.TempDir(), "session.json")
	b, err := newBridge(controller.URL(), "192.0.2.8", path)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	now := time.Now()
	raw := loopSnapshot(t, now)

	b.tick(ctx, raw, now)
	if b.status.LastHTTP != http.StatusNotFound || b.status.Adopted || b.status.Stale {
		t.Fatalf("unexpected pre-adoption status: %+v", b.status)
	}
	controller.Reply(informtest.JSON(`{"_type":"cmd","cmd":"set-adopt","key":"` + key + `"}`))
	b.tick(ctx, raw, now)
	if b.status.LastHTTP != http.StatusOK || !b.status.Adopted {
		t.Fatal("virtual adoption failed")
	}
	controller.Reply(informtest.JSON(`{"_type":"setparam","system_cfg":"` + config + `"}`))
	b.tick(ctx, raw, now)
	st := b.status
	if st.LastHTTP != http.StatusOK || st.Plan == nil || st.Plan.Invalid || !slices.Equal(st.Plan.Disable, []int{3}) {
		t.Fatal("port 3 request did not reach the plan")
	}
	if st.Snapshot == nil || !st.Snapshot.Ports[2].Enabled {
		t.Fatal("the request modified observed port 3 state")
	}
	last, ok := controller.LastInform()
	table, tableOK := last.Fields["port_table"].([]any)
	if !ok || !tableOK || len(table) != 8 {
		t.Fatal("controller did not receive eight ports")
	}
	uplink, ok := table[7].(map[string]any)
	if !ok || uplink["port_idx"] != float64(8) || uplink["up"] != true || uplink["is_uplink"] != true ||
		uplink["speed"] != float64(1000) || uplink["tx_packets"] != float64(420) ||
		uplink["rx_packets"] != float64(371) || uplink["tx_errors"] != float64(2) || uplink["rx_errors"] != float64(3) {
		t.Fatalf("invalid uplink telemetry: %v", uplink)
	}
	public, err := json.Marshal(st)
	if err != nil {
		t.Fatal(err)
	}
	for _, private := range []string{key, "set-adopt", config, "system_cfg"} {
		if strings.Contains(string(public), private) {
			t.Fatal("private controller data leaked in public status")
		}
	}
	restarted, err := newBridge(controller.URL(), "192.0.2.8", path)
	if err != nil || !restarted.status.Adopted {
		t.Fatal("virtual adoption did not survive restart")
	}
	controller.Reply(informtest.JSON(`{"_type":"noop"}`))
	restarted.tick(ctx, raw, now)
	last, ok = controller.LastInform()
	if restarted.status.LastHTTP != http.StatusOK || !ok || last.Key != key {
		t.Fatal("restarted bridge could not communicate with controller")
	}
	count := controller.Count()
	lastAttempt := restarted.status.LastAttempt
	restarted.tick(ctx, raw, now.Add(121*time.Second))
	if !restarted.status.Stale || restarted.status.LastAttempt != lastAttempt || controller.Count() != count {
		t.Fatal("expired samples must pause informs")
	}
}

func TestBridgeRejectsRedirect(t *testing.T) {
	var targetRequests atomic.Int32
	controller := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/redirected" {
			targetRequests.Add(1)
			return
		}
		http.Redirect(w, r, "/redirected", http.StatusTemporaryRedirect)
	}))
	defer controller.Close()
	b, err := newBridge(controller.URL+"/inform", "192.0.2.8", filepath.Join(t.TempDir(), "session.json"))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	b.tick(context.Background(), loopSnapshot(t, now), now)
	if b.status.LastHTTP != http.StatusTemporaryRedirect || targetRequests.Load() != 0 {
		t.Fatal("bridge followed the redirect")
	}
}
