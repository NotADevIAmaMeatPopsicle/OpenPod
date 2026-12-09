package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"embed"
	"encoding/json"
	"encoding/pem"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"math"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"
)

//go:embed web/*
var webFS embed.FS

var mdnsRe = regexp.MustCompile(`[0-9a-fA-F-]{8,}\.local`)

func rewriteMDNS(s, ip string) string {
	if net.ParseIP(ip) == nil {
		return s
	}
	return mdnsRe.ReplaceAllString(s, ip)
}

type Config struct {
	RoomName          string `json:"roomName"`
	SignageURL        string `json:"signageUrl"`
	SignageIdleSec    int    `json:"signageIdleSec"`
	CalendarURL       string `json:"calendarUrl"`
	ModerationEnabled bool   `json:"moderationEnabled"`
	Locked            bool   `json:"locked"`
	HDMIMode          string `json:"hdmiMode"`
	EDIDProfile       string `json:"edidProfile"`
	DualDisplayMode   string `json:"dualDisplayMode"`
	DualDisplaySwap   bool   `json:"dualDisplaySwap"`
	MQTTBroker        string `json:"mqttBroker"`
	MQTTUser          string `json:"mqttUser"`
	MQTTPass          string `json:"mqttPass"`
}

type Peer struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Role     string `json:"role"` // "display" or "client"
	Approved bool   `json:"approved"`
	Sharing  bool   `json:"sharing"`
	Docked   bool   `json:"docked"`
	Source   string `json:"source"`
	ws       *WSConn
}

type HDMIStatus struct {
	Available     bool    `json:"available"`
	Locked        bool    `json:"locked"`
	Width         int     `json:"width"`
	Height        int     `json:"height"`
	FPS           float64 `json:"fps"`
	AudioPresent  bool    `json:"audioPresent"`
	AudioRate     int     `json:"audioRate"`
	AudioMuted    bool    `json:"audioMuted"`
	Mode          string  `json:"mode"`
	EDID          string  `json:"edid"`
	EDIDMode      string  `json:"edidMode"`
	DisplayWidth  int     `json:"displayWidth"`
	DisplayHeight int     `json:"displayHeight"`
	ShowSeq       int     `json:"showSeq"`
}

type Hub struct {
	mu            sync.RWMutex
	certMu        sync.RWMutex
	pin           string
	cfg           Config
	cfgPath       string
	dataDir       string
	tlsCert       *tls.Certificate
	peers         map[string]*Peer
	cal           *CalendarManager
	mqtt          *MQTTBridge
	lanIP         string
	host          string
	osLabel       string
	httpAdr       string
	tlsAdr        string
	hdmiURL       string
	hdmi          HDMIStatus
	hdmiMuted     bool
	displayWidth    int
	displayHeight   int
	displayName     string
	displayCount    int
	secondaryWidth  int
	secondaryHeight int
	secondaryName   string
	lastEDIDSync    time.Time
	hdmiShowSeq     int
}

func randomPIN() string {
	n, err := rand.Int(rand.Reader, big.NewInt(9000))
	if err != nil {
		return "4829"
	}
	return fmt.Sprintf("%04d", n.Int64()+1000)
}

func detectLANIP() string {
	conn, err := net.Dial("udp", "8.8.8.8:80")
	if err == nil {
		defer conn.Close()
		if addr, ok := conn.LocalAddr().(*net.UDPAddr); ok && addr.IP != nil {
			return addr.IP.String()
		}
	}
	ifaces, _ := net.Interfaces()
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := iface.Addrs()
		for _, a := range addrs {
			if ipnet, ok := a.(*net.IPNet); ok && ipnet.IP.To4() != nil {
				return ipnet.IP.String()
			}
		}
	}
	return "127.0.0.1"
}

func isAndroidHost() bool {
	_, err := os.Stat("/system/build.prop")
	return err == nil
}

func detectOSLabel() string {
	if isAndroidHost() {
		return "Android 15 (SP8096)"
	}
	return "Android Engine (" + runtime.GOARCH + ")"
}

