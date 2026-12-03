package main

import (
	"bytes"
	"embed"
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

//go:embed web/*
var webFS embed.FS

type PodEntry struct {
	ID      string         `json:"id"`
	URL     string         `json:"url"`
	Online  bool           `json:"online"`
	LastErr string         `json:"lastErr,omitempty"`
	Status  map[string]any `json:"status,omitempty"`
	Updated int64          `json:"updated"`
}

type Fleet struct {
	mu      sync.RWMutex
	pods    []*PodEntry
	cfgFile string
}

func (f *Fleet) load() {
	b, err := os.ReadFile(f.cfgFile)
	if err != nil {
		return
	}
	var urls []string
	if err := json.Unmarshal(b, &urls); err == nil {
		for i, u := range urls {
			f.pods = append(f.pods, &PodEntry{
				ID:  fmt.Sprintf("pod-%02d", i+1),
				URL: strings.TrimRight(u, "/"),
			})
		}
	}
}

func (f *Fleet) saveLocked() {
	urls := make([]string, 0, len(f.pods))
	for _, p := range f.pods {
		urls = append(urls, p.URL)
	}
	b, _ := json.MarshalIndent(urls, "", "  ")
	_ = os.WriteFile(f.cfgFile, b, 0644)
}

func (f *Fleet) pollAll() {
	f.mu.RLock()
	pods := make([]*PodEntry, len(f.pods))
	copy(pods, f.pods)
	f.mu.RUnlock()

	client := &http.Client{Timeout: 3 * time.Second}
	var wg sync.WaitGroup
	for _, p := range pods {
		wg.Add(1)
		go func(pod *PodEntry) {
			defer wg.Done()
			resp, err := client.Get(pod.URL + "/api/status")
			f.mu.Lock()
			defer f.mu.Unlock()
			pod.Updated = time.Now().Unix()
			if err != nil {
				pod.Online = false
				pod.LastErr = err.Error()
				return
			}
			defer resp.Body.Close()
			var st map[string]any
			if err := json.NewDecoder(resp.Body).Decode(&st); err != nil {
				pod.Online = false
				pod.LastErr = err.Error()
				return
			}
			pod.Online = true
			pod.LastErr = ""
			pod.Status = st
		}(p)
	}
	wg.Wait()
}

func (f *Fleet) proxyAction(podURL, action, val string) error {
	client := &http.Client{Timeout: 5 * time.Second}
	switch action {
	case "cec_on":
		_, err := client.Get(podURL + "/api/cec/on")
		return err
	case "cec_off":
		_, err := client.Get(podURL + "/api/cec/off")
		return err
	case "clear":
		_, err := client.Get(podURL + "/api/clear")
		return err
	case "pin_rotate":
		_, err := client.Get(podURL + "/api/pin/rotate")
		return err
	case "edid":
		_, err := client.Get(podURL + "/api/hdmi/edid?profile=" + val)
		return err
	case "reboot":
		_, err := client.Get(podURL + "/api/reboot")
		return err
	case "signage":
		payload, _ := json.Marshal(map[string]any{"signageUrl": val, "signageIdleSec": 15})
		_, err := client.Post(podURL+"/api/config", "application/json", bytes.NewReader(payload))
		return err
	}
	return fmt.Errorf("unknown action: %s", action)
}

func main() {
	addr := flag.String("listen", ":8090", "Fleet controller HTTP listen address")
	podsFlag := flag.String("pods", "", "Comma-separated Pod base URLs (e.g. http://192.168.87.32:8080)")
	cfg := flag.String("config", "fleet-pods.json", "Path to saved Pod URL list")
	flag.Parse()

	fleet := &Fleet{cfgFile: *cfg}
	fleet.load()
	if *podsFlag != "" {
		for _, raw := range strings.Split(*podsFlag, ",") {
			u := strings.TrimRight(strings.TrimSpace(raw), "/")
			if u == "" {
				continue
			}
			exists := false
			for _, p := range fleet.pods {
				if p.URL == u {
					exists = true
				}
			}
			if !exists {
				fleet.pods = append(fleet.pods, &PodEntry{
					ID:  fmt.Sprintf("pod-%02d", len(fleet.pods)+1),
					URL: u,
				})
			}
		}
	}

	go func() {
		for {
			fleet.pollAll()
			time.Sleep(5 * time.Second)
		}
	}()

	subFS, _ := fs.Sub(webFS, "web")
	mux := http.NewServeMux()

	mux.HandleFunc("/api/fleet", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fleet.mu.RLock()
		defer fleet.mu.RUnlock()
		online, linuxCnt, androidCnt, activeSessions := 0, 0, 0, 0
		for _, p := range fleet.pods {
			if p.Online {
				online++
				if osStr, _ := p.Status["os"].(string); strings.Contains(osStr, "Android") {
					androidCnt++
				} else {
					linuxCnt++
				}
				if cl, ok := p.Status["clients"].([]any); ok && len(cl) > 0 {
					activeSessions++
				} else if hm, ok := p.Status["hdmi"].(map[string]any); ok {
					if locked, _ := hm["locked"].(bool); locked {
						activeSessions++
					}
				}
			}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"total":          len(fleet.pods),
			"online":         online,
			"linux":          linuxCnt,
			"android":        androidCnt,
			"activeSessions": activeSessions,
			"pods":           fleet.pods,
		})
	})

	mux.HandleFunc("/api/fleet/add", func(w http.ResponseWriter, r *http.Request) {
		u := strings.TrimRight(strings.TrimSpace(r.URL.Query().Get("url")), "/")
		if u != "" {
			fleet.mu.Lock()
			fleet.pods = append(fleet.pods, &PodEntry{
				ID:  fmt.Sprintf("pod-%02d", len(fleet.pods)+1),
				URL: u,
			})
			fleet.saveLocked()
			fleet.mu.Unlock()
			go fleet.pollAll()
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	})

	mux.HandleFunc("/api/fleet/action", func(w http.ResponseWriter, r *http.Request) {
		target := r.URL.Query().Get("url")
		action := r.URL.Query().Get("action")
		val := r.URL.Query().Get("val")
		w.Header().Set("Content-Type", "application/json")
		if target == "all" {
			fleet.mu.RLock()
			urls := make([]string, 0, len(fleet.pods))
			for _, p := range fleet.pods {
				urls = append(urls, p.URL)
			}
			fleet.mu.RUnlock()
			for _, u := range urls {
				_ = fleet.proxyAction(u, action, val)
			}
			_, _ = w.Write([]byte(`{"ok":true}`))
			return
		}
		err := fleet.proxyAction(target, action, val)
		if err != nil {
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": err.Error()})
			return
		}
		_, _ = w.Write([]byte(`{"ok":true}`))
	})

	mux.Handle("/", http.FileServer(http.FS(subFS)))
	log.Printf("OpenPod Fleet Controller listening on http://0.0.0.0%s (%d Pods configured)", *addr, len(fleet.pods))
	log.Fatal(http.ListenAndServe(*addr, mux))
}
