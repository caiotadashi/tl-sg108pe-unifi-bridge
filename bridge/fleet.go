package main

import (
	"context"
	"crypto/rand"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
)

//go:embed web/*
var assets embed.FS

// The inventory is also the allowlist of fields accepted from a portable draft.
// Physical credentials are never part of this structure or the public status.
type settings struct {
	Name       string `json:"name"`
	Location   string `json:"location"`
	IP         string `json:"ip"`
	MAC        string `json:"mac"`
	Firmware   string `json:"firmware"`
	Uplink     int    `json:"uplink"`
	Controller string `json:"controller"`
}
type device struct {
	settings
	ID         string `json:"id"`
	VirtualMAC string `json:"virtual_mac"`
}
type view struct {
	device
	Lab        bool   `json:"lab"`
	State      string `json:"state"`
	Monitoring bool   `json:"monitoring"`
	Publishing bool   `json:"publishing"`
	Error      string `json:"error,omitempty"`
	Status     Status `json:"status"`
}
type runtimeState struct {
	view
	cancel context.CancelFunc
}
type sampleReader interface {
	Read(context.Context, udpRequest) (json.RawMessage, string)
}
type fleet struct {
	ctx                context.Context
	dir, report, iface string
	reader             sampleReader
	mu                 sync.Mutex
	devices            []device
	live               map[string]*runtimeState
	interval           time.Duration
}

var validBuild = regexp.MustCompile(`^[0-9]+(\.[0-9]+){2} Build [0-9]{8} Rel\.[0-9]{1,6}$`)
var validID = regexp.MustCompile(`^[0-9a-f]{20}$`)

func privateIP(s string) bool {
	ip, err := netip.ParseAddr(s)
	return err == nil && ip.Is4() && ip.IsPrivate()
}
func validLabel(s string, limit int) bool {
	return len([]rune(s)) <= limit && strings.IndexFunc(s, unicode.IsControl) == -1
}
func (s *settings) validate() string {
	s.Name = strings.TrimSpace(s.Name)
	s.Location = strings.TrimSpace(s.Location)
	s.Firmware = strings.TrimSpace(s.Firmware)
	if s.Name == "" || !validLabel(s.Name, 48) || !validLabel(s.Location, 48) {
		return "Confira o nome e o ambiente (até 48 caracteres)."
	}
	if s.IP != "" && !privateIP(s.IP) {
		return "Use o IPv4 privado do switch."
	}
	if s.Controller != "" && ((!privateIP(s.Controller) && s.Controller != "127.0.0.1") || s.IP == s.Controller) {
		return "Informe um IPv4 privado da controladora, diferente do switch."
	}
	if s.MAC != "" {
		mac, err := net.ParseMAC(s.MAC)
		if err != nil || len(mac) != 6 || mac[0]&1 != 0 || mac.String() == "00:00:00:00:00:00" || mac.String() == virtualMAC {
			return "Confira o MAC físico do switch."
		}
		s.MAC = mac.String()
	}
	if s.Firmware != "" && !validBuild.MatchString(s.Firmware) {
		return "Copie a versão completa do firmware em System Info."
	}
	if s.Uplink < 0 || s.Uplink > 8 {
		return "Selecione uma porta de 1 a 8."
	}
	return ""
}
func (f *fleet) conflict(s settings, id string) bool {
	if f.report != "" && s.IP == "192.168.1.3" {
		return true
	}
	for _, d := range f.devices {
		if s.MAC == d.VirtualMAC || (id != d.ID && (s.IP != "" && d.IP == s.IP || s.MAC != "" && d.MAC == s.MAC)) {
			return true
		}
	}
	return false
}
func (f *fleet) session(id string) string { return filepath.Join(f.dir, id+".session.json") }
func (f *fleet) index(id string) int {
	return slices.IndexFunc(f.devices, func(d device) bool { return d.ID == id })
}
func newFleet(ctx context.Context, dir, report, iface string, reader sampleReader) (*fleet, error) {
	f := &fleet{ctx: ctx, dir: dir, report: report, iface: iface, reader: reader, live: map[string]*runtimeState{}, interval: 15 * time.Second}
	raw, err := os.ReadFile(filepath.Join(dir, "devices.json"))
	if errors.Is(err, os.ErrNotExist) {
		return f, nil
	}
	var inventory []device
	invalid := errors.New("inventário inválido, nenhum dispositivo iniciado")
	if err != nil || json.Unmarshal(raw, &inventory) != nil || inventory == nil {
		return nil, invalid
	}
	for _, d := range inventory {
		mac, e := net.ParseMAC(d.VirtualMAC)
		if !validID.MatchString(d.ID) || f.index(d.ID) >= 0 || e != nil || len(mac) != 6 || mac[0]&3 != 2 || mac.String() != d.VirtualMAC || d.VirtualMAC == virtualMAC || d.VirtualMAC == d.MAC || d.validate() != "" || f.conflict(d.settings, d.ID) || f.conflict(settings{MAC: d.VirtualMAC}, "") {
			return nil, invalid
		}
		f.devices = append(f.devices, d)
	}
	return f, nil
}
func (f *fleet) makeDevice(s settings) device {
	for {
		var id [10]byte
		var mac [6]byte
		rand.Read(id[:])
		rand.Read(mac[:])
		mac[0] = 2
		d := device{settings: s, ID: hex.EncodeToString(id[:]), VirtualMAC: net.HardwareAddr(mac[:]).String()}
		if f.index(d.ID) < 0 && d.VirtualMAC != s.MAC && d.VirtualMAC != virtualMAC && !f.conflict(settings{MAC: d.VirtualMAC}, "") {
			return d
		}
	}
}

