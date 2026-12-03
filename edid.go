package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

// BuildEDID128 creates a valid 128-byte EDID 1.3 block for 1080p60, 720p60, or VGA 640x480
// and appends a standard 128-byte CEA-861 block with 48 kHz 2-ch LPCM audio support.
func BuildEDID256(profile string) []byte {
	b := make([]byte, 256)
	// Header
	copy(b[0:8], []byte{0x00, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0x00})
	// Manufacturer "OPD", Product 0x8096, Year 2026
	b[8], b[9] = 0x3e, 0x04
	b[10], b[11] = 0x96, 0x80
	b[16], b[17] = 1, 36
	b[18], b[19] = 1, 3 // EDID 1.3
	b[20] = 0x80        // Digital input
	b[21], b[22] = 60, 34
	b[23] = 120 // Gamma 2.2
	b[24] = 0x0a
	// Established timings (640x480@60)
	b[35] = 0x20

	// Detailed Timing Descriptor 1 at offset 54
	switch profile {
	case "720p60-audio":
		// 1280x720@60 (74.25 MHz)
		copy(b[54:72], []byte{
			0x01, 0x1d, 0x00, 0x72, 0x51, 0xd0, 0x1e, 0x20,
			0x6e, 0x28, 0x55, 0x00, 0x58, 0x54, 0x21, 0x00, 0x00, 0x1e,
		})
	case "vga-640x480":
		// 640x480@60 (25.175 MHz)
		copy(b[54:72], []byte{
			0xd6, 0x09, 0x80, 0xa0, 0x20, 0xe0, 0x2d, 0x10,
			0x10, 0x60, 0xa2, 0x00, 0x58, 0x54, 0x21, 0x00, 0x00, 0x18,
		})
	default:
		// 1920x1080@60 (148.5 MHz)
		copy(b[54:72], []byte{
			0x02, 0x3a, 0x80, 0x18, 0x71, 0x38, 0x2d, 0x40,
			0x58, 0x2c, 0x45, 0x00, 0x58, 0x54, 0x21, 0x00, 0x00, 0x1e,
		})
	}
	// Monitor Name Descriptor "OpenPod HDMI"
	copy(b[72:90], []byte{0x00, 0x00, 0x00, 0xfc, 0x00, 'O', 'p', 'e', 'n', 'P', 'o', 'd', ' ', 'H', 'D', 'M', 'I', 0x0a})
	b[126] = 1 // 1 CEA-861 extension block

	// Checksum block 0
	var sum byte
	for i := 0; i < 127; i++ {
		sum += b[i]
	}
	b[127] = byte(256 - int(sum))

	// Block 1: CEA-861 rev 3 with Basic Audio + 2ch 48kHz LPCM + HDMI VSDB
	c := b[128:256]
	c[0] = 0x02 // CEA tag
	c[1] = 0x03 // Rev 3
	c[2] = 18   // DTD offset
	c[3] = 0x41 // Basic Audio + 1 native DTD
	// Video Data Block (VIC 16 = 1080p60, VIC 4 = 720p60, VIC 1 = 640x480)
	c[4] = 0x43
	c[5], c[6], c[7] = 0x90, 0x04, 0x01
	// Audio Data Block (LPCM 2ch, 48/44.1/32 kHz, 16/20/24-bit)
	c[8] = 0x23
	c[9], c[10], c[11] = 0x09, 0x07, 0x07
	// HDMI Licensing LLC VSDB (00-0C-03, PA 1.0.0.0)
	c[12] = 0x65
	c[13], c[14], c[15], c[16], c[17] = 0x03, 0x0c, 0x00, 0x10, 0x00

	var sum2 byte
	for i := 0; i < 127; i++ {
		sum2 += c[i]
	}
	c[127] = byte(256 - int(sum2))
	return b
}

func (h *HDMIManager) SetEDIDProfile(profile string) error {
	if profile != "1080p60-audio" && profile != "720p60-audio" && profile != "vga-640x480" {
		profile = "1080p60-audio"
	}
	h.mu.Lock()
	h.status.EDID = profile
	sub := h.subdev
	h.mu.Unlock()

	if sub == "" {
		return nil
	}
	edidPath := filepath.Join(os.TempDir(), "openpod-edid-"+profile+".bin")
	if profile == "1080p60-audio" {
		if _, err := os.Stat("/usr/local/share/sp8096-audio-test-edid.bin"); err == nil {
			edidPath = "/usr/local/share/sp8096-audio-test-edid.bin"
		} else {
			_ = os.WriteFile(edidPath, BuildEDID256(profile), 0644)
		}
	} else {
		_ = os.WriteFile(edidPath, BuildEDID256(profile), 0644)
	}
	if err := exec.Command("v4l2-ctl", "-d", sub, "--set-edid=file="+edidPath).Run(); err != nil {
		return err
	}
	time.Sleep(400 * time.Millisecond)
	_ = exec.Command("v4l2-ctl", "-d", sub, "--set-dv-bt-timings=query").Run()
	h.pollOnce()
	return nil
}
