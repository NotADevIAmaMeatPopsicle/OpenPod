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
	"io/fs"
	"log"
	"math/big"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"time"
)

//go:embed web/*
var webFS embed.FS

type Config struct {
	RoomName          string `json:"roomName"`
	SignageURL        string `json:"signageUrl"`
	SignageIdleSec    int    `json:"signageIdleSec"`
	CalendarURL       string `json:"calendarUrl"`
	ModerationEnabled bool   `json:"moderationEnabled"`
	Locked            bool   `json:"locked"`
	HDMIMode          string `json:"hdmiMode"`
	EDIDProfile       string `json:"edidProfile"`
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

type Hub struct {
	mu      sync.RWMutex
	pin     string
	cfg     Config
	cfgPath string
	peers   map[string]*Peer
	hdmi    *HDMIManager
	cal     *CalendarManager
	proto   *ProtocolManager
	byom    *BYOMManager
	ap      *APManager
	mqtt    *MQTTBridge
	lanIP   string
	host    string
	osLabel string
	httpAdr string
	tlsAdr  string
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

func detectOSLabel() string {
	if _, err := os.Stat("/system/build.prop"); err == nil {
		return "Android 15 (SP8096)"
	}
	return "Linux 6.12 (" + runtime.GOARCH + ")"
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

func (h *Hub) statePayloadLocked() map[string]any {
	clients := make([]*Peer, 0)
	for _, p := range h.peers {
		if p.Role == "client" {
			clients = append(clients, p)
		}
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
		"hdmi":      h.hdmi.Status(),
		"calendar":  h.cal.Events(),
		"protocols": h.proto.Status(),
		"byom":      h.byom.Status(),
		"ap":        h.ap.Status(),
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
	if role != "display" {
		role = "client"
	}
	name := r.URL.Query().Get("name")
	if name == "" {
		if role == "display" {
			name = "Pod Display"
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
		Approved: role == "display" || !h.cfg.ModerationEnabled,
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
	if role == "client" {
		go func() { _ = cecPowerOn() }()
	}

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
			h.sendToDisplays(msg)
			h.broadcastState()

		case "answer", "ice":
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
		u := fmt.Sprintf("https://%s%s/join.html", h.lanIP, h.tlsAdr)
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

	case "/api/hdmi/mode":
		mode := r.URL.Query().Get("mode")
		h.hdmi.SetMode(mode)
		h.mu.Lock()
		h.cfg.HDMIMode = h.hdmi.Status().Mode
		h.saveConfigLocked()
		h.mu.Unlock()
		h.broadcastState()
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "hdmi": h.hdmi.Status()})

	case "/api/hdmi/audio":
		muted := r.URL.Query().Get("mute") == "1" || r.URL.Query().Get("mute") == "true"
		h.hdmi.SetAudioMuted(muted)
		h.broadcastState()
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "hdmi": h.hdmi.Status()})

	case "/api/hdmi/edid":
		prof := r.URL.Query().Get("profile")
		err := h.hdmi.SetEDIDProfile(prof)
		h.mu.Lock()
		h.cfg.EDIDProfile = h.hdmi.Status().EDID
		h.saveConfigLocked()
		h.mu.Unlock()
		h.broadcastState()
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": err == nil, "hdmi": h.hdmi.Status()})

	case "/api/hdmi/init":
		go h.hdmi.InitPipeline()
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})

	case "/api/cec/on":
		err := cecPowerOn()
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": err == nil})

	case "/api/cec/off":
		err := cecStandby()
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": err == nil})

	case "/api/airplay/start":
		h.mu.RLock()
		rn := h.cfg.RoomName
		h.mu.RUnlock()
		err := h.proto.StartAirPlay(rn)
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": err == nil, "protocols": h.proto.Status()})

	case "/api/airplay/stop":
		h.proto.StopAirPlay()
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "protocols": h.proto.Status()})

	case "/api/display/mode":
		err := h.proto.SetDisplayMode(r.URL.Query().Get("mode"))
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": err == nil, "protocols": h.proto.Status()})

	case "/api/audio/sink":
		err := h.proto.SetAudioSink(r.URL.Query().Get("sink"))
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": err == nil, "protocols": h.proto.Status()})

	case "/api/byom/status":
		h.byom.RefreshDevices()
		_ = json.NewEncoder(w).Encode(h.byom.Status())

	case "/api/byom/start":
		err := h.byom.Start(r.URL.Query().Get("host"), r.URL.Query().Get("busid"))
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": err == nil, "byom": h.byom.Status()})

	case "/api/byom/stop":
		h.byom.Stop()
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "byom": h.byom.Status()})

	case "/api/network/ap":
		act := r.URL.Query().Get("action")
		var err error
		if act == "start" {
			err = h.ap.Start(r.URL.Query().Get("ssid"), r.URL.Query().Get("pass"))
		} else if act == "stop" {
			err = h.ap.Stop()
		}
		h.broadcastState()
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": err == nil, "ap": h.ap.Status()})

	case "/api/reboot":
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})
		go func() {
			time.Sleep(500 * time.Millisecond)
			_ = exec.Command("sudo", "reboot").Run()
		}()

	case "/api/config":
		if r.Method == http.MethodPost {
			var next Config
			if err := json.NewDecoder(r.Body).Decode(&next); err == nil {
				var calChanged bool
				var newCal, newHdmiMode string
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
					newHdmiMode = next.HDMIMode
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
				if newHdmiMode != "" {
					h.hdmi.SetMode(newHdmiMode)
				}
				h.broadcastState()
			}
		}
		h.mu.RLock()
		cfg := h.cfg
		h.mu.RUnlock()
		_ = json.NewEncoder(w).Encode(cfg)

	default:
		http.NotFound(w, r)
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

