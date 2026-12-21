// UniFi virtual switch, isolated lab panel and read-only Linux fleet service.
package main

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"

	"oddparts.dev/unifi-emu/inform"
)

const (
	// US 8 release advertised to UniFi only. UDP checks the TP-Link build separately.
	virtualUS8Version = "7.6.11.17272"

	virtualMAC  = "02:54:50:10:80:05"
	inputFile   = "/input/ports.json"
	sessionFile = "/state/session.json"
	reportFile  = "/public/status.json"
)

//go:embed status.html
var dashboard []byte

type Status struct {
	BridgeRun   string    `json:"bridge_run"`
	ProfileSeq  uint64    `json:"profile_seq"`
	VirtualMAC  string    `json:"virtual_mac"`
	Adopted     bool      `json:"adopted"`
	LastHTTP    int       `json:"last_http"`
	LastAttempt int64     `json:"last_attempt"`
	Message     string    `json:"message"`
	Stale       bool      `json:"stale"`
	Snapshot    *Snapshot `json:"snapshot"`
	Plan        *Plan     `json:"plan"`
	Virtual     *Plan     `json:"virtual"`
}

// No saved system_cfg, SSH configuration, request bodies or physical identity.
type savedState struct {
	MAC     string
	Key     string
	GCM     bool
	Version string
	Virtual *Plan
}

var versionPattern = regexp.MustCompile(`^[a-zA-Z0-9._-]{1,64}$`)
var hostnamePattern = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)

func load(path string) (savedState, error) {
	return loadDeviceState(path, virtualMAC)
}

func loadDeviceState(path, mac string) (savedState, error) {
	var v savedState
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return v, nil
	}
	if err != nil || json.Unmarshal(raw, &v) != nil || v.MAC != mac || !keyOK(v.Key) {
		return savedState{}, errors.New("estado de sessão inválido")
	}
	return v, nil
}
func keyOK(s string) bool {
	k, err := hex.DecodeString(s)
	return err == nil && len(k) == 16 && s != inform.DefaultKey && !bytes.Equal(k, make([]byte, 16))
}
func save(path string, state any) error {
	raw, err := json.Marshal(state)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".session-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(raw); err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), path)
}

type Bridge struct {
	endpoint, ip, statePath string
	mac                     [6]byte
	hostname, modelDisplay  string
	uplink                  int
	readOnly                bool
	firmware                string
	client                  *http.Client
	state                   savedState
	boot                    time.Time
	status                  Status
}

func newBridge(endpoint, ip, path string) (*Bridge, error) {
	return newBridgeForIdentity(endpoint, ip, path, [6]byte{2, 0x54, 0x50, 0x10, 0x80, 5},
		"tl-sg108pe-lab", "TL-SG108PE LAB", 8, false)
}

func newDeviceBridge(endpoint, ip, path, mac, hostname string, uplink int) (*Bridge, error) {
	hardware, err := net.ParseMAC(mac)
	if err != nil || len(hardware) != 6 || hardware[0]&3 != 2 || hardware.String() == virtualMAC {
		return nil, errors.New("MAC virtual deve ser unicast local e distinto do laboratório")
	}
	hostname = strings.ToLower(hostname)
	if !hostnamePattern.MatchString(hostname) || hostname == "tl-sg108pe-lab" {
		return nil, errors.New("nome do dispositivo deve ser um rótulo DNS distinto do laboratório")
	}
	if uplink < 1 || uplink > 8 {
		return nil, errors.New("uplink deve ser uma porta entre 1 e 8")
	}
	absolutePath, err := filepath.Abs(path)
	if err != nil || path == "" || absolutePath == sessionFile {
		return nil, errors.New("arquivo de sessão deve ser distinto do laboratório")
	}
	return newBridgeForIdentity(endpoint, ip, absolutePath, [6]byte(hardware), hostname, "TL-SG108PE", uplink, true)
}