func (f *fleet) list() []view {
	result := make([]view, 0, len(f.devices)+1)
	if f.report != "" {
		var st Status
		raw, err := os.ReadFile(f.report)
		if err != nil || json.Unmarshal(raw, &st) != nil {
			st = Status{Stale: true}
		}
		st.Stale = st.Stale || outdated(st)
		d := device{settings: settings{Name: "Switch de bancada", Location: "Laboratório", IP: "192.168.1.3", Uplink: 8, Firmware: switchFirmware}, ID: "lab", VirtualMAC: virtualMAC}
		v := view{device: d, Lab: true, State: "online", Monitoring: !st.Stale, Publishing: !st.Stale, Status: st}
		if st.Stale {
			v.State = "stale"
		}
		result = append(result, v)
	}
	for _, d := range f.devices {
		v := view{device: d, State: "draft", Status: Status{Stale: true, VirtualMAC: d.VirtualMAC}}
		if rt := f.live[d.ID]; rt != nil {
			v = rt.view
		} else if saved, err := loadDeviceState(f.session(d.ID), d.VirtualMAC); err != nil {
			v.State = "failed"
			v.Error = "session"
		} else if saved.Key != "" {
			v.State = "paused"
			v.Status.Adopted = true
		}
		if outdated(v.Status) {
			v.Status.Stale = true
			if v.State == "online" {
				v.State = "stale"
			}
		}
		result = append(result, v)
	}
	return result
}
func outdated(st Status) bool {
	return st.Snapshot == nil || time.Since(time.Unix(st.Snapshot.Observed, 0)) > 120*time.Second
}

