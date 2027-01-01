// SPDX-License-Identifier: GPL-3.0-or-later
package main

import (
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"time"
)

type BroadcastDirective struct {
	ID    string `json:"id"`
	Kind  string `json:"kind"`
	Value string `json:"value"`
}

type LogoutDirective struct {
	ID           string `json:"id"`
	WarnSec      int    `json:"warn_sec"`
	RemainingSec int    `json:"remaining_sec"`
	DeadlineTS   int64  `json:"deadline_ts"`
	Execute      bool   `json:"execute"`
}

type RemoteDirective struct {
	Active   bool   `json:"active"`
	Protocol string `json:"protocol"`
	TicketID string `json:"ticket_id"`
	Port     int    `json:"port"`
	Username string `json:"username"`
	Password string `json:"password"`
	ViewOnly bool   `json:"view_only"`
}

type DemoDirective struct {
	Active    bool   `json:"active"`
	Stream    string `json:"stream"`
	StartedBy string `json:"started_by"`
	ViewToken string `json:"view_token"`
	WhepPath  string `json:"whep_path"`
}

type PolicyResponse struct {
	OK            bool                `json:"ok"`
	Host          string              `json:"host"`
	RoomID        string              `json:"room_id"`
	RoomName      string              `json:"room_name"`
	Mode          string              `json:"mode"`
	ExamAllowlist []string            `json:"exam_allowlist"`
	MuteSpeakers  bool                `json:"mute_speakers"`
	Message       string              `json:"message"`
	Poweroff      bool                `json:"poweroff"`
	Focus         bool                `json:"focus"`
	Remote        *RemoteDirective    `json:"remote,omitempty"`
	Demo          *DemoDirective      `json:"demo,omitempty"`
	Broadcast     *BroadcastDirective `json:"broadcast,omitempty"`
	Logout        *LogoutDirective    `json:"logout,omitempty"`
}

type HeartbeatPayload struct {
	Host           string  `json:"host"`
	ActiveUser     string  `json:"active_user"`
	SessionState   string  `json:"session_state"`
	Mode           string  `json:"mode"`
	AgentVersion   string  `json:"agent_version"`
	DisplayScale   float64 `json:"display_scale"`
	RemoteBackend  string  `json:"remote_backend"`
	RemoteTicketID string  `json:"remote_ticket_id"`
	AckPoweroff    bool    `json:"ack_poweroff,omitempty"`
}

type APIClient struct {
	cfg    Config
	client *http.Client
}

func NewAPIClient(cfg Config) (*APIClient, error) {
	tlsCfg := &tls.Config{
		MinVersion:         tls.VersionTLS12,
		InsecureSkipVerify: cfg.InsecureSkipVerify,
	}
	if cfg.CACert != "" {
		pemData, err := os.ReadFile(cfg.CACert)
		if err != nil {
			return nil, fmt.Errorf("read ca_cert: %w", err)
		}
		pool, _ := x509.SystemCertPool()
		if pool == nil {
			pool = x509.NewCertPool()
		}
		if !pool.AppendCertsFromPEM(pemData) {
			return nil, fmt.Errorf("invalid PEM in ca_cert: %s", cfg.CACert)
		}
		tlsCfg.RootCAs = pool
	}
	tr := &http.Transport{TLSClientConfig: tlsCfg}
	return &APIClient{
		cfg:    cfg,
		client: &http.Client{Transport: tr, Timeout: 8 * time.Second},
	}, nil
}

func (a *APIClient) doJSON(method, path string, body any, out any) error {
	var rd io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rd = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, a.cfg.ServerURL+path, rd)
	if err != nil {
		return err
	}
	req.Header.Set("X-Aulawatch-Token", a.cfg.Token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := a.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("%s %s: HTTP %d", method, path, resp.StatusCode)
	}
	if out != nil {
		return json.NewDecoder(resp.Body).Decode(out)
	}
	return nil
}

func (a *APIClient) FetchPolicy() (*PolicyResponse, error) {
	var pol PolicyResponse
	q := url.QueryEscape(a.cfg.Hostname)
	if err := a.doJSON(http.MethodGet, "/api/v1/agent/policy?host="+q, nil, &pol); err != nil {
		return nil, err
	}
	return &pol, nil
}

func (a *APIClient) SendHeartbeat(hb HeartbeatPayload) error {
	return a.doJSON(http.MethodPost, "/api/v1/agent/heartbeat", hb, nil)
}

type WinLatestResponse struct {
	OK           bool   `json:"ok"`
	Available    bool   `json:"available"`
	SHA256       string `json:"sha256"`
	Size         int64  `json:"size"`
	DownloadPath string `json:"download_path"`
}

func (a *APIClient) FetchWinLatest() (*WinLatestResponse, error) {
	var out WinLatestResponse
	if err := a.doJSON(http.MethodGet, "/api/v1/agent/win/latest", nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (a *APIClient) DownloadWinBinary(path string) ([]byte, error) {
	if path == "" {
		path = "/api/v1/agent/win/download"
	}
	req, err := http.NewRequest(http.MethodGet, a.cfg.ServerURL+path, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("X-Aulawatch-Token", a.cfg.Token)
	resp, err := a.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("download win binary: HTTP %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 64*1024*1024))
}

func (a *APIClient) UploadScreen(jpegBytes []byte) error {
	q := url.QueryEscape(a.cfg.Hostname)
	req, err := http.NewRequest(http.MethodPost, a.cfg.ServerURL+"/api/v1/agent/screen?host="+q, bytes.NewReader(jpegBytes))
	if err != nil {
		return err
	}
	req.Header.Set("X-Aulawatch-Token", a.cfg.Token)
	req.Header.Set("X-Aulawatch-Host", a.cfg.Hostname)
	req.Header.Set("Content-Type", "image/jpeg")
	resp, err := a.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("upload screen: HTTP %d", resp.StatusCode)
	}
	return nil
}
