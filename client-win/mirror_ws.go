// SPDX-License-Identifier: GPL-3.0-or-later
package main

import (
	"bufio"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"
)

const wsGUID = "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"

// InputEvent is sent from the teacher browser over WSS to the in-session Windows agent.
type InputEvent struct {
	Type string  `json:"t"` // "move", "down", "up", "wheel", "key"
	X    float64 `json:"x,omitempty"`
	Y    float64 `json:"y,omitempty"`
	Btn  int     `json:"b,omitempty"` // 0=left, 1=middle, 2=right
	D    int     `json:"d,omitempty"` // wheel delta (e.g. 120 / -120)
	VK   uint16  `json:"vk,omitempty"`
	Char string  `json:"k,omitempty"`
	Down bool    `json:"down,omitempty"`
}

func computeWSAccept(key string) string {
	h := sha1.Sum([]byte(strings.TrimSpace(key) + wsGUID))
	return base64.StdEncoding.EncodeToString(h[:])
}

// writeMaskedWSFrame encodes and writes a client-to-server RFC 6455 masked frame.
func writeMaskedWSFrame(w io.Writer, opcode byte, payload []byte) error {
	var hdr [14]byte
	hdr[0] = 0x80 | (opcode & 0x0F)
	n := len(payload)
	idx := 2
	switch {
	case n < 126:
		hdr[1] = 0x80 | byte(n)
	case n <= 65535:
		hdr[1] = 0x80 | 126
		binary.BigEndian.PutUint16(hdr[2:4], uint16(n))
		idx = 4
	default:
		hdr[1] = 0x80 | 127
		binary.BigEndian.PutUint64(hdr[2:10], uint64(n))
		idx = 10
	}
	var mask [4]byte
	_, _ = rand.Read(mask[:])
	copy(hdr[idx:idx+4], mask[:])
	idx += 4

	if _, err := w.Write(hdr[:idx]); err != nil {
		return err
	}
	if n == 0 {
		return nil
	}
	masked := make([]byte, n)
	for i := 0; i < n; i++ {
		masked[i] = payload[i] ^ mask[i&3]
	}
	_, err := w.Write(masked)
	return err
}

// readServerWSFrame reads a single RFC 6455 frame from the server.
func readServerWSFrame(r io.Reader, maxPayload int) (byte, []byte, error) {
	var head [2]byte
	if _, err := io.ReadFull(r, head[:]); err != nil {
		return 0, nil, err
	}
	opcode := head[0] & 0x0F
	masked := (head[1] & 0x80) != 0
	length := int64(head[1] & 0x7F)
	switch length {
	case 126:
		var ext [2]byte
		if _, err := io.ReadFull(r, ext[:]); err != nil {
			return 0, nil, err
		}
		length = int64(binary.BigEndian.Uint16(ext[:]))
	case 127:
		var ext [8]byte
		if _, err := io.ReadFull(r, ext[:]); err != nil {
			return 0, nil, err
		}
		length = int64(binary.BigEndian.Uint64(ext[:]))
	}
	if length < 0 || length > int64(maxPayload) {
		return 0, nil, fmt.Errorf("ws payload too large: %d", length)
	}
	var mask [4]byte
	if masked {
		if _, err := io.ReadFull(r, mask[:]); err != nil {
			return 0, nil, err
		}
	}
	payload := make([]byte, length)
	if length > 0 {
		if _, err := io.ReadFull(r, payload); err != nil {
			return 0, nil, err
		}
	}
	if masked {
		for i := range payload {
			payload[i] ^= mask[i&3]
		}
	}
	return opcode, payload, nil
}