func newBridgeForIdentity(endpoint, ip, path string, mac [6]byte, hostname, modelDisplay string, uplink int, readOnly bool) (*Bridge, error) {
	macText := net.HardwareAddr(mac[:]).String()
	st, err := loadDeviceState(path, macText)
	if err != nil {
		return nil, err
	}
	boot := time.Now()
	if readOnly {
		st.Virtual = nil
	}
	return &Bridge{endpoint: endpoint, ip: ip, statePath: path, state: st, boot: boot,
		mac: mac, hostname: hostname, modelDisplay: modelDisplay, uplink: uplink, readOnly: readOnly,
		client: &http.Client{Timeout: 7 * time.Second, Transport: &http.Transport{Proxy: nil, DisableCompression: true, DisableKeepAlives: true},
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
		status: Status{BridgeRun: strconv.FormatInt(boot.UnixNano(), 10), VirtualMAC: macText,
			Stale: true, Adopted: st.Key != "", Virtual: st.Virtual}}, nil
}

func (b *Bridge) session(snapshot Snapshot) *inform.Session {
	mac := net.HardwareAddr(b.mac[:]).String()
	d := inform.Descriptor{MAC: mac, Serial: hex.EncodeToString(b.mac[:]), IP: b.ip, Model: "US8",
		ModelDisplay: b.modelDisplay, Type: "usw", Hostname: b.hostname, Version: virtualUS8Version}
	for i := 1; i <= 8; i++ {
		d.Ports = append(d.Ports, inform.Port{PortIdx: i, IfName: fmt.Sprintf("eth%d", i-1), Name: fmt.Sprintf("Port %d", i), Media: "GE", IsUplink: i == b.uplink})
	}
	uplinkName := d.Ports[b.uplink-1].IfName
	telemetry := inform.PayloadFunc(func(m map[string]any, _ time.Time, st inform.SessionState) {
		if !st.Adopted {
			return
		}
		delete(m, "sys_stats") // the library defaults are synthetic
		if !b.readOnly && b.state.Virtual != nil {
			snapshot = b.state.Virtual.overlay(snapshot)
		}
		table := snapshot.portTable(b.uplink)
		m["port_table"] = table
		m["uplink"] = uplinkName
		uplink := table[b.uplink-1]
		m["if_table"] = []map[string]any{{"name": uplinkName, "mac": mac, "ip": b.ip, "up": uplink["up"], "speed": uplink["speed"], "full_duplex": uplink["full_duplex"]}}
	})
	return inform.NewSessionWith(d, b.endpoint, b.boot, inform.SessionOptions{
		DeferCfgVersion: true, Payload: telemetry, Resume: &inform.SessionState{Key: b.state.Key, Adopted: b.state.Key != "", UseAESGCM: b.state.GCM, CfgVersion: b.state.Version},
	})
}

// Only the local virtual pairing lifecycle is accepted. No controller-supplied
// URL, arbitrary command, password, firmware or response data reaches the UI.
func (b *Bridge) reply(s *inform.Session, data []byte, status *Status) string {
	// Compression is optional. The codec supports zlib and snappy. Only
	// encrypted packets are allowed and negotiated GCM cannot be downgraded.
	if len(data) < 40 || data[14] != 0 || data[15]&1 == 0 || data[15]&0xf0 != 0 ||
		data[15]&6 == 6 || (b.state.GCM && data[15]&8 == 0) {
		return "Formato de resposta não suportado."
	}
	pkt, err := inform.Decode(data, s.AuthKey())
	if err != nil || pkt.MAC != b.mac || len(pkt.Payload) > 256<<10 {
		return "Resposta inform inválida."
	}
	var r struct {
		Type   string  `json:"_type"`
		Cmd    string  `json:"cmd"`
		Key    string  `json:"key"`
		System *string `json:"system_cfg"`
	}
	if json.Unmarshal(pkt.Payload, &r) != nil {
		return "Mensagem inválida."
	}
	hasProfile := r.Type == "setparam" && r.System != nil && *r.System != "" && b.state.Key != ""
	switch r.Type {
	case "noop":
		return "Controladora respondeu ao anúncio."
	case "cmd":
		if r.Cmd != "set-adopt" && r.Cmd != "adopt" {
			return "Comando ignorado no modo de leitura."
		}
		if !keyOK(r.Key) || (b.state.Key != "" && b.state.Key != r.Key) {
			return "Pareamento recusado."
		}
	case "setparam":
		if hasProfile && !b.readOnly {
			plan := virtualProfile(*r.System)
			status.Plan = &plan
		}
	default:
		return "Mensagem sem suporte no modo de leitura."
	}
	// Only the virtual, explicitly supported port profile is provisioned.
	// The endpoint is pinned, even if a reply asks to change it.
	s.Apply(time.Now(), pkt.Payload)
	if !s.Adopted() || !keyOK(s.AuthKey()) {
		return "Aguardando pareamento."
	}
	next := b.state
	next.MAC = net.HardwareAddr(b.mac[:]).String()
	next.Key = s.AuthKey()
	next.GCM = b.state.GCM || s.UseAESGCM()
	if v, _, pending := s.Pending(); pending && hasProfile && versionPattern.MatchString(v) {
		if b.readOnly {
			next.Version = v
		} else if !status.Plan.Invalid && !status.Plan.Protected {
			if v == b.state.Version && !reflect.DeepEqual(status.Plan, b.state.Virtual) {
				return "Conflito de versão no perfil virtual."
			}
			next.Version = v
			next.Virtual = status.Plan
		}
	}
	if !reflect.DeepEqual(next, b.state) {
		if save(b.statePath, next) != nil {
			return "Falha ao salvar a sessão virtual."
		}
		if next.Version != b.state.Version {
			status.ProfileSeq++
		}
		b.state = next
	}
	status.Adopted = true
	status.Virtual = b.state.Virtual
	if hasProfile {
		if b.readOnly {
			return "Perfil recebido em modo de leitura."
		}
		if status.Plan.Protected || status.Plan.Invalid {
			return "Pedido de portas recusado."
		}
		if next.Virtual == status.Plan {
			return "Perfil recebido pelo US 8 virtual. Consulte a tabela do TP-Link para verificar o estado físico."
		}
		return "Pedido recebido, aguardando uma versão válida."
	}
	return "Sessão virtual confirmada."
}
func (b *Bridge) tick(ctx context.Context, raw []byte, now time.Time) {
	st := b.status
	defer func() { b.status = st }()
	firmware := b.firmware
	if firmware == "" {
		firmware = switchFirmware
	}
	snapshot, err := parseSnapshotFor(raw, now, firmware)
	if err != nil {
		st.Stale = true
		st.Message = "Sem amostra válida. Anúncios pausados."
		return
	}
	st.Snapshot = &snapshot
	st.Stale = false
	st.LastHTTP = 0
	st.LastAttempt = now.Unix()
	st.Message = "Falha na comunicação com a controladora."
	s := b.session(snapshot)
	data, err := s.EncodeInform(now)
	if err != nil {
		return
	}
	req, err := http.NewRequestWithContext(ctx, "POST", b.endpoint, bytes.NewReader(data))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "application/x-binary")
	res, err := b.client.Do(req)
	if err != nil {
		return
	}
	defer res.Body.Close()
	st.LastHTTP = res.StatusCode
	body, err := io.ReadAll(io.LimitReader(res.Body, (64<<10)+1))
	if err != nil || len(body) > 64<<10 {
		return
	}
	if res.StatusCode == 404 && len(body) == 0 {
		st.Message = "Sem mensagem da controladora. Verifique a lista de dispositivos no UniFi."
		return
	}
	if res.StatusCode != 200 {
		return
	}
	st.Message = b.reply(s, body, &st)
}

