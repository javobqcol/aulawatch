// SPDX-License-Identifier: GPL-3.0-or-later
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func logErr(msg string) {
	p := filepath.Join(os.TempDir(), "aulawatch-agent.log")
	f, err := os.OpenFile(p, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%s %s\n", time.Now().Format(time.RFC3339), msg)
}

type AgentState struct {
	lastScreenSHA   string
	lastBroadcastID string
	warnedLogoutID  string
	doneLogoutID    string
	prevMode        string
	prevMute        bool
	examSig         string
	remoteTicketID  string
	mirror          MirrorManager
	lastUpdateCheck time.Time
}

func msgTitle(lang, key string) string {
	es := strings.HasPrefix(strings.ToLower(lang), "es")
	switch key {
	case "broadcast":
		if es {
			return "Mensaje del docente"
		}
		return "Message from teacher"
	case "logout_warn":
		if es {
			return "Cierre de sesión próximo"
		}
		return "Session Closing Soon"
	case "attention":
		if es {
			return "AULAWATCH · ATENCIÓN"
		}
		return "AULAWATCH · ATTENTION"
	case "exam_title":
		if es {
			return "Modo Examen"
		}
		return "Exam Mode"
	case "exam_body":
		if es {
			return "Cerrando navegadores abiertos para aplicar las restricciones de examen."
		}
		return "Closing open browsers to apply exam restrictions."
	}
	return "AulaWatch"
}

func logoutWarnBody(lang string, sec int) string {
	if strings.HasPrefix(strings.ToLower(lang), "es") {
		return fmt.Sprintf("¡Guarda tu trabajo! Esta sesión se cerrará en %d segundos.", sec)
	}
	return fmt.Sprintf("Save your work! This session will close in %d seconds.", sec)
}

func runTick(api *APIClient, cfg Config, st *AgentState, runMode string) {
	isSystem := runMode == "system"
	isSession := runMode == "session"
	doMachine := runMode == "all" || isSystem
	doUser := runMode == "all" || isSession

	// Periodic self-update check (only in 'all' or 'system' mode, since SYSTEM owns ProgramData\AulaWatch)
	if doMachine && time.Since(st.lastUpdateCheck) >= 10*time.Minute {
		st.lastUpdateCheck = time.Now()
		taskName := "AulaWatchSessionAgent"
		if isSystem {
			taskName = "AulaWatchSystemAgent"
		}
		if CheckAndApplySelfUpdate(api, taskName) {
			os.Exit(0)
		}
	}

	user := ""
	sessionState := "sddm"
	if doUser {
		user = DetectActiveUser()
		if user != "" {
			sessionState = "active"
		}
	}

	mode := "normal"
	focus := false
	if pol, err := api.FetchPolicy(); err == nil && pol != nil {
		if m := strings.ToLower(strings.TrimSpace(pol.Mode)); m != "" {
			mode = m
		}
		focus = pol.Focus

		if doUser {
			// Attention fullscreen topmost overlay (updates message live, tears down on exit)
			attMsg := strings.TrimSpace(pol.Message)
			if attMsg == "" {
				if strings.HasPrefix(strings.ToLower(cfg.Lang), "es") {
					attMsg = "Por favor presta atención al frente del salón."
				} else {
					attMsg = "Please look at the front of the classroom."
				}
			}
			SyncAttentionOverlay(mode == "attention", msgTitle(cfg.Lang, "attention"), attMsg)

			// Teacher screen broadcast (WebRTC WHEP viewer in dedicated Edge/Chrome kiosk window)
			SyncDemoViewer(cfg, pol.Demo)

			// Speaker mute via CoreAudio/WASAPI (enforce while true so student cannot unmute;
			// unmute once on transition true -> false).
			if pol.MuteSpeakers {
				if err := SetSystemSpeakerMute(true); err != nil {
					logErr("mute_speakers(true): " + err.Error())
				}
				st.prevMute = true
			} else if st.prevMute {
				if err := SetSystemSpeakerMute(false); err != nil {
					logErr("mute_speakers(false): " + err.Error())
				}
				st.prevMute = false
			}
		}

		// Exam Mode browser policies + USB lock + one-time browser close on -> exam.
		// Always allow the AulaWatch server origin so Demo Broadcast works even during Exam Mode.
		effectiveAllow := append([]string(nil), pol.ExamAllowlist...)
		if u, err := url.Parse(cfg.ServerURL); err == nil && u.Hostname() != "" {
			effectiveAllow = append(effectiveAllow, u.Hostname())
		}
		allowSig := strings.Join(effectiveAllow, "|")
		if mode == "exam" {
			if st.prevMode != "exam" || st.examSig != allowSig {
				ApplyExamPolicies(true, effectiveAllow)
				st.examSig = allowSig
			}
			if doUser && st.prevMode != "exam" {
				CloseBrowsersForExam(msgTitle(cfg.Lang, "exam_title"), msgTitle(cfg.Lang, "exam_body"))
			}
		} else if st.prevMode == "" || st.prevMode == "exam" || st.examSig != "" {
			// Also self-heal on first poll after restart/update/reboot in case a previous
			// Exam Mode left stale URLBlocklist or USBSTOR keys behind.
			ApplyExamPolicies(false, nil)
			st.examSig = ""
		}
		st.prevMode = mode

		if doUser {
			// Live in-session mirror + SendInput relay (never kicks the student off Windows 10/11).
			// Keep legacy win-rdp only if the server explicitly sends protocol == "rdp".
			if pol.Remote != nil && pol.Remote.Active && pol.Remote.TicketID != "" {
				if strings.EqualFold(pol.Remote.Protocol, "mirror") {
					st.mirror.Sync(cfg, true, pol.Remote.TicketID, pol.Remote.ViewOnly)
					st.remoteTicketID = pol.Remote.TicketID
				} else if st.remoteTicketID != pol.Remote.TicketID {
					st.mirror.Sync(cfg, false, "", false)
					SyncRemoteRDP(true, pol.Remote.Username, pol.Remote.Password)
					st.remoteTicketID = pol.Remote.TicketID
				}
			} else if st.remoteTicketID != "" {
				st.mirror.Sync(cfg, false, "", false)
				SyncRemoteRDP(false, "", "")
				st.remoteTicketID = ""
			}
		}

		if doMachine && pol.Poweroff {
			_ = api.SendHeartbeat(HeartbeatPayload{
				Host:          cfg.Hostname,
				ActiveUser:    user,
				SessionState:  "poweroff",
				Mode:          mode,
				AgentVersion:  AgentVersion,
				DisplayScale:  1.0,
				RemoteBackend: "win-mirror",
				AckPoweroff:   true,
			})
			_ = PowerOffHost()
			return
		}

		if doUser && pol.Broadcast != nil && pol.Broadcast.ID != "" && pol.Broadcast.ID != st.lastBroadcastID {
			st.lastBroadcastID = pol.Broadcast.ID
			switch strings.ToLower(pol.Broadcast.Kind) {
			case "message":
				if pol.Broadcast.Value != "" {
					ShowMessageBox(msgTitle(cfg.Lang, "broadcast"), pol.Broadcast.Value, false)
				}
			case "url":
				_ = OpenURL(pol.Broadcast.Value)
			}
		}

		if doUser && pol.Logout != nil && pol.Logout.ID != "" && pol.Logout.ID != st.doneLogoutID {
			if pol.Logout.Execute {
				st.doneLogoutID = pol.Logout.ID
				_ = LogoutUser()
				return
			} else if pol.Logout.ID != st.warnedLogoutID {
				st.warnedLogoutID = pol.Logout.ID
				ShowMessageBox(msgTitle(cfg.Lang, "logout_warn"), logoutWarnBody(cfg.Lang, pol.Logout.RemainingSec), true)
			}
		}
	}

	if isSystem {
		return
	}

	_ = api.SendHeartbeat(HeartbeatPayload{
		Host:           cfg.Hostname,
		ActiveUser:     user,
		SessionState:   sessionState,
		Mode:           mode,
		AgentVersion:   AgentVersion,
		DisplayScale:   1.0,
		RemoteBackend:  "win-mirror",
		RemoteTicketID: st.remoteTicketID,
	})

	if user == "" {
		return
	}

	frames := 1
	if focus {
		frames = 4
	}
	for i := 0; i < frames; i++ {
		jpg, err := CaptureScreenJPEG(focus)
		if err != nil {
			logErr("capture: " + err.Error())
		} else if len(jpg) > 0 {
			sum := sha256.Sum256(jpg)
			digest := hex.EncodeToString(sum[:])
			if digest != st.lastScreenSHA {
				if uerr := api.UploadScreen(jpg); uerr != nil {
					logErr("upload: " + uerr.Error())
				} else {
					st.lastScreenSHA = digest
				}
			}
		}
		if i+1 < frames {
			time.Sleep(900 * time.Millisecond)
		}
	}
}

func main() {
	cfgPath := flag.String("config", DefaultConfigPath(), "Path to agent.json configuration file")
	runMode := flag.String("mode", "all", "Agent mode: all (default), system (elevated HKLM/USB/poweroff/update), or session (user desktop UI/mirror)")
	showVer := flag.Bool("version", false, "Print agent version and exit")
	flag.Parse()

	modeNorm := strings.ToLower(strings.TrimSpace(*runMode))
	if modeNorm != "all" && modeNorm != "system" && modeNorm != "session" {
		fmt.Fprintf(os.Stderr, "aulawatch-agent-win: invalid --mode %q (expected all|system|session)\n", *runMode)
		os.Exit(1)
	}

	if *showVer {
		fmt.Println("aulawatch-agent-win", AgentVersion)
		return
	}

	cfg, err := LoadConfig(*cfgPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "aulawatch-agent-win: failed to load %s: %v\n", *cfgPath, err)
		os.Exit(1)
	}

	api, err := NewAPIClient(cfg)
	if err != nil {
		fmt.Fprintf(os.Stderr, "aulawatch-agent-win: invalid API config: %v\n", err)
		os.Exit(1)
	}

	st := &AgentState{}
	// Trigger first self-update check 1 minute after startup rather than blocking boot
	st.lastUpdateCheck = time.Now().Add(-9 * time.Minute)
	interval := time.Duration(cfg.PollSec) * time.Second
	for {
		runTick(api, cfg, st, modeNorm)
		time.Sleep(interval)
	}
}