func (h *Hub) loadConfig() {
	b, err := os.ReadFile(h.cfgPath)
	if err != nil {
		return
	}
	var saved Config
	if err := json.Unmarshal(b, &saved); err == nil {
		if saved.RoomName != "" {
			h.cfg.RoomName = saved.RoomName
		}
		h.cfg.SignageURL = saved.SignageURL
		h.cfg.SignageIdleSec = saved.SignageIdleSec
		h.cfg.CalendarURL = saved.CalendarURL
		h.cfg.ModerationEnabled = saved.ModerationEnabled
		h.cfg.Locked = saved.Locked
		if saved.HDMIMode != "" {
			h.cfg.HDMIMode = saved.HDMIMode
		}
		if saved.EDIDProfile != "" {
			h.cfg.EDIDProfile = saved.EDIDProfile
		}
		if saved.DualDisplayMode != "" {
			h.cfg.DualDisplayMode = saved.DualDisplayMode
		}
		h.cfg.DualDisplaySwap = saved.DualDisplaySwap
		h.cfg.MQTTBroker = saved.MQTTBroker
		h.cfg.MQTTUser = saved.MQTTUser
		h.cfg.MQTTPass = saved.MQTTPass
	}
}

func (h *Hub) saveConfigLocked() {
	_ = os.MkdirAll(filepath.Dir(h.cfgPath), 0700)
	b, err := json.MarshalIndent(h.cfg, "", "  ")
	if err == nil {
		_ = os.WriteFile(h.cfgPath, b, 0644)
	}
}

func isConcreteEDIDProfile(p string) bool {
	return p == "1080p60-audio" || p == "720p60-audio" || p == "xga-1024x768" || p == "vga-640x480"
}

func (h *Hub) resolveDesiredEDIDLocked() string {
	if isConcreteEDIDProfile(h.cfg.EDIDProfile) {
		return h.cfg.EDIDProfile
	}
	w, ht := h.displayWidth, h.displayHeight
	if h.displayCount >= 2 && h.secondaryWidth > 0 && h.secondaryHeight > 0 {
		if h.cfg.DualDisplayMode == "hdmi2" && !h.cfg.DualDisplaySwap {
			w, ht = h.secondaryWidth, h.secondaryHeight
		} else if h.secondaryWidth*h.secondaryHeight > w*ht {
			w, ht = h.secondaryWidth, h.secondaryHeight
		}
	}
	if w <= 0 || ht <= 0 {
		return "1080p60-audio"
	}
	if w >= 1920 && ht >= 1080 {
		return "1080p60-audio"
	}
	if w >= 1280 && ht >= 720 {
		return "720p60-audio"
	}
	if w >= 1024 && ht >= 768 {
		return "xga-1024x768"
	}
	return "vga-640x480"
}

func (h *Hub) applyEDIDProfile(ctx context.Context, prof string) error {
	h.mu.Lock()
	h.lastEDIDSync = time.Now()
	urlStr := h.hdmiURL + "/edid?profile=" + url.QueryEscape(prof)
	h.mu.Unlock()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, urlStr, nil)
	if err != nil {
		return err
	}
	resp, err := (&http.Client{Timeout: 3 * time.Second}).Do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	return nil
}

func (h *Hub) statePayloadLocked() map[string]any {
	clients := make([]*Peer, 0)
	for _, p := range h.peers {
		if p.Role == "client" {
			clients = append(clients, p)
		}
	}
	hdmiSt := h.hdmi
	if h.cfg.HDMIMode == "persistent" {
		hdmiSt.Mode = "pinned"
	} else if h.cfg.HDMIMode != "" {
		hdmiSt.Mode = h.cfg.HDMIMode
	} else {
		hdmiSt.Mode = "auto"
	}
	edidMode := h.cfg.EDIDProfile
	if edidMode == "" || (!isConcreteEDIDProfile(edidMode) && edidMode != "auto") {
		edidMode = "auto"
	}
	hdmiSt.EDIDMode = edidMode
	if hdmiSt.EDID == "" {
		hdmiSt.EDID = h.resolveDesiredEDIDLocked()
	}
	hdmiSt.DisplayWidth = h.displayWidth
	hdmiSt.DisplayHeight = h.displayHeight
	hdmiSt.AudioMuted = h.hdmiMuted
	hdmiSt.ShowSeq = h.hdmiShowSeq
	dualMode := h.cfg.DualDisplayMode
	if dualMode != "welcome" && dualMode != "hdmi2" {
		dualMode = "mirror"
	}
	return map[string]any{
		"type":      "state",
		"pin":       h.pin,
		"config":    h.cfg,
		"hostname":  h.host,
		"os":        h.osLabel,
		"lanIP":     h.lanIP,
		"joinUrl":   fmt.Sprintf("https://%s%s/join.html", h.lanIP, h.tlsAdr),
		"clients":   clients,
		"hdmi":      hdmiSt,
		"dualDisplay": map[string]any{
			"available":       h.displayCount >= 2,
			"displayCount":    h.displayCount,
			"mode":            dualMode,
			"swap":            h.cfg.DualDisplaySwap,
			"primaryWidth":    h.displayWidth,
			"primaryHeight":   h.displayHeight,
			"secondaryWidth":  h.secondaryWidth,
			"secondaryHeight": h.secondaryHeight,
			"secondaryName":   h.secondaryName,
		},
		"calendar": h.cal.Events(),
		"capabilities": map[string]bool{
			"webrtc":      true,
			"annotate":    true,
			"signage":     true,
			"calendar":    true,
			"mqtt":        true,
			"hdmiIn":      hdmiSt.Available,
			"dualDisplay": h.displayCount >= 2,
		},
		"timestamp": time.Now().Unix(),
	}
}

