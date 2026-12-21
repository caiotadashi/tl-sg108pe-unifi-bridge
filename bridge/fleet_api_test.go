package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

const fleetTestHost = "127.0.0.1:18081"

const fleetFirstDevice = `{"name":"Switch Sala","location":"Sala","ip":"10.77.55.11","mac":"02:00:00:77:55:11","firmware":"1.0.0 Build 20220531 Rel.35386","uplink":8,"controller":"10.77.55.100"}`

const fleetSecondDevice = `{"name":"Switch Oficina","location":"Oficina","ip":"10.77.55.12","mac":"02:00:00:77:55:12","firmware":"1.0.0 Build 20220531 Rel.35386","uplink":7,"controller":"10.77.55.100"}`

type fleetTestDevice struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Location   string `json:"location"`
	IP         string `json:"ip"`
	MAC        string `json:"mac"`
	VirtualMAC string `json:"virtual_mac"`
	Lab        bool   `json:"lab"`
}

func fleetTestRequest(handler http.Handler, method, path, body, host, origin string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Host = host
	req.Header.Set("Origin", origin)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Bridge", "1")
	reply := httptest.NewRecorder()
	handler.ServeHTTP(reply, req)
	return reply
}

func fleetTestCall(t *testing.T, handler http.Handler, method, path, body string, wantSuccess bool) *httptest.ResponseRecorder {
	t.Helper()
	reply := fleetTestRequest(handler, method, path, body, fleetTestHost, "http://"+fleetTestHost)
	if wantSuccess && (reply.Code < 200 || reply.Code >= 300) {
		t.Fatalf("%s %s: want 2xx, got %d: %s", method, path, reply.Code, reply.Body)
	}
	if !wantSuccess {
		fleetTestReject(t, reply)
	}
	return reply
}

func fleetTestReject(t *testing.T, reply *httptest.ResponseRecorder) {
	t.Helper()
	if reply.Code < 400 || reply.Code >= 500 {
		t.Fatalf("want 4xx, got %d: %s", reply.Code, reply.Body)
	}
}

