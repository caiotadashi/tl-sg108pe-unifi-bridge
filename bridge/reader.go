package main

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"os/exec"
	"sync"
	"time"
)

type udpRequest struct {
	ID       string `json:"id"`
	IP       string `json:"ip,omitempty"`
	MAC      string `json:"mac,omitempty"`
	Iface    string `json:"iface,omitempty"`
	Firmware string `json:"firmware,omitempty"`
	Routed   bool   `json:"routed,omitempty"`
	Username string `json:"username,omitempty"`
	Password string `json:"password,omitempty"`
	Forget   bool   `json:"forget,omitempty"`
}

type udpResponse struct {
	ID       string          `json:"id"`
	Error    string          `json:"error"`
	Forgot   bool            `json:"forgot"`
	Snapshot json.RawMessage `json:"snapshot"`
}

type udpReader struct {
	worker string
	gate   chan struct{}
	closed chan struct{}
	once   sync.Once
	cmd    *exec.Cmd
	input  io.WriteCloser
	output io.ReadCloser
	lines  *bufio.Scanner
}

func newUDPReader(worker string) *udpReader {
	return &udpReader{
		worker: worker,
		gate:   make(chan struct{}, 1),
		closed: make(chan struct{}),
	}
}

// start and stop require holding gate.
func (r *udpReader) start() error {
	cmd := exec.Command("node", r.worker)
	cmd.Env = []string{}
	input, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	output, err := cmd.StdoutPipe()
	if err != nil {
		input.Close()
		return err
	}
	if err := cmd.Start(); err != nil {
		input.Close()
		output.Close()
		return err
	}
	r.cmd, r.input, r.output = cmd, input, output
	r.lines = bufio.NewScanner(output)
	return nil
}

func (r *udpReader) stop() {
	if r.cmd == nil {
		return
	}
	r.cmd.Process.Kill()
	r.input.Close()
	r.output.Close()
	r.cmd.Wait()
	r.cmd, r.input, r.output, r.lines = nil, nil, nil, nil
}

func (r *udpReader) Read(ctx context.Context, req udpRequest) (json.RawMessage, string) {
	ctx, cancel := context.WithTimeout(ctx, 40*time.Second)
	defer cancel()
	select {
	case <-ctx.Done():
		return nil, "timeout"
	case <-r.closed:
		return nil, "worker"
	case r.gate <- struct{}{}:
	}
	defer func() { <-r.gate }()
	select {
	case <-ctx.Done():
		return nil, "timeout"
	case <-r.closed:
		return nil, "worker"
	default:
	}

	if r.cmd == nil && r.start() != nil {
		return nil, "worker"
	}
	input, lines := r.input, r.lines
	result := make(chan udpResponse, 1)
	go func() {
		var response udpResponse
		if json.NewEncoder(input).Encode(req) == nil && lines.Scan() {
			if json.Unmarshal(lines.Bytes(), &response) != nil {
				response = udpResponse{}
			}
		}
		result <- response
	}()
	select {
	case <-ctx.Done():
		r.stop()
		<-result
		return nil, "timeout"
	case <-r.closed:
		r.stop()
		<-result
		return nil, "worker"
	case response := <-result:
		if response.ID != "" && response.ID == req.ID {
			switch {
			case response.Error != "" && !response.Forgot && len(response.Snapshot) == 0:
				switch response.Error {
				case "worker", "identity", "auth", "timeout", "interface", "invalid", "subnet", "login_timeout":
					return nil, response.Error
				}
			case response.Error == "" && req.Forget && response.Forgot && len(response.Snapshot) == 0:
				return nil, ""
			case response.Error == "" && !req.Forget && !response.Forgot &&
				len(response.Snapshot) > 0 && response.Snapshot[0] == '{':
				return response.Snapshot, ""
			}
		}
		r.stop()
		return nil, "worker"
	}
}

func (r *udpReader) Close() {
	r.once.Do(func() { close(r.closed) })
	r.gate <- struct{}{}
	defer func() { <-r.gate }()
	r.stop()
}