func fail(w http.ResponseWriter, code int, reason string) {
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]string{"error": reason})
}
func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	dec.DisallowUnknownFields()
	if dec.Decode(v) != nil || dec.Decode(new(any)) != io.EOF {
		fail(w, 400, "Revise os campos enviados.")
		return false
	}
	return true
}
func (f *fleet) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; connect-src 'self'; img-src 'self' data:; style-src 'self'; script-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
	host := r.Host
	if h, _, e := net.SplitHostPort(host); e == nil {
		host = h
	}
	origin := r.Header.Get("Origin")
	if (host != "127.0.0.1" && host != "localhost" && host != "::1") || (origin != "" && origin != "http://"+r.Host) || r.Header.Get("Sec-Fetch-Site") == "cross-site" {
		http.Error(w, "Acesso apenas local.", 403)
		return
	}
	if r.Method == "GET" || r.Method == "HEAD" {
		path := r.URL.Path
		switch path {
		case "/status.json":
			if f.report != "" {
				panel(f.report).ServeHTTP(w, r)
				return
			}
		case "/", "/web/panel.js", "/web/panel.css":
			if path == "/" {
				path = "/web/index.html"
			}
			data, e := assets.ReadFile(path[1:])
			if e != nil {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", map[string]string{".js": "text/javascript", ".css": "text/css", ".html": "text/html"}[filepath.Ext(path)]+"; charset=utf-8")
			w.Write(data)
			return
		case "/api/devices":
			mode := "server"
			if f.report != "" {
				mode = "lab"
			}
			f.mu.Lock()
			list := f.list()
			f.mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(map[string]any{"devices": list, "mode": mode, "iface": f.iface, "now": time.Now().Unix()})
			return
		}
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if origin == "" || r.Header.Get("X-Bridge") != "1" || strings.Split(r.Header.Get("Content-Type"), ";")[0] != "application/json" {
		fail(w, 403, "Use o painel local.")
		return
	}
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/"), "/")
	if len(parts) < 2 || len(parts) > 4 || parts[0] != "api" || parts[1] != "devices" {
		fail(w, 404, "Rota inexistente.")
		return
	}
	var id, action string
	if len(parts) > 2 {
		id = parts[2]
		if !validID.MatchString(id) {
			fail(w, 404, "Cadastro não encontrado.")
			return
		}
	}
	if len(parts) == 4 {
		action = parts[3]
	}
	var s settings
	var auth credentials
	switch {
	case len(parts) == 2 && r.Method == "POST", len(parts) == 3 && r.Method == "PUT":
		if !readJSON(w, r, &s) {
			return
		}
		if msg := s.validate(); msg != "" {
			fail(w, 400, msg)
			return
		}
	case len(parts) == 4 && r.Method == "POST" && action == "start":
		if !readJSON(w, r, &auth) {
			return
		}
	case len(parts) == 3 && r.Method == "DELETE", len(parts) == 4 && r.Method == "POST" && action != "":
		if !readJSON(w, r, &struct{}{}) {
			return
		}
	default:
		fail(w, 405, "Operação não disponível.")
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	i := f.index(id)
	if id != "" && i < 0 {
		fail(w, 404, "Cadastro não encontrado.")
		return
	}
	if action != "" {
		if f.report != "" || f.reader == nil {
			fail(w, 403, "Inicie a coleta no servidor Docker.")
			return
		}
		if msg := f.control(f.devices[i], action, auth); msg != "" {
			fail(w, 409, msg)
			return
		}
	} else {
		if rt := f.live[id]; rt != nil && rt.cancel != nil {
			fail(w, 409, "Pause a coleta antes de editar.")
			return
		}
		if r.Method != "DELETE" && f.conflict(s, id) {
			fail(w, 409, "IP ou MAC já utilizado por outro switch.")
			return
		}
		next := append([]device{}, f.devices...)
		if i < 0 {
			d := f.makeDevice(s)
			id = d.ID
			next = append(next, d)
		} else {
			d := next[i]
			if _, err := os.Stat(f.session(id)); !errors.Is(err, os.ErrNotExist) && (r.Method == "DELETE" || d.MAC != s.MAC || d.Controller != s.Controller) {
				fail(w, 409, "Pareamento salvo. Preserve o MAC, a controladora e o cadastro.")
				return
			}
			if r.Method == "DELETE" {
				next = slices.Delete(next, i, i+1)
			} else {
				next[i].settings = s
			}
		}
		if save(filepath.Join(f.dir, "devices.json"), next) != nil {
			fail(w, 500, "Falha ao salvar no volume de dados.")
			return
		}
		f.devices = next
		delete(f.live, id)
	}
	json.NewEncoder(w).Encode(map[string]string{"id": id})
}

func serveFleet(ctx context.Context, mode string) error {
	addr, dir, report, iface := ":8081", "/data", reportFile, ""
	var reader sampleReader
	if mode == "fleet" {
		addr, dir, report, iface = os.Getenv("FLEET_ADDR"), os.Getenv("FLEET_DIR"), "", os.Getenv("FLEET_IFACE")
		ap, err := netip.ParseAddrPort(addr)
		if err != nil || !ap.Addr().IsLoopback() || dir == "" || iface == "" || os.Getenv("FLEET_WORKER") == "" {
			return errors.New("confira o endereço de loopback, o volume, a interface e o leitor")
		}
		udp := newUDPReader(os.Getenv("FLEET_WORKER"))
		defer udp.Close()
		reader = udp
	}
	f, err := newFleet(ctx, dir, report, iface, reader)
	if err != nil {
		return err
	}
	srv := &http.Server{Addr: addr, Handler: f, ReadTimeout: 6 * time.Second, ReadHeaderTimeout: 4 * time.Second, WriteTimeout: 8 * time.Second, IdleTimeout: 20 * time.Second, MaxHeaderBytes: 16384}
	go func() { <-ctx.Done(); srv.Close() }()
	if e := srv.ListenAndServe(); !errors.Is(e, http.ErrServerClosed) {
		return e
	}
	return nil
}
