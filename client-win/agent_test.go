// SPDX-License-Identifier: GPL-3.0-or-later
package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestLoadConfigAndDefaults(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "agent.json")
	raw := `{"server_url":"https://10.10.0.10:8443/","token":"secret123","hostname":"win-lab-01.ad.local","poll_sec":1}`
	if err := os.WriteFile(p, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadConfig(p)
	if err != nil {
		t.Fatalf("LoadConfig failed: %v", err)
	}
	if cfg.ServerURL != "https://10.10.0.10:8443" {
		t.Fatalf("unexpected server_url: %q", cfg.ServerURL)
	}
	if cfg.Hostname != "WIN-LAB-01" {
		t.Fatalf("unexpected hostname: %q", cfg.Hostname)
	}
	if cfg.PollSec != 2 {
		t.Fatalf("expected poll_sec clamped to 2, got %d", cfg.PollSec)
	}
}

func TestOpenURLValidation(t *testing.T) {
	if err := OpenURL("javascript:alert(1)"); err == nil {
		t.Fatal("expected javascript: URL to be rejected")
	}
	if err := OpenURL("https://moodle.example.org"); err != nil {
		t.Fatalf("expected https URL to pass: %v", err)
	}
}

func TestBGRAEncodeJPEG(t *testing.T) {
	w, h := 160, 120
	bgra := make([]byte, w*h*4)
	for i := 0; i < w*h; i++ {
		bgra[i*4+0] = 200 // B
		bgra[i*4+1] = 100 // G
		bgra[i*4+2] = 50  // R
		bgra[i*4+3] = 255
	}
	img := bgraToResizedRGBA(bgra, w, h, 80)
	if img.Bounds().Dx() != 80 || img.Bounds().Dy() != 60 {
		t.Fatalf("unexpected resized bounds: %v", img.Bounds())
	}
	jpg, err := encodeJPEG(img, 68)
	if err != nil || len(jpg) < 3 || jpg[0] != 0xFF || jpg[1] != 0xD8 {
		t.Fatalf("invalid JPEG output: len=%d err=%v", len(jpg), err)
	}
}

func TestAPIClientPolicyAndHeartbeat(t *testing.T) {
	var mu sync.Mutex
	var seenTok string
	var seenHB HeartbeatPayload

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seenTok = r.Header.Get("X-Aulawatch-Token")
		mu.Unlock()
		switch r.URL.Path {
		case "/api/v1/agent/policy":
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(PolicyResponse{
				OK:     true,
				Host:   "WIN-PC01",
				RoomID: "sala-1",
				Mode:   "exam",
				Focus:  true,
			})
		case "/api/v1/agent/heartbeat":
			var hb HeartbeatPayload
			_ = json.NewDecoder(r.Body).Decode(&hb)
			mu.Lock()
			seenHB = hb
			mu.Unlock()
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"ok":true}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	cfg := Config{ServerURL: srv.URL, Token: "tok-abc", Hostname: "WIN-PC01", PollSec: 4}
	api, err := NewAPIClient(cfg)
	if err != nil {
		t.Fatal(err)
	}
	pol, err := api.FetchPolicy()
	if err != nil {
		t.Fatal(err)
	}
	if pol.Mode != "exam" || !pol.Focus {
		t.Fatalf("unexpected policy: %+v", pol)
	}
	err = api.SendHeartbeat(HeartbeatPayload{
		Host:          "WIN-PC01",
		ActiveUser:    "student1",
		SessionState:  "active",
		Mode:          pol.Mode,
		AgentVersion:  AgentVersion,
		DisplayScale:  1.0,
		RemoteBackend: "win-rdp",
	})
	if err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	if seenTok != "tok-abc" || seenHB.RemoteBackend != "win-rdp" {
		t.Fatalf("unexpected server capture: tok=%q hb=%+v", seenTok, seenHB)
	}
}

func TestMirrorWSFramingAndAccept(t *testing.T) {
	// RFC 6455 section 1.3 known test vector
	want := "s3pPLMBiTxaQ9kYGzzhZRbK+xOo="
	if got := computeWSAccept("dGhlIHNhbXBsZSBub25jZQ=="); got != want {
		t.Fatalf("computeWSAccept mismatch: got %q want %q", got, want)
	}

	var buf bytes.Buffer
	payload := []byte(`{"t":"move","x":0.5,"y":0.25}`)
	if err := writeMaskedWSFrame(&buf, 0x1, payload); err != nil {
		t.Fatalf("writeMaskedWSFrame failed: %v", err)
	}
	op, got, err := readServerWSFrame(&buf, 1024)
	if err != nil {
		t.Fatalf("readServerWSFrame failed: %v", err)
	}
	if op != 0x1 || !bytes.Equal(got, payload) {
		t.Fatalf("roundtrip mismatch: op=%d got=%q", op, got)
	}
	var ev InputEvent
	if err := json.Unmarshal(got, &ev); err != nil || ev.Type != "move" || ev.X != 0.5 || ev.Y != 0.25 {
		t.Fatalf("InputEvent decode failed: ev=%+v err=%v", ev, err)
	}
}

func TestBuildDemoViewerURL(t *testing.T) {
	if u := buildDemoViewerURL("https://10.10.0.10:8443", &DemoDirective{Active: false, Stream: "lw_1", ViewToken: "tok"}); u != "" {
		t.Fatalf("expected empty URL when inactive, got %q", u)
	}
	u := buildDemoViewerURL("https://10.10.0.10:8443/", &DemoDirective{
		Active:    true,
		Stream:    "lw_sala1_abcd1234",
		ViewToken: "vt-xyz",
		StartedBy: "teacher1",
	})
	want := "https://10.10.0.10:8443/demo-viewer.html?by=teacher1&stream=lw_sala1_abcd1234&token=vt-xyz"
	if u != want {
		t.Fatalf("unexpected demo URL:\n got: %q\nwant: %q", u, want)
	}
}

func TestNeedsSelfUpdate(t *testing.T) {
	a := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	b := "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	if needsSelfUpdate(a, a) {
		t.Fatal("expected false when hashes match")
	}
	if !needsSelfUpdate(a, b) {
		t.Fatal("expected true when hashes differ")
	}
	if needsSelfUpdate(a, "short") {
		t.Fatal("expected false for invalid remote hash")
	}
}