func ensureSelfSignedCert(lanIP string) (tls.Certificate, error) {
	dir := openpodDataDir()
	_ = os.MkdirAll(dir, 0700)
	certPath := filepath.Join(dir, "cert.pem")
	keyPath := filepath.Join(dir, "key.pem")

	if cert, err := tls.LoadX509KeyPair(certPath, keyPath); err == nil {
		return cert, nil
	}

	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, err
	}
	host, _ := os.Hostname()
	tmpl := x509.Certificate{
		SerialNumber: big.NewInt(time.Now().UnixNano()),
		Subject:      pkix.Name{CommonName: "OpenPod Local"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(3650 * 24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:     []string{"localhost", host, host + ".local", "openpod.local"},
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1"), net.ParseIP(lanIP)},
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
	flag.Parse()

	lanIP := detectLANIP()
	host, _ := os.Hostname()
	cfgPath := filepath.Join(openpodDataDir(), "config.json")

	hub := &Hub{
		pin: randomPIN(),
		cfg: Config{
			RoomName:       *room,
			SignageURL:     *signage,
			SignageIdleSec: *signageSec,
			CalendarURL:    *calURL,
			HDMIMode:       "persistent",
			EDIDProfile:    "1080p60-audio",
			MQTTBroker:     *mqttBroker,
		},
		cfgPath: cfgPath,
		peers:   make(map[string]*Peer),
		lanIP:   lanIP,
		host:    host,
		osLabel: detectOSLabel(),
		httpAdr: *httpAddr,
		tlsAdr:  *tlsAddr,
	}
	hub.loadConfig()
	hub.cal = NewCalendarManager(hub.cfg.CalendarURL)
	hub.proto = NewProtocolManager(hub.broadcastState)
	hub.byom = NewBYOMManager(hub.broadcastState)
	hub.ap = NewAPManager()
	if hub.cfg.MQTTBroker != "" {
		hub.mqtt = NewMQTTBridge(hub.cfg.MQTTBroker, hub.cfg.MQTTUser, hub.cfg.MQTTPass, host, hub.cfg.RoomName)
	}
	hub.hdmi = NewHDMIManager(func(st HDMIStatus) {
		go hub.broadcastState()
		if st.Locked {
			go func() { _ = cecPowerOn() }()
		}
	})
	hub.hdmi.SetMode(hub.cfg.HDMIMode)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	hub.hdmi.StartPoller(ctx)
	hub.cal.StartLoop(hub.broadcastState)

	subFS, err := fs.Sub(webFS, "web")
	if err != nil {
		log.Fatal(err)
	}
	fileSrv := http.FileServer(http.FS(subFS))

	mux := http.NewServeMux()
	mux.HandleFunc("/ws", hub.handleWS)
	mux.HandleFunc("/api/", hub.handleAPI)
	mux.HandleFunc("/stream/hdmi.mjpg", hub.hdmi.ServeMJPEG)
	mux.Handle("/", fileSrv)

	log.Printf("OpenPod (%s) starting on http://%s%s and https://%s%s", hub.osLabel, lanIP, *httpAddr, lanIP, *tlsAddr)
	log.Printf("Screen Key: %s | Room: %s", hub.pin, hub.cfg.RoomName)

	go func() {
		cert, err := ensureSelfSignedCert(lanIP)
		if err != nil {
			log.Printf("TLS cert error: %v", err)
			return
		}
		srv := &http.Server{
			Addr:      *tlsAddr,
			Handler:   mux,
			TLSConfig: &tls.Config{Certificates: []tls.Certificate{cert}},
		}
		if err := srv.ListenAndServeTLS("", ""); err != nil {
			log.Printf("HTTPS server error: %v", err)
		}
	}()

	if err := http.ListenAndServe(*httpAddr, mux); err != nil {
		log.Fatal(err)
	}
}
