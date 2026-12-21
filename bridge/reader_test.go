package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func fixtureReader(t *testing.T) *udpReader {
	t.Helper()
	path := filepath.Join(t.TempDir(), "worker.mjs")
	script := `
import { createInterface } from 'node:readline'
let count = 0
for await (const line of createInterface({ input: process.stdin })) {
  const request = JSON.parse(line)
  const { id } = request
  if (process.argv.length !== 2 || Object.keys(process.env).some(key => key !== '__CF_USER_TEXT_ENCODING')) process.exit(21)
  if (id === 'hang') await new Promise(() => setInterval(() => {}, 60_000))
  if (id === 'wrong') console.log(JSON.stringify({ id: 'other', snapshot: {} }))
  else if (id === 'unknown') console.log(JSON.stringify({ id, error: request.password }))
  else if (id === 'auth') console.log(JSON.stringify({ id, error: 'auth' }))
  else if (request.forget && Object.keys(request).length === 2) {
    console.log(JSON.stringify({ id, forgot: true }))
  } else if (request.username === 'operator' && request.password === 'fixture secret') {
    console.log(JSON.stringify({ id, snapshot: { count: ++count } }))
  } else process.exit(22)
}
`
	if err := os.WriteFile(path, []byte(script), 0600); err != nil {
		t.Fatal(err)
	}
	reader := newUDPReader(path)
	t.Cleanup(reader.Close)
	return reader
}

func TestUDPReaderProtocol(t *testing.T) {
	reader := fixtureReader(t)
	t.Setenv("NODE_OPTIONS", "--invalid-fixture-option")
	for _, tc := range []struct {
		request  udpRequest
		snapshot string
		code     string
	}{
		{request: udpRequest{ID: "a", Username: "operator", Password: "fixture secret"}, snapshot: `{"count":1}`},
		{request: udpRequest{ID: "auth"}, code: "auth"},
		{request: udpRequest{ID: "a", Username: "operator", Password: "fixture secret"}, snapshot: `{"count":2}`},
		{request: udpRequest{ID: "a", Forget: true}},
		{request: udpRequest{ID: "wrong"}, code: "worker"},
		{request: udpRequest{ID: "unknown", Password: "fixture secret"}, code: "worker"},
		{request: udpRequest{ID: "a", Username: "operator", Password: "fixture secret"}, snapshot: `{"count":1}`},
	} {
		snapshot, code := reader.Read(context.Background(), tc.request)
		if string(snapshot) != tc.snapshot || code != tc.code {
			t.Fatalf("unexpected result for %q: snapshot=%q code=%q", tc.request.ID, snapshot, code)
		}
	}
}

func TestUDPReaderTimeoutReapsWorker(t *testing.T) {
	reader := fixtureReader(t)
	request := udpRequest{ID: "a", Username: "operator", Password: "fixture secret"}
	if _, code := reader.Read(context.Background(), request); code != "" {
		t.Fatalf("start failed: %s", code)
	}
	old := reader.cmd
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if _, code := reader.Read(ctx, udpRequest{ID: "hang"}); code != "timeout" {
		t.Fatalf("stalled worker returned %q", code)
	}
	if old.ProcessState == nil {
		t.Fatal("stalled worker was not reaped")
	}
	snapshot, code := reader.Read(context.Background(), request)
	if string(snapshot) != `{"count":1}` || code != "" {
		t.Fatalf("restart failed: snapshot=%q code=%q", snapshot, code)
	}
	reader.Close()
	if _, code := reader.Read(context.Background(), request); code != "worker" {
		t.Fatalf("closed worker returned %q", code)
	}
}
