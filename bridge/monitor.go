package main

import (
	"context"
	"os"
	"strings"
	"time"
)

type credentials struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

// Only the server operator can opt a specific physical switch into routed
// unicast. A portable draft or a change of address cannot grant this access.
func routedTarget(targets, ip, mac string) bool {
	if !privateIP(ip) || mac == "" {
		return false
	}
	for _, entry := range strings.Split(targets, ",") {
		if strings.EqualFold(strings.TrimSpace(entry), ip+"@"+mac) {
			return true
		}
	}
	return false
}

// Called with the inventory lock. A paused session is kept in "stopping"
// until all work is cancelled and the worker has dropped the account.
func (f *fleet) control(d device, action string, auth credentials) string {
	rt := f.live[d.ID]
	active := rt != nil && rt.cancel != nil
	switch action {
	case "start":
		if active {
			return "A coleta já está em andamento."
		}
		if d.IP == "" || d.MAC == "" || d.Firmware == "" || d.Uplink == 0 {
			return "Preencha IP, MAC, firmware e uplink antes de iniciar."
		}
		if strings.TrimSpace(auth.Username) == "" || strings.TrimSpace(auth.Password) == "" || !validLabel(auth.Username, 128) || !validLabel(auth.Password, 256) {
			return "Informe a conta do switch."
		}
		path := f.session(d.ID)
		if d.Controller == "" {
			if _, e := os.Stat(path); !os.IsNotExist(e) {
				return "Verifique a controladora vinculada."
			}
		}
		b, err := newDeviceBridge("http://"+d.Controller+":8080/inform", d.IP, path, d.VirtualMAC, "sg108pe-"+d.ID[:10], d.Uplink)
		if err != nil {
			return "Não foi possível abrir a sessão deste switch."
		}
		b.firmware = d.Firmware
		ctx, cancel := context.WithCancel(f.ctx)
		rt = &runtimeState{view: view{device: d, Status: b.status, State: "checking", Monitoring: true}, cancel: cancel}
		f.live[d.ID] = rt
		go f.poll(ctx, rt, b, udpRequest{
			ID: d.ID, IP: d.IP, MAC: d.MAC, Iface: f.iface, Firmware: d.Firmware,
			Username: auth.Username, Password: auth.Password,
			Routed: routedTarget(os.Getenv("FLEET_ROUTED_TARGETS"), d.IP, d.MAC),
		})
	case "publish":
		if !active || rt.State != "online" || outdated(rt.Status) || rt.Status.Stale || d.Controller == "" {
			return "Confirme a controladora e aguarde duas leituras recentes."
		}
		rt.Publishing = true
	case "pause":
		if !active {
			return "A coleta já está parada."
		}
		rt.Publishing = false
		rt.State = "stopping"
		rt.cancel()
	default:
		return "Operação desconhecida."
	}
	return ""
}

func (f *fleet) poll(ctx context.Context, rt *runtimeState, b *Bridge, req udpRequest) {
	var reason string
	defer func() {
		f.reader.Read(f.ctx, udpRequest{ID: req.ID, Forget: true})
		f.mu.Lock()
		defer f.mu.Unlock()
		rt.cancel()
		rt.cancel = nil
		rt.Publishing = false
		rt.Monitoring = false
		rt.Status.Stale = true
		rt.State = "paused"
		rt.Error = reason
		if reason != "" {
			rt.State = "failed"
		}
	}()
	valid, missed := 0, 0
	var previous int64
	for ctx.Err() == nil {
		raw, code := f.reader.Read(ctx, req)
		if ctx.Err() != nil {
			return
		}
		sample, err := parseSnapshotFor(raw, time.Now(), req.Firmware)
		if code == "" && (err != nil || sample.Source != "udp" || sample.Observed <= previous) {
			code = "invalid"
		}
		// No automatic retry of a first login, rejected credentials or wrong identity.
		if code != "" && (code != "timeout" || previous == 0 || missed >= 2) {
			reason = code
			return
		}
		f.mu.Lock()
		if ctx.Err() != nil {
			f.mu.Unlock()
			return
		}
		publish := false
		if code != "" {
			missed++
			valid = 0
			rt.Status.Stale = true
			rt.State = "retrying"
			rt.Error = code
		} else {
			missed = 0
			valid++
			previous = sample.Observed
			rt.Error = ""
			rt.Status.Snapshot = &sample
			rt.Status.Stale = false
			rt.State = "checking"
			if valid >= 2 {
				rt.State = "online"
				publish = rt.Publishing
			}
		}
		f.mu.Unlock()
		if publish {
			b.tick(ctx, raw, time.Now())
			f.mu.Lock()
			rt.Status = b.status
			f.mu.Unlock()
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(f.interval):
		}
	}
}
