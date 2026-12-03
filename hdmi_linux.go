package main

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"
)

type HDMIStatus struct {
	Available    bool   `json:"available"`
	Locked       bool   `json:"locked"`
	Width        int    `json:"width"`
	Height       int    `json:"height"`
	FPS          int    `json:"fps"`
	AudioPresent bool   `json:"audioPresent"`
	AudioRate    int    `json:"audioRate"`
	AudioMuted   bool   `json:"audioMuted"`
	Streaming    bool   `json:"streaming"`
	Mode         string `json:"mode"` // "standard" or "persistent"
	EDID         string `json:"edid"`
}

type HDMIManager struct {
	mu           sync.RWMutex
	status       HDMIStatus
	subdev       string
	viewers      map[chan []byte]struct{}
	streamCancel context.CancelFunc
	audioCmd     *exec.Cmd
	onChange     func(HDMIStatus)
}

func findTC358840Subdev() string {
	entries, err := os.ReadDir("/sys/class/video4linux")
	if err != nil {
		return ""
	}
	for _, e := range entries {
		if !strings.HasPrefix(e.Name(), "v4l-subdev") {
			continue
		}
		b, err := os.ReadFile("/sys/class/video4linux/" + e.Name() + "/name")
		if err == nil && strings.Contains(strings.ToLower(string(b)), "tc358840") {
			return "/dev/" + e.Name()
		}
	}
	return ""
}

func NewHDMIManager(onChange func(HDMIStatus)) *HDMIManager {
	sub := findTC358840Subdev()
	h := &HDMIManager{
		status: HDMIStatus{
			Mode:       "persistent",
			EDID:       "1080p60-audio",
			AudioMuted: true,
		},
		subdev:   sub,
		viewers:  make(map[chan []byte]struct{}),
		onChange: onChange,
	}
	if _, err := os.Stat("/dev/video0"); err == nil && sub != "" {
		h.status.Available = true
	}
	return h
}

func (h *HDMIManager) Status() HDMIStatus {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.status
}

func (h *HDMIManager) SetMode(mode string) {
	if mode != "standard" && mode != "persistent" {
		return
	}
	h.mu.Lock()
	h.status.Mode = mode
	st := h.status
	h.mu.Unlock()
	if h.onChange != nil {
		h.onChange(st)
	}
}

func (h *HDMIManager) SetAudioMuted(muted bool) {
	h.mu.Lock()
	h.status.AudioMuted = muted
	if muted {
		h.stopAudioLocked()
	} else if h.status.Locked && h.status.AudioPresent {
		h.startAudioLocked()
	}
	st := h.status
	h.mu.Unlock()
	if h.onChange != nil {
		h.onChange(st)
	}
}

func (h *HDMIManager) startAudioLocked() {
	if h.audioCmd != nil {
		return
	}
	_ = exec.Command("amixer", "-c", "0", "cset", "name=MultiMedia3 Mixer QUAT_MI2S_TX", "1").Run()
	cmd := exec.Command("sh", "-c", "arecord -D hw:0,2 -f S16_LE -r 48000 -c 2 -B 40000 2>/dev/null | aplay -D default -f S16_LE -r 48000 -c 2 -B 40000 2>/dev/null")
	if err := cmd.Start(); err == nil {
		h.audioCmd = cmd
		go func(c *exec.Cmd) {
			_ = c.Wait()
			h.mu.Lock()
			if h.audioCmd == c {
				h.audioCmd = nil
			}
			h.mu.Unlock()
		}(cmd)
	}
}

func (h *HDMIManager) stopAudioLocked() {
	if h.audioCmd != nil && h.audioCmd.Process != nil {
		_ = h.audioCmd.Process.Kill()
		h.audioCmd = nil
	}
}