func (h *Hub) broadcastState() {
	h.mu.RLock()
	st := h.statePayloadLocked()
	data, _ := json.Marshal(st)
	peers := make([]*Peer, 0, len(h.peers))
	for _, p := range h.peers {
		peers = append(peers, p)
	}
	mqtt := h.mqtt
	h.mu.RUnlock()
	for _, p := range peers {
		_ = p.ws.WriteText(data)
	}
	if mqtt != nil {
		go mqtt.PublishState(st)
	}
}

func (h *Hub) broadcastJSON(msg any, exceptID string) {
	data, err := json.Marshal(msg)
	if err != nil {
		return
	}
	h.mu.RLock()
	peers := make([]*Peer, 0, len(h.peers))
	for _, p := range h.peers {
		if p.ID != exceptID {
			peers = append(peers, p)
		}
	}
	h.mu.RUnlock()
	for _, p := range peers {
		_ = p.ws.WriteText(data)
	}
}

func (h *Hub) sendToDisplays(msg any) {
	data, err := json.Marshal(msg)
	if err != nil {
		return
	}
	h.mu.RLock()
	var displays []*Peer
	for _, p := range h.peers {
		if p.Role == "display" {
			displays = append(displays, p)
		}
	}
	h.mu.RUnlock()
	for _, p := range displays {
		_ = p.ws.WriteText(data)
	}
}

func (h *Hub) sendToPeer(id string, msg any) {
	data, err := json.Marshal(msg)
	if err != nil {
		return
	}
	h.mu.RLock()
	p := h.peers[id]
	h.mu.RUnlock()
	if p != nil {
		_ = p.ws.WriteText(data)
	}
}