func fleetTestList(t *testing.T, handler http.Handler, mode string) map[string]fleetTestDevice {
	t.Helper()
	reply := fleetTestCall(t, handler, http.MethodGet, "/api/devices", "", true)
	var list struct {
		Mode    string            `json:"mode"`
		Devices []fleetTestDevice `json:"devices"`
	}
	if reply.Code != http.StatusOK {
		t.Fatalf("want 200, got %d", reply.Code)
	}
	if err := json.Unmarshal(reply.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	if list.Mode != mode {
		t.Fatalf("want mode %q, got %q", mode, list.Mode)
	}
	devices := make(map[string]fleetTestDevice, len(list.Devices))
	for _, device := range list.Devices {
		if _, exists := devices[device.ID]; device.ID == "" || exists {
			t.Fatalf("missing or repeated device ID %q", device.ID)
		}
		devices[device.ID] = device
	}
	return devices
}

func fleetTestCreate(t *testing.T, handler http.Handler, body string) string {
	t.Helper()
	reply := fleetTestCall(t, handler, http.MethodPost, "/api/devices", body, true)
	var created fleetTestDevice
	if err := json.Unmarshal(reply.Body.Bytes(), &created); err != nil || created.ID == "" {
		t.Fatalf("missing created device ID: %s", reply.Body)
	}
	return created.ID
}

func TestFleetAPIServerCRUD(t *testing.T) {
	dir := t.TempDir()
	open := func() http.Handler {
		handler, err := newFleet(context.Background(), dir, "", "", nil)
		if err != nil {
			t.Fatal(err)
		}
		return handler
	}
	handler := open()
	if devices := fleetTestList(t, handler, "server"); len(devices) != 0 {
		t.Fatalf("new server has %d devices", len(devices))
	}
	firstID := fleetTestCreate(t, handler, fleetFirstDevice)
	secondID := fleetTestCreate(t, handler, fleetSecondDevice)
	original := fleetTestList(t, handler, "server")
	first, second := original[firstID], original[secondID]
	if len(original) != 2 || first.VirtualMAC == "" || second.VirtualMAC == "" || first.VirtualMAC == second.VirtualMAC {
		t.Fatalf("want two devices with distinct virtual MACs, got %+v", original)
	}

	fleetTestCall(t, handler, http.MethodPost, "/api/devices", strings.Replace(fleetSecondDevice, second.MAC, "02:00:00:77:55:13", 1), false)
	fleetTestCall(t, handler, http.MethodPost, "/api/devices", strings.Replace(fleetSecondDevice, second.IP, "10.77.55.13", 1), false)
	firstPath := "/api/devices/" + firstID
	fleetTestCall(t, handler, http.MethodPut, firstPath, strings.Replace(fleetFirstDevice, first.IP, second.IP, 1), false)
	fleetTestCall(t, handler, http.MethodPut, firstPath, strings.Replace(fleetFirstDevice, first.MAC, second.MAC, 1), false)
	changed := strings.Replace(fleetFirstDevice, "Switch Sala", "Switch Rack", 1)
	fleetTestCall(t, handler, http.MethodPut, firstPath, changed, true)

	handler = open()
	reloaded := fleetTestList(t, handler, "server")
	first.Name = "Switch Rack"
	if len(reloaded) != 2 || reloaded[firstID] != first || reloaded[secondID] != second {
		t.Fatalf("reloaded devices differ after update: %+v", reloaded)
	}
	fleetTestCall(t, handler, http.MethodDelete, firstPath, "{}", true)
	reloaded = fleetTestList(t, open(), "server")
	if len(reloaded) != 1 || reloaded[secondID] != second {
		t.Fatalf("reloaded devices differ after deletion: %+v", reloaded)
	}
}

func TestFleetAPIRequestValidation(t *testing.T) {
	handler, err := newFleet(context.Background(), t.TempDir(), "", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, host, origin string
	}{
		{"host", "attacker.invalid:18081", "http://" + fleetTestHost},
		{"origin", fleetTestHost, "http://attacker.invalid:18081"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fleetTestReject(t, fleetTestRequest(handler, http.MethodPost, "/api/devices", fleetFirstDevice, tc.host, tc.origin))
		})
	}
	for _, field := range []string{"username", "password"} {
		t.Run(field, func(t *testing.T) {
			body := strings.TrimSuffix(fleetFirstDevice, "}") + `,"` + field + `":"test-only"}`
			fleetTestCall(t, handler, http.MethodPost, "/api/devices", body, false)
		})
	}
	if devices := fleetTestList(t, handler, "server"); len(devices) != 0 {
		t.Fatalf("rejected requests created devices: %+v", devices)
	}
}

func TestFleetAPILabProtection(t *testing.T) {
	dir := t.TempDir()
	handler, err := newFleet(context.Background(), dir, filepath.Join(dir, "missing.json"), "", nil)
	if err != nil {
		t.Fatal(err)
	}
	initial := fleetTestList(t, handler, "lab")
	if len(initial) != 1 {
		t.Fatalf("want one built-in lab device, got %+v", initial)
	}
	for id, device := range initial {
		if !device.Lab {
			t.Fatalf("built-in device %q is not marked as lab", id)
		}
		path := "/api/devices/" + id
		fleetTestCall(t, handler, http.MethodPut, path, fleetFirstDevice, false)
		fleetTestCall(t, handler, http.MethodDelete, path, "{}", false)
	}
	draftID := fleetTestCreate(t, handler, fleetFirstDevice)
	fleetTestCall(t, handler, http.MethodPost, "/api/devices/"+draftID+"/start", `{"username":"test-user","password":"test-only"}`, false)
	after := fleetTestList(t, handler, "lab")
	if len(after) != 2 || after[draftID].Lab {
		t.Fatalf("want built-in device and draft, got %+v", after)
	}
	for id, device := range initial {
		if after[id] != device {
			t.Fatalf("protected device %q was changed", id)
		}
	}
}
