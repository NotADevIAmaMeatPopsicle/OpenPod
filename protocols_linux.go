package main

import (
	"os/exec"
	"strings"
	"sync"
)

type ProtocolsStatus struct {
	AirPlayInstalled  bool   `json:"airplayInstalled"`
	AirPlayRunning    bool   `json:"airplayRunning"`
	MiracastSupported bool   `json:"miracastSupported"`
	DisplayMode       string `json:"displayMode"` // "single", "mirror", "extend"
	AudioSink         string `json:"audioSink"`   // "hdmi1", "hdmi2", "jack"
}

type ProtocolManager struct {
	mu      sync.RWMutex
	status  ProtocolsStatus
	airCmd  *exec.Cmd
	onState func()
}

func NewProtocolManager(onState func()) *ProtocolManager {
	pm := &ProtocolManager{
		status: ProtocolsStatus{
			DisplayMode: "extend",
			AudioSink:   "hdmi1",
		},
		onState: onState,
	}
	if _, err := exec.LookPath("uxplay"); err == nil {
		pm.status.AirPlayInstalled = true
	}
	if out, err := exec.Command("iw", "list").CombinedOutput(); err == nil {
		if strings.Contains(string(out), "P2P-client") || strings.Contains(string(out), "P2P-GO") {
			pm.status.MiracastSupported = true
		}
	}
	return pm
}

func (p *ProtocolManager) Status() ProtocolsStatus {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.status
}

func (p *ProtocolManager) StartAirPlay(roomName string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.status.AirPlayInstalled {
		return exec.ErrNotFound
	}
	if p.airCmd != nil {
		return nil
	}
	if roomName == "" {
		roomName = "OpenPod"
	}
	cmd := exec.Command("uxplay", "-n", roomName, "-nh", "-vs", "autovideosink")
	cmd.Env = append(cmd.Environ(), "DISPLAY=:0")
	if err := cmd.Start(); err != nil {
		return err
	}
	p.airCmd = cmd
	p.status.AirPlayRunning = true
	if p.onState != nil {
		go p.onState()
	}
	go func(c *exec.Cmd) {
		_ = c.Wait()
		p.mu.Lock()
		if p.airCmd == c {
			p.airCmd = nil
			p.status.AirPlayRunning = false
		}
		p.mu.Unlock()
		if p.onState != nil {
			p.onState()
		}
	}(cmd)
	return nil
}

func (p *ProtocolManager) StopAirPlay() {
	p.mu.Lock()
	if p.airCmd != nil && p.airCmd.Process != nil {
		_ = p.airCmd.Process.Kill()
		p.airCmd = nil
		p.status.AirPlayRunning = false
	}
	p.mu.Unlock()
	if p.onState != nil {
		p.onState()
	}
}

func (p *ProtocolManager) SetDisplayMode(mode string) error {
	var args []string
	switch mode {
	case "single":
		args = []string{"--output", "HDMI-1", "--auto", "--output", "HDMI-2", "--off"}
	case "mirror":
		args = []string{"--output", "HDMI-1", "--mode", "1920x1080", "--output", "HDMI-2", "--mode", "1920x1080", "--same-as", "HDMI-1"}
	case "extend":
		args = []string{"--output", "HDMI-1", "--auto", "--output", "HDMI-2", "--mode", "1920x1080", "--right-of", "HDMI-1"}
	default:
		return nil
	}
	cmd := exec.Command("xrandr", args...)
	cmd.Env = append(cmd.Environ(), "DISPLAY=:0")
	err := cmd.Run()
	p.mu.Lock()
	p.status.DisplayMode = mode
	p.mu.Unlock()
	if p.onState != nil {
		p.onState()
	}
	return err
}

func (p *ProtocolManager) SetAudioSink(sink string) error {
	switch sink {
	case "hdmi1":
		_ = exec.Command("amixer", "-c", "0", "cset", "name=HDMI Mixer MultiMedia1", "1").Run()
		_ = exec.Command("amixer", "-c", "0", "cset", "name=SEC_MI2S_RX Audio Mixer MultiMedia1", "0").Run()
	case "hdmi2":
		_ = exec.Command("amixer", "-c", "0", "cset", "name=HDMI Mixer MultiMedia1", "0").Run()
		_ = exec.Command("amixer", "-c", "0", "cset", "name=SEC_MI2S_RX Audio Mixer MultiMedia1", "1").Run()
	case "jack":
		_ = exec.Command("amixer", "-c", "0", "cset", "name=SLIMBUS_6_RX Audio Mixer MultiMedia1", "1").Run()
	default:
		return nil
	}
	p.mu.Lock()
	p.status.AudioSink = sink
	p.mu.Unlock()
	if p.onState != nil {
		p.onState()
	}
	return nil
}