func (h *HDMIManager) InitPipeline() {
	if !h.status.Available {
		return
	}
	// Ensure EDID and CAMSS media graph are configured cleanly
	edidPath := "/usr/local/share/sp8096-audio-test-edid.bin"
	if _, err := os.Stat(edidPath); err == nil && h.subdev != "" {
		_ = exec.Command("v4l2-ctl", "-d", h.subdev, "--set-edid=file="+edidPath).Run()
		time.Sleep(500 * time.Millisecond)
		_ = exec.Command("v4l2-ctl", "-d", h.subdev, "--set-dv-bt-timings=query").Run()
	}
	cmds := [][]string{
		{"media-ctl", "-d", "/dev/media0", "-r"},
		{"media-ctl", "-d", "/dev/media0", "-l", `"tc358840 4-000f":0->"msm_csiphy0":0[1]`},
		{"media-ctl", "-d", "/dev/media0", "-l", `"msm_csiphy0":1->"msm_csid0":0[1]`},
		{"media-ctl", "-d", "/dev/media0", "-l", `"msm_csid0":1->"msm_ispif0":0[1]`},
		{"media-ctl", "-d", "/dev/media0", "-l", `"msm_ispif0":1->"msm_vfe0_rdi0":0[1]`},
		{"media-ctl", "-d", "/dev/media0", "-l", `"msm_vfe0_rdi0":1->"msm_vfe0_video0":0[1]`},
		{"media-ctl", "-d", "/dev/media0", "-V", `"tc358840 4-000f":0[fmt:UYVY8_2X8/1920x1080 field:none]`},
		{"media-ctl", "-d", "/dev/media0", "-V", `"msm_csiphy0":0[fmt:UYVY8_2X8/1920x1080 field:none]`},
		{"media-ctl", "-d", "/dev/media0", "-V", `"msm_csid0":0[fmt:UYVY8_2X8/1920x1080 field:none]`},
		{"media-ctl", "-d", "/dev/media0", "-V", `"msm_ispif0":0[fmt:UYVY8_2X8/1920x1080 field:none]`},
		{"media-ctl", "-d", "/dev/media0", "-V", `"msm_vfe0_rdi0":0[fmt:UYVY8_2X8/1920x1080 field:none]`},
		{"v4l2-ctl", "-d", "/dev/video0", "--set-fmt-video=width=1920,height=1080,pixelformat=UYVY"},
	}
	for _, c := range cmds {
		_ = exec.Command(c[0], c[1:]...).Run()
	}
}

var (
	reSignal  = regexp.MustCompile(`Signal detected:\s*(yes|no)`)
	reTimings = regexp.MustCompile(`Active width:\s*(\d+)[\s\S]*?Active height:\s*(\d+)`)
	reAudio   = regexp.MustCompile(`Audio present:\s*(yes|no)`)
	reRate    = regexp.MustCompile(`Audio sampling rate:\s*(\d+)`)
)