func dialMirrorWS(cfg Config, ticketID string) (net.Conn, *bufio.Reader, error) {
	u, err := url.Parse(cfg.ServerURL)
	if err != nil {
		return nil, nil, err
	}
	host := u.Host
	if !strings.Contains(host, ":") {
		if u.Scheme == "https" {
			host += ":443"
		} else {
			host += ":80"
		}
	}
	tlsCfg := &tls.Config{
		MinVersion:         tls.VersionTLS12,
		InsecureSkipVerify: cfg.InsecureSkipVerify,
	}
	if cfg.CACert != "" {
		pemData, rerr := os.ReadFile(cfg.CACert)
		if rerr != nil {
			return nil, nil, rerr
		}
		pool, _ := x509.SystemCertPool()
		if pool == nil {
			pool = x509.NewCertPool()
		}
		if !pool.AppendCertsFromPEM(pemData) {
			return nil, nil, fmt.Errorf("invalid ca_cert PEM")
		}
		tlsCfg.RootCAs = pool
	}
	var conn net.Conn
	dialer := &net.Dialer{Timeout: 8 * time.Second}
	if strings.EqualFold(u.Scheme, "https") {
		conn, err = tls.DialWithDialer(dialer, "tcp", host, tlsCfg)
	} else {
		conn, err = dialer.Dial("tcp", host)
	}
	if err != nil {
		return nil, nil, err
	}

	var keyRaw [16]byte
	_, _ = rand.Read(keyRaw[:])
	wsKey := base64.StdEncoding.EncodeToString(keyRaw[:])
	path := fmt.Sprintf("/api/v1/agent/mirror/ws?host=%s&ticket=%s", url.QueryEscape(cfg.Hostname), url.QueryEscape(ticketID))
	reqStr := fmt.Sprintf(
		"GET %s HTTP/1.1\r\nHost: %s\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Key: %s\r\nSec-WebSocket-Version: 13\r\nX-Aulawatch-Token: %s\r\nX-Aulawatch-Host: %s\r\n\r\n",
		path, u.Host, wsKey, cfg.Token, cfg.Hostname,
	)
	if _, err := conn.Write([]byte(reqStr)); err != nil {
		_ = conn.Close()
		return nil, nil, err
	}
	br := bufio.NewReader(conn)
	resp, err := http.ReadResponse(br, &http.Request{Method: http.MethodGet})
	if err != nil {
		_ = conn.Close()
		return nil, nil, err
	}
	if resp.StatusCode != http.StatusSwitchingProtocols {
		_ = conn.Close()
		return nil, nil, fmt.Errorf("mirror ws upgrade failed: HTTP %d", resp.StatusCode)
	}
	if resp.Header.Get("Sec-WebSocket-Accept") != computeWSAccept(wsKey) {
		_ = conn.Close()
		return nil, nil, fmt.Errorf("mirror ws invalid Sec-WebSocket-Accept")
	}
	return conn, br, nil
}

// MirrorManager owns at most one active outbound WSS mirror + input session.
type MirrorManager struct {
	mu       sync.Mutex
	ticketID string
	stopCh   chan struct{}
}

func (m *MirrorManager) Sync(cfg Config, active bool, ticketID string, viewOnly bool) {
	m.mu.Lock()
	if !active || ticketID == "" {
		if m.stopCh != nil {
			close(m.stopCh)
			m.stopCh = nil
			m.ticketID = ""
		}
		m.mu.Unlock()
		return
	}
	if m.ticketID == ticketID && m.stopCh != nil {
		m.mu.Unlock()
		return
	}
	if m.stopCh != nil {
		close(m.stopCh)
	}
	ch := make(chan struct{})
	m.stopCh = ch
	m.ticketID = ticketID
	m.mu.Unlock()

	go m.runLoop(cfg, ticketID, viewOnly, ch)
}

func (m *MirrorManager) runLoop(cfg Config, ticketID string, viewOnly bool, stopCh <-chan struct{}) {
	conn, br, err := dialMirrorWS(cfg, ticketID)
	if err != nil {
		logErr("mirror dial: " + err.Error())
		m.clearIfCurrent(ticketID)
		return
	}
	defer func() {
		_ = conn.Close()
		m.clearIfCurrent(ticketID)
	}()

	var wmu sync.Mutex
	doneCh := make(chan struct{})

	// Reader goroutine: incoming input JSON events from teacher browser
	go func() {
		defer close(doneCh)
		for {
			_ = conn.SetReadDeadline(time.Now().Add(45 * time.Second))
			op, payload, rerr := readServerWSFrame(br, 64*1024)
			if rerr != nil {
				return
			}
			switch op {
			case 0x8: // Close
				return
			case 0x9: // Ping
				wmu.Lock()
				_ = writeMaskedWSFrame(conn, 0xA, payload)
				wmu.Unlock()
			case 0x1: // Text JSON input event
				if viewOnly {
					continue
				}
				var ev InputEvent
				if json.Unmarshal(payload, &ev) == nil {
					InjectInput(ev)
				}
			}
		}
	}()

	// Writer loop: capture desktop JPEG frames sequentially (never pile up ticks)
	lastSHA := ""
	timer := time.NewTimer(10 * time.Millisecond)
	defer timer.Stop()
	for {
		select {
		case <-stopCh:
			wmu.Lock()
			_ = writeMaskedWSFrame(conn, 0x8, nil)
			wmu.Unlock()
			return
		case <-doneCh:
			return
		case <-timer.C:
			t0 := time.Now()
			jpg, cerr := CaptureScreenJPEG(true)
			if cerr == nil && len(jpg) > 0 {
				sum := sha256.Sum256(jpg)
				digest := hex.EncodeToString(sum[:])
				if digest != lastSHA {
					wmu.Lock()
					_ = conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
					werr := writeMaskedWSFrame(conn, 0x2, jpg)
					wmu.Unlock()
					if werr != nil {
						return
					}
					lastSHA = digest
				}
			}
			// Pace next frame ~120ms after start (minimum 50ms gap) to keep CPU light.
			wait := 120*time.Millisecond - time.Since(t0)
			if wait < 50*time.Millisecond {
				wait = 50 * time.Millisecond
			}
			timer.Reset(wait)
		}
	}
}

func (m *MirrorManager) clearIfCurrent(ticketID string) {
	m.mu.Lock()
	if m.ticketID == ticketID {
		m.ticketID = ""
		m.stopCh = nil
	}
	m.mu.Unlock()
}