// The dashboard container only mounts this sanitized, read-only report.
type panel string

func (path panel) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" && r.Method != "HEAD" {
		w.WriteHeader(405)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; connect-src 'self'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; frame-ancestors 'none'; base-uri 'none'")
	switch r.URL.Path {
	case "/":
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(dashboard)
	case "/status.json":
		w.Header().Set("Content-Type", "application/json")
		var st Status
		raw, err := os.ReadFile(string(path))
		if err != nil || json.Unmarshal(raw, &st) != nil {
			http.Error(w, "Aguardando a bridge.", 503)
			return
		}
		if st.Snapshot == nil || time.Since(time.Unix(st.Snapshot.Observed, 0)) > 120*time.Second {
			st.Stale = true
		}
		json.NewEncoder(w).Encode(st)
	default:
		http.NotFound(w, r)
	}
}
func (b *Bridge) run(ctx context.Context) {
	var prior string
	for {
		raw, _ := os.ReadFile(inputFile)
		b.tick(ctx, raw, time.Now())
		st := b.status
		if save(reportFile, st) != nil {
			log.Print("Falha ao salvar o estado do painel.")
		}
		if prior != st.Message {
			log.Printf("HTTP=%d %s", st.LastHTTP, st.Message)
			prior = st.Message
		}
		wait := 10 * time.Second
		if st.Stale {
			wait = 5 * time.Second
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}
func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	if len(os.Args) == 2 && (os.Args[1] == "panel" || os.Args[1] == "fleet") {
		if err := serveFleet(ctx, os.Args[1]); err != nil {
			log.Fatal(err)
		}
		return
	}
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		log.Fatal("Falha ao identificar a rede virtual.")
	}
	ip := ""
	for _, a := range addrs {
		if v, ok := a.(*net.IPNet); ok && v.IP.To4() != nil && v.IP.IsPrivate() {
			ip = v.IP.String()
			break
		}
	}
	if ip == "" {
		log.Fatal("Endereço virtual ausente.")
	}
	// UniFi validates the reported inform_url as an IP literal.
	addrs4, err := net.DefaultResolver.LookupIP(ctx, "ip4", "unifi")
	if err != nil || len(addrs4) != 1 || !addrs4[0].IsPrivate() {
		log.Fatal("Controladora local indisponível.")
	}
	b, err := newBridge("http://"+addrs4[0].String()+":8080/inform", ip, sessionFile)
	if err != nil {
		log.Fatal(err)
	}
	b.run(ctx)
}