func (h *HDMIManager) StartPoller(ctx context.Context) {
	if !h.status.Available {
		return
	}
	h.InitPipeline()
	ticker := time.NewTicker(2500 * time.Millisecond)
	go func() {
		defer ticker.Stop()
		for {
			h.pollOnce()
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
}

func (h *HDMIManager) pollOnce() {
	if h.subdev == "" {
		return
	}
	out, err := exec.Command("v4l2-ctl", "-d", h.subdev, "--log-status").CombinedOutput()
	if err != nil {
		return
	}
	txt := string(out)
	locked := strings.Contains(txt, "TMDS signal detected: yes") && strings.Contains(txt, "Stable sync signal: yes")
	if !locked {
		if m := reSignal.FindStringSubmatch(txt); len(m) == 2 && strings.EqualFold(m[1], "yes") {
			locked = true
		}
	}
	w, ht := 1920, 1080
	if m := reTimings.FindStringSubmatch(txt); len(m) == 3 {
		fmt.Sscanf(m[1], "%d", &w)
		fmt.Sscanf(m[2], "%d", &ht)
	}
	aud := false
	if m := reAudio.FindStringSubmatch(txt); len(m) == 2 && strings.EqualFold(m[1], "yes") {
		aud = true
	}
	rate := 0
	if m := reRate.FindStringSubmatch(txt); len(m) == 2 {
		fmt.Sscanf(m[1], "%d", &rate)
	}

	h.mu.Lock()
	changed := h.status.Locked != locked || h.status.Width != w || h.status.Height != ht || h.status.AudioPresent != aud
	h.status.Locked = locked
	h.status.Width = w
	h.status.Height = ht
	if locked {
		h.status.FPS = 60
	} else {
		h.status.FPS = 0
	}
	h.status.AudioPresent = aud
	h.status.AudioRate = rate
	if !locked || !aud {
		h.stopAudioLocked()
	} else if !h.status.AudioMuted {
		h.startAudioLocked()
	}
	st := h.status
	h.mu.Unlock()

	if changed && h.onChange != nil {
		h.onChange(st)
	}
}

func (h *HDMIManager) ensureStreamLocked() {
	if h.streamCancel != nil || !h.status.Available {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	h.streamCancel = cancel
	h.status.Streaming = true
	go h.runFFmpegMJPEG(ctx)
}

func (h *HDMIManager) stopStreamIfIdleLocked() {
	if len(h.viewers) == 0 && h.streamCancel != nil {
		h.streamCancel()
		h.streamCancel = nil
		h.status.Streaming = false
	}
}

func (h *HDMIManager) runFFmpegMJPEG(ctx context.Context) {
	defer func() {
		h.mu.Lock()
		h.status.Streaming = false
		h.streamCancel = nil
		h.mu.Unlock()
	}()
	// qcom-camss /dev/video0 is V4L2_BUF_TYPE_VIDEO_CAPTURE_MPLANE; stream raw UYVY via v4l2-ctl into ffmpeg
	_ = exec.Command("v4l2-ctl", "-d", "/dev/video0", "--set-fmt-video=width=1920,height=1080,pixelformat=UYVY").Run()

	pipeCmd := "v4l2-ctl -d /dev/video0 --stream-mmap=4 --stream-to=- 2>/dev/null | " +
		"ffmpeg -loglevel error -f rawvideo -pix_fmt uyvy422 -s 1920x1080 -r 60 -i pipe:0 " +
		"-vf scale=1280:720 -r 24 -q:v 5 -f mjpeg pipe:1"
	cmd := exec.CommandContext(ctx, "sh", "-c", pipeCmd)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		log.Printf("hdmi ffmpeg pipe error: %v", err)
		return
	}
	if err := cmd.Start(); err != nil {
		log.Printf("hdmi ffmpeg start error: %v", err)
		return
	}
	defer func() {
		if cmd.Process != nil {
			_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		}
		_ = cmd.Wait()
	}()

	reader := bufio.NewReaderSize(stdout, 256*1024)
	var frame bytes.Buffer
	soi := []byte{0xFF, 0xD8}
	eoi := []byte{0xFF, 0xD9}
	buf := make([]byte, 32*1024)

	for {
		n, err := reader.Read(buf)
		if n > 0 {
			frame.Write(buf[:n])
			for {
				b := frame.Bytes()
				start := bytes.Index(b, soi)
				if start < 0 {
					frame.Reset()
					break
				}
				if start > 0 {
					frame.Next(start)
					b = frame.Bytes()
				}
				end := bytes.Index(b[2:], eoi)
				if end < 0 {
					if frame.Len() > 2*1024*1024 {
						frame.Reset()
					}
					break
				}
				jpegLen := 2 + end + 2
				jpg := make([]byte, jpegLen)
				copy(jpg, b[:jpegLen])
				frame.Next(jpegLen)

				h.mu.RLock()
				for ch := range h.viewers {
					select {
					case ch <- jpg:
					default: // drop frame for slow viewer
					}
				}
				h.mu.RUnlock()
			}
		}
		if err != nil {
			if err != io.EOF && ctx.Err() == nil {
				log.Printf("hdmi stream read error: %v", err)
			}
			return
		}
	}
}

func (h *HDMIManager) ServeMJPEG(w http.ResponseWriter, r *http.Request) {
	if !h.status.Available {
		http.Error(w, "HDMI-IN not available on this host", http.StatusServiceUnavailable)
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "multipart/x-mixed-replace; boundary=frame")
	w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate")
	w.Header().Set("Pragma", "no-cache")
	w.WriteHeader(http.StatusOK)
	flusher.Flush()

	ch := make(chan []byte, 2)
	h.mu.Lock()
	h.viewers[ch] = struct{}{}
	h.ensureStreamLocked()
	h.mu.Unlock()

	defer func() {
		h.mu.Lock()
		delete(h.viewers, ch)
		h.stopStreamIfIdleLocked()
		h.mu.Unlock()
	}()

	ctx := r.Context()
	rc := http.NewResponseController(w)
	for {
		select {
		case <-ctx.Done():
			return
		case jpg, ok := <-ch:
			if !ok {
				return
			}
			_ = rc.SetWriteDeadline(time.Now().Add(3 * time.Second))
			_, err := fmt.Fprintf(w, "--frame\r\nContent-Type: image/jpeg\r\nContent-Length: %d\r\n\r\n", len(jpg))
			if err != nil {
				return
			}
			if _, err := w.Write(jpg); err != nil {
				return
			}
			if _, err := w.Write([]byte("\r\n")); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}
