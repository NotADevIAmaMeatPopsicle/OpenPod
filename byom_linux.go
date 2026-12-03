package main

import (
	"os/exec"
	"regexp"
	"strings"
	"sync"
)

type USBDevice struct {
	BusID string `json:"busId"`
	Name  string `json:"name"`
	Bound bool   `json:"bound"`
}

type BYOMStatus struct {
	Available bool        `json:"available"`
	Active    bool        `json:"active"`
	HostName  string      `json:"hostName"`
	Devices   []USBDevice `json:"devices"`
}

type BYOMManager struct {
	mu      sync.RWMutex
	status  BYOMStatus
	daemon  *exec.Cmd
	onState func()
}

func NewBYOMManager(onState func()) *BYOMManager {
	b := &BYOMManager{onState: onState}
	if _, err := exec.LookPath("usbip"); err == nil {
		b.status.Available = true
	}
	b.RefreshDevices()
	return b
}

var reBusID = regexp.MustCompile(`busid\s+([0-9a-zA-Z\-\.]+)\s+\(([^)]+)\)`)

func (b *BYOMManager) RefreshDevices() {
	var devs []USBDevice
	if out, err := exec.Command("usbip", "list", "-l").CombinedOutput(); err == nil {
		lines := strings.Split(string(out), "\n")
		for i, l := range lines {
			if m := reBusID.FindStringSubmatch(l); len(m) == 3 {
				name := m[2]
				if i+1 < len(lines) && strings.Contains(lines[i+1], ":") {
					name = strings.TrimSpace(lines[i+1])
				}
				devs = append(devs, USBDevice{BusID: m[1], Name: name})
			}
		}
	}
	b.mu.Lock()
	b.status.Devices = devs
	b.mu.Unlock()
}

func (b *BYOMManager) Status() BYOMStatus {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.status
}

func (b *BYOMManager) Start(hostName string, busID string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if hostName == "" {
		hostName = "Host Laptop"
	}
	_ = exec.Command("sudo", "modprobe", "usbip-host").Run()
	if b.daemon == nil {
		if _, err := exec.LookPath("usbipd"); err == nil {
			cmd := exec.Command("sudo", "usbipd", "-D")
			_ = cmd.Run()
		}
	}
	if busID != "" {
		_ = exec.Command("sudo", "usbip", "bind", "-b", busID).Run()
		for i := range b.status.Devices {
			if b.status.Devices[i].BusID == busID {
				b.status.Devices[i].Bound = true
			}
		}
	}
	b.status.Active = true
	b.status.HostName = hostName
	if b.onState != nil {
		go b.onState()
	}
	return nil
}

func (b *BYOMManager) Stop() {
	b.mu.Lock()
	for i := range b.status.Devices {
		if b.status.Devices[i].Bound {
			_ = exec.Command("sudo", "usbip", "unbind", "-b", b.status.Devices[i].BusID).Run()
			b.status.Devices[i].Bound = false
		}
	}
	b.status.Active = false
	b.status.HostName = ""
	b.mu.Unlock()
	if b.onState != nil {
		b.onState()
	}
}
