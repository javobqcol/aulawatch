// SPDX-License-Identifier: GPL-3.0-or-later
package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

const AgentVersion = "0.1.0-win"

type Config struct {
	ServerURL          string `json:"server_url"`
	Token              string `json:"token"`
	CACert             string `json:"ca_cert"`
	InsecureSkipVerify bool   `json:"insecure_skip_verify"`
	Hostname           string `json:"hostname"`
	PollSec            int    `json:"poll_sec"`
	Lang               string `json:"lang"`
}

func DefaultConfigPath() string {
	pd := os.Getenv("ProgramData")
	if pd == "" {
		pd = `C:\ProgramData`
	}
	return filepath.Join(pd, "AulaWatch", "agent.json")
}

func ShortHostname() string {
	h, err := os.Hostname()
	if err != nil || strings.TrimSpace(h) == "" {
		return "WIN-PC"
	}
	short := strings.SplitN(strings.TrimSpace(h), ".", 2)[0]
	return strings.ToUpper(short)
}

func LoadConfig(path string) (Config, error) {
	cfg := Config{
		PollSec:  4,
		Hostname: ShortHostname(),
		Lang:     "es",
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return cfg, err
	}
	// Strip UTF-8 BOM (Windows PowerShell 5.1 Set-Content -Encoding UTF8 emits one)
	raw = bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return cfg, err
	}
	cfg.ServerURL = strings.TrimRight(strings.TrimSpace(cfg.ServerURL), "/")
	cfg.Token = strings.TrimSpace(cfg.Token)
	if strings.TrimSpace(cfg.Hostname) == "" {
		cfg.Hostname = ShortHostname()
	} else {
		cfg.Hostname = strings.ToUpper(strings.SplitN(strings.TrimSpace(cfg.Hostname), ".", 2)[0])
	}
	if cfg.PollSec < 2 {
		cfg.PollSec = 2
	}
	if cfg.PollSec > 30 {
		cfg.PollSec = 30
	}
	return cfg, nil
}
