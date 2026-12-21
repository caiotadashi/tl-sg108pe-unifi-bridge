package main

import (
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"oddparts.dev/unifi-emu/inform"
)

func checkUS8Announcement(t *testing.T, fields map[string]any) {
	t.Helper()
	if fields["model"] != "US8" || fields["version"] != "7.6.11.17272" {
		t.Fatalf("inform model = %v, version = %v, want US8 7.6.11.17272",
			fields["model"], fields["version"])
	}
}

func TestDeviceIdentity(t *testing.T) {
	now := time.Now()
	snapshot, err := ParseSnapshot(loopSnapshot(t, now), now)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	labPath := filepath.Join(dir, "lab.json")
	labState := savedState{MAC: virtualMAC, Key: "0102030405060708090a0b0c0d0e0f10", Virtual: &Plan{Disable: []int{3}}}
	if err := save(labPath, labState); err != nil {
		t.Fatal(err)
	}
	lab, err := newBridge("", "127.0.0.1", labPath)
	if err != nil || lab.state.Virtual == nil {
		t.Fatalf("lab profile unavailable: %v", err)
	}

	devices := []struct {
		mac, normalized, serial, hostname, key string
		uplink                                 int
	}{
		{"02:AB:00:00:00:01", "02:ab:00:00:00:01", "02ab00000001", "device-a", "0102030405060708090a0b0c0d0e0f11", 3},
		{"02:AB:00:00:00:02", "02:ab:00:00:00:02", "02ab00000002", "device-b", "0102030405060708090a0b0c0d0e0f12", 8},
	}
	for index, device := range devices {
		t.Run(device.hostname, func(t *testing.T) {
			path := filepath.Join(dir, device.hostname+".json")
			construct := func(path, mac string) (*Bridge, error) {
				return newDeviceBridge("http://127.0.0.1/inform", "127.0.0.1", path, mac, device.hostname, device.uplink)
			}
			b, err := construct(path, device.mac)
			if err != nil {
				t.Fatal(err)
			}

			adopt := `{"_type":"cmd","cmd":"set-adopt","key":"` + device.key + `"}`
			wrongMAC := &inform.Packet{MAC: lab.mac, Payload: []byte(adopt)}
			data, err := wrongMAC.Encode(inform.DefaultKey)
			if err != nil {
				t.Fatal(err)
			}
			status := b.status
			if message := b.reply(b.session(snapshot), data, &status); message != "Resposta inform inválida." || status.Adopted {
				t.Fatalf("accepted reply for another MAC: %s", message)
			}
			reply := func(payload string) {
				t.Helper()
				session := b.session(snapshot)
				packet := &inform.Packet{MAC: b.mac, Payload: []byte(payload)}
				data, err := packet.Encode(session.AuthKey())
				if err != nil {
					t.Fatal(err)
				}
				if message := b.reply(session, data, &b.status); !b.status.Adopted {
					t.Fatal(message)
				}
			}
			reply(adopt)
			reply(`{"_type":"setparam","cfgversion":"profile-1","system_cfg":"switch.port.3.status=disabled"}`)

			b, err = construct(path, device.mac)
			if err != nil {
				t.Fatal(err)
			}
			if b.status.VirtualMAC != device.normalized || b.state.Key != device.key || b.state.Version != "profile-1" || b.state.Virtual != nil {
				t.Fatal("incorrect identity or profile after restart")
			}
			data, err = b.session(snapshot).EncodeInform(now)
			if err != nil {
				t.Fatal(err)
			}
			announcement, err := inform.Decode(data, device.key)
			if err != nil {
				t.Fatal(err)
			}
			var fields map[string]any
			if err := json.Unmarshal(announcement.Payload, &fields); err != nil {
				t.Fatal(err)
			}
			if announcement.MAC != b.mac || fields["serial"] != device.serial || fields["hostname"] != device.hostname {
				t.Fatalf("incorrect announcement identity for %s", device.hostname)
			}
			checkUS8Announcement(t, fields)
			table, ok := fields["port_table"].([]any)
			if !ok || len(table) != 8 {
				t.Fatal("announcement omitted the physical ports")
			}
			for i, value := range table {
				port := value.(map[string]any)
				if port["is_uplink"] != (i+1 == device.uplink) || port["enabled"] != true {
					t.Fatalf("incorrect physical port %d: %v", i+1, port)
				}
			}
			if _, err := construct(path, devices[1-index].mac); err == nil {
				t.Fatal("loaded adoption state belonging to another MAC")
			}
			if _, err := construct(labPath, device.mac); err == nil {
				t.Fatal("loaded lab adoption state")
			}
		})
	}
	persistedLab, err := load(labPath)
	if err != nil || persistedLab.Virtual == nil || persistedLab.Key != labState.Key {
		t.Fatal("device operations changed the lab state")
	}
}