func (h *Hub) handleWS(w http.ResponseWriter, r *http.Request) {
	ws, err := UpgradeWebSocket(w, r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	defer ws.Close()

	role := r.URL.Query().Get("role")
	if role != "display" && role != "display2" {
		role = "client"
	}
	name := r.URL.Query().Get("name")
	if name == "" {
		if role == "display" {
			name = "Pod Display"
		} else if role == "display2" {
			name = "Pod Display 2"
		} else {
			name = "Guest"
		}
	}
	pin := r.URL.Query().Get("pin")

	idBytes := make([]byte, 4)
	_, _ = rand.Read(idBytes)
	peerID := fmt.Sprintf("%s-%x", role[:1], idBytes)

	h.mu.Lock()
	if role == "client" {
		if h.cfg.Locked {
			h.mu.Unlock()
			_ = ws.WriteText([]byte(`{"type":"error","message":"Room is locked by moderator"}`))
			return
		}
		if pin != h.pin {
			h.mu.Unlock()
			_ = ws.WriteText([]byte(`{"type":"error","message":"Invalid Screen Key"}`))
			return
		}
	}
	peer := &Peer{
		ID:       peerID,
		Name:     name,
		Role:     role,
		Approved: role == "display" || role == "display2" || !h.cfg.ModerationEnabled,
		Source:   "webrtc",
		ws:       ws,
	}
	h.peers[peerID] = peer
	welcome, _ := json.Marshal(map[string]any{
		"type":     "welcome",
		"id":       peerID,
		"role":     role,
		"approved": peer.Approved,
	})
	h.mu.Unlock()

	_ = ws.WriteText(welcome)
	h.broadcastState()
	peerIP, _, _ := net.SplitHostPort(r.RemoteAddr)

	defer func() {
		h.mu.Lock()
		delete(h.peers, peerID)
		h.mu.Unlock()
		h.broadcastJSON(map[string]any{"type": "peer_left", "id": peerID}, peerID)
		h.broadcastState()
	}()

	for {
		raw, err := ws.ReadText()
		if err != nil {
			return
		}
		var msg map[string]any
		if err := json.Unmarshal(raw, &msg); err != nil {
			continue
		}
		msgType, _ := msg["type"].(string)
		msg["from"] = peerID
		msg["fromName"] = peer.Name

		switch msgType {
		case "offer":
			h.mu.Lock()
			p := h.peers[peerID]
			approved := p != nil && p.Approved
			if approved {
				p.Sharing = true
				p.Docked = false
			}
			h.mu.Unlock()
			if !approved {
				_ = ws.WriteText([]byte(`{"type":"error","message":"Waiting for moderator approval"}`))
				continue
			}
			if sdpMap, ok := msg["sdp"].(map[string]any); ok {
				if sdpStr, ok := sdpMap["sdp"].(string); ok {
					sdpMap["sdp"] = rewriteMDNS(sdpStr, peerIP)
				}
			}
			h.sendToDisplays(msg)
			h.broadcastState()

		case "answer", "ice":
			if sdpMap, ok := msg["sdp"].(map[string]any); ok {
				if sdpStr, ok := sdpMap["sdp"].(string); ok {
					sdpMap["sdp"] = rewriteMDNS(sdpStr, peerIP)
				}
			}
			if candMap, ok := msg["candidate"].(map[string]any); ok {
				if candStr, ok := candMap["candidate"].(string); ok {
					candMap["candidate"] = rewriteMDNS(candStr, peerIP)
				}
			}
			if to, _ := msg["to"].(string); to != "" {
				h.sendToPeer(to, msg)
			} else {
				h.sendToDisplays(msg)
			}

		case "stop_share":
			h.mu.Lock()
			if p := h.peers[peerID]; p != nil {
				p.Sharing = false
			}
			h.mu.Unlock()
			h.sendToDisplays(msg)
			h.broadcastState()

		case "annotate", "annotate_clear", "layout":
			h.broadcastJSON(msg, peerID)

		case "moderate":
			action, _ := msg["action"].(string)
			target, _ := msg["target"].(string)
			h.mu.Lock()
			switch action {
			case "approve":
				if tp := h.peers[target]; tp != nil {
					tp.Approved = true
					_ = tp.ws.WriteText([]byte(`{"type":"approved"}`))
				}
			case "deny", "kick":
				if tp := h.peers[target]; tp != nil {
					_ = tp.ws.WriteText([]byte(`{"type":"kicked","message":"Removed by moderator"}`))
					_ = tp.ws.Close()
					delete(h.peers, target)
				}
			case "dock":
				if tp := h.peers[target]; tp != nil {
					tp.Docked = !tp.Docked
				}
			case "lock":
				h.cfg.Locked = !h.cfg.Locked
				h.saveConfigLocked()
			case "moderation":
				h.cfg.ModerationEnabled = !h.cfg.ModerationEnabled
				h.saveConfigLocked()
			case "clear_all":
				for _, p := range h.peers {
					if p.Role == "client" {
						p.Sharing = false
						_ = p.ws.WriteText([]byte(`{"type":"force_stop"}`))
					}
				}
			}
			h.mu.Unlock()
			h.broadcastState()
		}
	}
}

func (h *Hub) handleAPI(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	if r.URL.Path == "/api/qr.svg" {
		h.mu.RLock()
		u := fmt.Sprintf("https://%s%s/join.html?pin=%s", h.lanIP, h.tlsAdr, h.pin)
		h.mu.RUnlock()
		w.Header().Set("Content-Type", "image/svg+xml")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write([]byte(GenerateQRSVG(u)))
		return
	}

	w.Header().Set("Content-Type", "application/json")
	switch r.URL.Path {
	case "/api/status":
		h.mu.RLock()
		st := h.statePayloadLocked()
		h.mu.RUnlock()
		_ = json.NewEncoder(w).Encode(st)

	case "/api/pin/rotate":
		h.mu.Lock()
		h.pin = randomPIN()
		pin := h.pin
		h.mu.Unlock()
		h.broadcastState()
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "pin": pin})

	case "/api/clear":
		h.mu.Lock()
		for _, p := range h.peers {
			if p.Role == "client" {
				p.Sharing = false
				_ = p.ws.WriteText([]byte(`{"type":"force_stop"}`))
			}
		}
		h.mu.Unlock()
		h.broadcastState()
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})

	case "/api/network/refresh":
		newIP := detectLANIP()
		h.mu.Lock()
		changed := newIP != "" && newIP != h.lanIP
		if changed {
			h.lanIP = newIP
		}
		curIP := h.lanIP
		dataDir := h.dataDir
		joinURL := fmt.Sprintf("https://%s%s/join.html", curIP, h.tlsAdr)
		h.mu.Unlock()
		if changed {
			if cert, err := ensureSelfSignedCert(curIP, dataDir); err == nil {
				h.certMu.Lock()
				h.tlsCert = &cert
				h.certMu.Unlock()
			}
			h.broadcastState()
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok":      true,
			"changed": changed,
			"lanIP":   curIP,
			"joinUrl": joinURL,
		})

	case "/api/config":
		if r.Method == http.MethodPost {
			var next Config
			if err := json.NewDecoder(r.Body).Decode(&next); err == nil {
				var calChanged bool
				var newCal string
				h.mu.Lock()
				if next.RoomName != "" {
					h.cfg.RoomName = next.RoomName
				}
				h.cfg.SignageURL = next.SignageURL
				if next.SignageIdleSec >= 0 {
					h.cfg.SignageIdleSec = next.SignageIdleSec
				}
				if next.CalendarURL != h.cfg.CalendarURL {
					h.cfg.CalendarURL = next.CalendarURL
					calChanged = true
					newCal = next.CalendarURL
				}
				h.cfg.ModerationEnabled = next.ModerationEnabled
				h.cfg.Locked = next.Locked
				if next.HDMIMode != "" {
					h.cfg.HDMIMode = next.HDMIMode
				}
				if next.MQTTBroker != "" {
					h.cfg.MQTTBroker = next.MQTTBroker
					h.cfg.MQTTUser = next.MQTTUser
					h.cfg.MQTTPass = next.MQTTPass
					h.mqtt = NewMQTTBridge(h.cfg.MQTTBroker, h.cfg.MQTTUser, h.cfg.MQTTPass, h.host, h.cfg.RoomName)
				}
				h.saveConfigLocked()
				h.mu.Unlock()
				if calChanged {
					h.cal.SetURL(newCal)
				}
				h.broadcastState()
			}
		}
		h.mu.RLock()
		cfg := h.cfg
		h.mu.RUnlock()
		_ = json.NewEncoder(w).Encode(cfg)

	case "/api/hdmi/mode":
		if r.Method == http.MethodPost {
			var body struct {
				Mode string `json:"mode"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err == nil {
				m := strings.ToLower(strings.TrimSpace(body.Mode))
				if m == "persistent" {
					m = "pinned"
				}
				if m == "auto" || m == "pinned" || m == "hidden" {
					h.mu.Lock()
					h.cfg.HDMIMode = m
					if m == "auto" || m == "pinned" {
						h.hdmiShowSeq++
					}
					h.saveConfigLocked()
					h.mu.Unlock()
					h.broadcastState()
				}
			}
		}
		h.mu.RLock()
		mode := h.cfg.HDMIMode
		h.mu.RUnlock()
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "mode": mode})

	case "/api/hdmi/audio":
		qMute := r.URL.Query().Get("mute")
		if qMute == "1" || qMute == "true" || qMute == "0" || qMute == "false" {
			h.mu.Lock()
			h.hdmiMuted = (qMute == "1" || qMute == "true")
			h.mu.Unlock()
			h.broadcastState()
		} else if r.Method == http.MethodPost {
			var body struct {
				Muted *bool `json:"muted"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err == nil && body.Muted != nil {
				h.mu.Lock()
				h.hdmiMuted = *body.Muted
				h.mu.Unlock()
				h.broadcastState()
			}
		}
		h.mu.RLock()
		muted := h.hdmiMuted
		h.mu.RUnlock()
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "muted": muted})

	case "/api/display/info":
		if r.Method == http.MethodPost {
			var body struct {
				Width           int    `json:"width"`
				Height          int    `json:"height"`
				Name            string `json:"name"`
				DisplayCount    int    `json:"displayCount"`
				SecondaryWidth  int    `json:"secondaryWidth"`
				SecondaryHeight int    `json:"secondaryHeight"`
				SecondaryName   string `json:"secondaryName"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err == nil && body.Width > 0 && body.Height > 0 {
				dc := body.DisplayCount
				if dc <= 0 {
					dc = 1
				}
				var needApply string
				var changed bool
				h.mu.Lock()
				if body.Width != h.displayWidth || body.Height != h.displayHeight || body.Name != h.displayName ||
					dc != h.displayCount || body.SecondaryWidth != h.secondaryWidth || body.SecondaryHeight != h.secondaryHeight ||
					body.SecondaryName != h.secondaryName {
					changed = true
				}
				h.displayWidth = body.Width
				h.displayHeight = body.Height
				h.displayName = body.Name
				h.displayCount = dc
				h.secondaryWidth = body.SecondaryWidth
				h.secondaryHeight = body.SecondaryHeight
				h.secondaryName = body.SecondaryName
				desired := h.resolveDesiredEDIDLocked()
				if h.cfg.EDIDProfile == "" || h.cfg.EDIDProfile == "auto" {
					if h.hdmi.Available && h.hdmi.EDID != desired {
						needApply = desired
					}
				}
				h.mu.Unlock()
				if needApply != "" {
					if err := h.applyEDIDProfile(r.Context(), needApply); err != nil {
						log.Printf("Auto EDID switch (%s) failed: %v", needApply, err)
					}
				}
				if changed || needApply != "" {
					h.broadcastState()
				}
			}
		}
		h.mu.RLock()
		dw, dh, dn, dc := h.displayWidth, h.displayHeight, h.displayName, h.displayCount
		desired := h.resolveDesiredEDIDLocked()
		h.mu.RUnlock()
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok":           true,
			"width":        dw,
			"height":       dh,
			"name":         dn,
			"displayCount": dc,
			"desiredEdid":  desired,
		})

	case "/api/display/dual":
		if r.Method == http.MethodPost {
			var body struct {
				Mode string `json:"mode"`
				Swap *bool  `json:"swap"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err == nil {
				h.mu.Lock()
				m := strings.ToLower(strings.TrimSpace(body.Mode))
				if m == "mirror" || m == "welcome" || m == "hdmi2" {
					h.cfg.DualDisplayMode = m
				}
				if body.Swap != nil {
					h.cfg.DualDisplaySwap = *body.Swap
				}
				h.saveConfigLocked()
				h.mu.Unlock()
				h.broadcastState()
			}
		}
		h.mu.RLock()
		dm := h.cfg.DualDisplayMode
		if dm == "" {
			dm = "mirror"
		}
		dsw := h.cfg.DualDisplaySwap
		h.mu.RUnlock()
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "mode": dm, "swap": dsw})

	case "/api/hdmi/edid":
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var body struct {
			Profile string `json:"profile"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, "bad json", http.StatusBadRequest)
			return
		}
		prof := strings.TrimSpace(body.Profile)
		if prof != "auto" && !isConcreteEDIDProfile(prof) {
			http.Error(w, "invalid edid profile", http.StatusBadRequest)
			return
		}
		h.mu.Lock()
		h.cfg.EDIDProfile = prof
		h.saveConfigLocked()
		desired := h.resolveDesiredEDIDLocked()
		avail := h.hdmi.Available
		curEDID := h.hdmi.EDID
		h.mu.Unlock()
		if avail && (prof != "auto" || curEDID != desired) {
			if err := h.applyEDIDProfile(r.Context(), desired); err != nil {
				http.Error(w, err.Error(), http.StatusBadGateway)
				return
			}
		}
		h.broadcastState()
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "edidMode": prof, "profile": desired})

	case "/api/hdmi/init":
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		req, err := http.NewRequestWithContext(r.Context(), http.MethodPost, h.hdmiURL+"/reinit", nil)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		resp, err := (&http.Client{Timeout: 4 * time.Second}).Do(req)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		resp.Body.Close()
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})

	default:
		http.NotFound(w, r)
	}
}

func (h *Hub) pollHDMILoop() {
	client := &http.Client{Timeout: 1200 * time.Millisecond}
	ticker := time.NewTicker(1500 * time.Millisecond)
	defer ticker.Stop()

	pollOnce := func() {
		var next HDMIStatus
		resp, err := client.Get(h.hdmiURL + "/status")
		if err == nil {
			if resp.StatusCode == http.StatusOK {
				_ = json.NewDecoder(resp.Body).Decode(&next)
			}
			resp.Body.Close()
		}

		var syncProfile string
		h.mu.Lock()
		prev := h.hdmi
		changed := next.Available != prev.Available ||
			next.Locked != prev.Locked ||
			next.Width != prev.Width ||
			next.Height != prev.Height ||
			next.AudioPresent != prev.AudioPresent ||
			next.AudioRate != prev.AudioRate ||
			next.EDID != prev.EDID ||
			math.Abs(next.FPS-prev.FPS) >= 1.0
		h.hdmi = next
		desired := h.resolveDesiredEDIDLocked()
		if next.Available && next.EDID != "" && next.EDID != desired && time.Since(h.lastEDIDSync) > 5*time.Second {
			syncProfile = desired
		}
		h.mu.Unlock()
		if syncProfile != "" {
			if err := h.applyEDIDProfile(context.Background(), syncProfile); err != nil {
				log.Printf("HDMI EDID sync (%s) error: %v", syncProfile, err)
			}
		}
		if changed {
			h.broadcastState()
		}
	}

	pollOnce()
	for range ticker.C {
		pollOnce()
	}
}

func (h *Hub) handleHDMIStream(w http.ResponseWriter, r *http.Request) {
	streamClient := &http.Client{
		Transport: &http.Transport{
			DialContext: (&net.Dialer{Timeout: 2 * time.Second}).DialContext,
		},
	}
	req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, h.hdmiURL+"/stream.mjpg", nil)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	resp, err := streamClient.Do(req)
	if err != nil {
		http.Error(w, "HDMI daemon unavailable", http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()

	ct := resp.Header.Get("Content-Type")
	if ct == "" {
		ct = "multipart/x-mixed-replace; boundary=frame"
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(resp.StatusCode)

	flusher, _ := w.(http.Flusher)
	if flusher != nil {
		flusher.Flush()
	}

	buf := make([]byte, 32*1024)
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if _, werr := w.Write(buf[:n]); werr != nil {
				return
			}
			if flusher != nil {
				flusher.Flush()
			}
		}
		if rerr != nil {
			if rerr != io.EOF {
				return
			}
			return
		}
	}
}

func openpodDataDir() string {
	if _, err := os.Stat("/system/build.prop"); err == nil {
		return "/data/local/tmp/openpod-data"
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" || home == "/" {
		return "/tmp/openpod-data"
	}
	return filepath.Join(home, ".openpod")
}

func certHasIP(cert tls.Certificate, target net.IP) bool {
	if target == nil || len(cert.Certificate) == 0 {
		return false
	}
	leaf, err := x509.ParseCertificate(cert.Certificate[0])
	if err != nil {
		return false
	}
	for _, ip := range leaf.IPAddresses {
		if ip.Equal(target) {
			return true
		}
	}
	return false
}

func (h *Hub) getTLSCert(_ *tls.ClientHelloInfo) (*tls.Certificate, error) {
	h.certMu.RLock()
	defer h.certMu.RUnlock()
	if h.tlsCert == nil {
		return nil, fmt.Errorf("tls certificate not ready")
	}
	return h.tlsCert, nil
}

func ensureSelfSignedCert(lanIP, dir string) (tls.Certificate, error) {
	if dir == "" {
		dir = openpodDataDir()
	}
	_ = os.MkdirAll(dir, 0700)
	certPath := filepath.Join(dir, "cert.pem")
	keyPath := filepath.Join(dir, "key.pem")
	targetIP := net.ParseIP(lanIP)

	if cert, err := tls.LoadX509KeyPair(certPath, keyPath); err == nil {
		if targetIP == nil || certHasIP(cert, targetIP) {
			return cert, nil
		}
	}

	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, err
	}
	host, _ := os.Hostname()
	ips := []net.IP{net.ParseIP("127.0.0.1")}
	if targetIP != nil && !targetIP.IsLoopback() {
		ips = append(ips, targetIP)
	}
	tmpl := x509.Certificate{
		SerialNumber: big.NewInt(time.Now().UnixNano()),
		Subject:      pkix.Name{CommonName: "OpenPod Local"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(3650 * 24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:     []string{"localhost", host, host + ".local", "openpod.local"},
		IPAddresses:  ips,
	}
	der, err := x509.CreateCertificate(rand.Reader, &tmpl, &tmpl, &priv.PublicKey, priv)
	if err != nil {
		return tls.Certificate{}, err
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyDER, err := x509.MarshalECPrivateKey(priv)
	if err != nil {
		return tls.Certificate{}, err
	}
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})

	_ = os.WriteFile(certPath, certPEM, 0644)
	_ = os.WriteFile(keyPath, keyPEM, 0600)
	return tls.X509KeyPair(certPEM, keyPEM)
}

func main() {
	httpAddr := flag.String("http", ":8080", "HTTP listen address (kiosk + REST API)")
	tlsAddr := flag.String("https", ":8443", "HTTPS listen address (LAN WebRTC clients)")
	room := flag.String("room", "Conference Room A", "Display room name")
	signage := flag.String("signage", "", "Optional HTML5 digital signage URL when idle")
	signageSec := flag.Int("signage-idle", 0, "Seconds idle before showing digital signage (0 = off)")
	calURL := flag.String("calendar", "", "Optional ICS/CalDAV room calendar URL")
	mqttBroker := flag.String("mqtt", "", "Optional Home Assistant MQTT broker host:port")
	dataDirFlag := flag.String("data-dir", "", "Optional writable data directory for config and TLS certs")
	flag.Parse()

	lanIP := detectLANIP()
	host, _ := os.Hostname()
	dataDir := *dataDirFlag
	if dataDir == "" {
		dataDir = openpodDataDir()
	}
	cfgPath := filepath.Join(dataDir, "config.json")

	hdmiDaemon := os.Getenv("OPENPOD_HDMI_DAEMON")
	if hdmiDaemon == "" {
		hdmiDaemon = "http://127.0.0.1:8085"
	}

	hub := &Hub{
		pin: randomPIN(),
		cfg: Config{
			RoomName:       *room,
			SignageURL:     *signage,
			SignageIdleSec: *signageSec,
			CalendarURL:    *calURL,
			HDMIMode:        "auto",
			EDIDProfile:     "auto",
			DualDisplayMode: "mirror",
			MQTTBroker:      *mqttBroker,
		},
		cfgPath: cfgPath,
		dataDir: dataDir,
		peers:   make(map[string]*Peer),
		lanIP:   lanIP,
		host:    host,
		osLabel: detectOSLabel(),
		httpAdr: *httpAddr,
		tlsAdr:  *tlsAddr,
		hdmiURL: strings.TrimRight(hdmiDaemon, "/"),
	}
	hub.loadConfig()
	if initCert, err := ensureSelfSignedCert(lanIP, dataDir); err == nil {
		hub.certMu.Lock()
		hub.tlsCert = &initCert
		hub.certMu.Unlock()
	} else {
		log.Printf("Initial TLS cert error: %v", err)
	}
	hub.cal = NewCalendarManager(hub.cfg.CalendarURL)
	if hub.cfg.MQTTBroker != "" {
		hub.mqtt = NewMQTTBridge(hub.cfg.MQTTBroker, hub.cfg.MQTTUser, hub.cfg.MQTTPass, host, hub.cfg.RoomName)
	}

	hub.cal.StartLoop(hub.broadcastState)
	go hub.pollHDMILoop()

	subFS, err := fs.Sub(webFS, "web")
	if err != nil {
		log.Fatal(err)
	}
	fileSrv := http.FileServer(http.FS(subFS))

	mux := http.NewServeMux()
	mux.HandleFunc("/ws", hub.handleWS)
	mux.HandleFunc("/api/", hub.handleAPI)
	mux.HandleFunc("/stream/hdmi.mjpg", hub.handleHDMIStream)
	mux.Handle("/", fileSrv)

	log.Printf("OpenPod (%s) starting on http://%s%s and https://%s%s", hub.osLabel, lanIP, *httpAddr, lanIP, *tlsAddr)
	log.Printf("Screen Key: %s | Room: %s", hub.pin, hub.cfg.RoomName)

	go func() {
		srv := &http.Server{
			Addr:      *tlsAddr,
			Handler:   mux,
			TLSConfig: &tls.Config{GetCertificate: hub.getTLSCert},
		}
		if err := srv.ListenAndServeTLS("", ""); err != nil {
			log.Printf("HTTPS server error: %v", err)
		}
	}()

	httpMux := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/join" || r.URL.Path == "/join.html" {
			hub.mu.RLock()
			target := fmt.Sprintf("https://%s%s/join.html", hub.lanIP, *tlsAddr)
			hub.mu.RUnlock()
			if r.URL.RawQuery != "" {
				target += "?" + r.URL.RawQuery
			}
			http.Redirect(w, r, target, http.StatusFound)
			return
		}
		mux.ServeHTTP(w, r)
	})

	if err := http.ListenAndServe(*httpAddr, httpMux); err != nil {
		log.Fatal(err)
	}
}
