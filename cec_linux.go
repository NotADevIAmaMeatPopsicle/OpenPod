package main

import (
	"os/exec"
)

func cecPowerOn() error {
	if _, err := exec.LookPath("cec-ctl"); err != nil {
		return err
	}
	_ = exec.Command("cec-ctl", "-d", "/dev/cec0", "--playback").Run()
	return exec.Command("cec-ctl", "-d", "/dev/cec0", "--to", "0", "--image-view-on").Run()
}

func cecStandby() error {
	if _, err := exec.LookPath("cec-ctl"); err != nil {
		return err
	}
	return exec.Command("cec-ctl", "-d", "/dev/cec0", "--to", "0", "--standby").Run()
}
