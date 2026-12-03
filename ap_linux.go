package main

import (
	"os/exec"
	"strings"
	"sync"
)

type APStatus struct {
	Available bool   `json:"available"`
	Active    bool   `json:"active"`
	SSID      string `json:"ssid"`
	Interface string `json:"interface"`
}

type APManager struct {
	mu     sync.RWMutex
	status APStatus
}

func NewAPManager() *APManager {
	a := &APManager{status: APStatus{Interface: "wlp1s0"}}
	if _, err := exec.LookPath("nmcli"); err == nil {
		a.status.Available = true
	} else if _, err := exec.LookPath("hostapd"); err == nil {
		a.status.Available = true
	}
	return a
}

func (a *APManager) Status() APStatus {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.status
}

func (a *APManager) Start(ssid, password string) error {
	if ssid == "" {
		ssid = "OpenPod-Guest"
	}
	if len(password) < 8 {
		password = "openpod1234"
	}
	var err error
	if _, e := exec.LookPath("nmcli"); e == nil {
		err = exec.Command("sudo", "nmcli", "dev", "wifi", "hotspot", "ifname", a.status.Interface, "ssid", ssid, "password", password).Run()
	} else {
		err = exec.ErrNotFound
	}
	if err == nil {
		a.mu.Lock()
		a.status.Active = true
		a.status.SSID = ssid
		a.mu.Unlock()
	}
	return err
}

func (a *APManager) Stop() error {
	if _, e := exec.LookPath("nmcli"); e == nil {
		out, _ := exec.Command("nmcli", "-t", "-f", "NAME,TYPE", "con", "show", "--active").CombinedOutput()
		for _, line := range strings.Split(string(out), "\n") {
			if strings.Contains(line, "Hotspot") {
				name := strings.Split(line, ":")[0]
				_ = exec.Command("sudo", "nmcli", "con", "down", name).Run()
			}
		}
	}
	a.mu.Lock()
	a.status.Active = false
	a.mu.Unlock()
	return nil
}
