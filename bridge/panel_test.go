package main

import (
	"encoding/json"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPanelReadOnly(t *testing.T) {
	path := filepath.Join(t.TempDir(), "status.json")
	request := func(verb, url string, code int) string {
		t.Helper()
		w := httptest.NewRecorder()
		panel(path).ServeHTTP(w, httptest.NewRequest(verb, url, nil))
		if w.Code != code {
			t.Fatalf("%s %s: HTTP %d", verb, url, w.Code)
		}
		return w.Body.String()
	}
	request("GET", "/status.json", 503)
	request("POST", "/status.json", 405)
	request("GET", "/state/session.json", 404)
	request("GET", "/", 200)
	now := time.Now()
	snapshot, err := ParseSnapshot(loopSnapshot(t, now), now)
	if err != nil {
		t.Fatal(err)
	}
	snapshot.Observed -= 125
	snapshot.Source = "udp"
	if err := save(path, map[string]any{"snapshot": snapshot, "secret": "private-token"}); err != nil {
		t.Fatal(err)
	}
	body := request("GET", "/status.json", 200)
	var st Status
	if json.Unmarshal([]byte(body), &st) != nil || !st.Stale || strings.Contains(body, "private-token") {
		t.Fatal("old snapshot should be stale and unrelated fields should be discarded")
	}
	if st.Snapshot == nil || st.Snapshot.Source != "udp" {
		t.Fatal("status should preserve the last snapshot's source")
	}
}
