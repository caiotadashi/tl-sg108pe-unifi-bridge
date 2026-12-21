// Test transport only. No service, no device discovery or access to a real switch.
package lab

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"reflect"
	"testing"
	"time"

	"oddparts.dev/unifi-emu/inform"
	"oddparts.dev/unifi-emu/informtest"
)

const local = "http://127.0.0.1:8080/inform"

func session(url string) *inform.Session {
	d := inform.Descriptor{
		MAC: "02:54:50:10:80:05", Serial: "025450108005", IP: "192.0.2.8",
		Model: "US8", ModelDisplay: "TL-SG108PE LAB", Type: "usw",
		Hostname: "tl-sg108pe-lab", Version: "7.4.1.16850",
	}
	for i := 1; i <= 8; i++ {
		d.Ports = append(d.Ports, inform.Port{PortIdx: i, IfName: fmt.Sprintf("eth%d", i-1),
			Name: fmt.Sprintf("Port %d", i), Media: "GE"})
	}
	return inform.NewSessionWith(d, url, time.Now(), inform.SessionOptions{DeferCfgVersion: true})
}

func exchange(t *testing.T, s *inform.Session, url string) []byte {
	t.Helper()
	body, err := s.EncodeInform(time.Now())
	if err != nil {
		t.Fatal(err)
	}
	client := http.Client{
		Timeout:       5 * time.Second,
		Transport:     &http.Transport{Proxy: nil, DisableKeepAlives: true},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	res, err := client.Post(url, "application/x-binary", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		t.Fatal(err)
	}
	if url == local && res.StatusCode == http.StatusNotFound && len(data) == 0 {
		t.Skip("HTTP 404 vazio antes da adoção. Uma resposta pendente é possível, mas não comprova registro.")
	}
	if res.StatusCode != 200 {
		t.Fatalf("inform: HTTP %d (%d bytes)", res.StatusCode, len(data))
	}
	pkt, err := inform.Decode(data, s.AuthKey())
	if err != nil {
		t.Fatal("resposta sem mensagem inform decodificável")
	}
	var reply struct {
		Type string `json:"_type"`
	}
	if json.Unmarshal(pkt.Payload, &reply) != nil || reply.Type == "" {
		t.Fatal("resposta sem tipo")
	}
	t.Logf("HTTP %d, resposta inform %q", res.StatusCode, reply.Type)
	return pkt.Payload
}

func TestSimulada(t *testing.T) {
	controller := informtest.New(t)
	s := session(controller.URL())
	var ephemeral [16]byte
	if _, err := rand.Read(ephemeral[:]); err != nil {
		t.Fatal(err)
	}
	config, err := os.ReadFile("../porta3.cfg")
	if err != nil {
		t.Fatal(err)
	}
	push, err := json.Marshal(map[string]string{"_type": "setparam", "cfgversion": "abcd", "system_cfg": string(config)})
	if err != nil {
		t.Fatal(err)
	}
	controller.Reply(
		informtest.JSON(fmt.Sprintf(`{"_type":"cmd","cmd":"set-adopt","key":"%s"}`, hex.EncodeToString(ephemeral[:]))),
		informtest.JSON(string(push)),
	)
	s.Apply(time.Now(), exchange(t, s, controller.URL()))
	if !s.Adopted() {
		t.Fatal("adoção simulada não ocorreu")
	}
	s.Apply(time.Now(), exchange(t, s, controller.URL()))
	version, received, ok := s.Pending()
	if !ok || version != "abcd" || received != string(config) || s.State().CfgVersion == version {
		t.Fatal("a sessão precisa aguardar a confirmação da porta")
	}
	if os.Getenv("LAB_8051") != "1" {
		t.Log("sessão simulada, sem confirmação da CPU")
		return
	}
	// The executable is run from tests/protocol inside the offline container.
	// There is no path from the real controller to this fixture.
	cmd := exec.Command("python3", "-m", "tests.integracao", "--fixture")
	cmd.Dir = "../.."
	cmd.Stdin = bytes.NewBufferString(received)
	result, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	var readback []int
	if json.Unmarshal(result, &readback) != nil || !reflect.DeepEqual(readback, []int{1, 4, 0, 1, 0, 1, 1, 0, 1, 1, 1, 1, 1}) {
		t.Fatal("o estado lido no 8051 não confirma a alteração", readback)
	}
	if err := s.MarkApplied(version); err != nil {
		t.Fatal(err)
	}
	controller.Reply(informtest.JSON(`{"_type":"noop"}`))
	exchange(t, s, controller.URL())
	last, ok := controller.LastInform()
	if !ok || last.Fields["cfgversion"] != version {
		t.Fatal("faltou a confirmação na sessão simulada")
	}
	t.Log("porta 3 desabilitada no 8051 simulado. A versão foi confirmada após a releitura das oito portas.")
}

func TestLocal(t *testing.T) {
	if os.Getenv("LAB_INFORM") != "1" {
		t.Skip("teste manual com a controladora local")
	}
	// One initial request only. Do not process an adoption command or retain keys.
	exchange(t, session(local), local)
}
