package main

import (
	"bufio"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"
)

type CalendarEvent struct {
	Title   string `json:"title"`
	Start   string `json:"start"`
	End     string `json:"end"`
	Current bool   `json:"current"`
	startTs time.Time
	endTs   time.Time
}

type CalendarManager struct {
	mu     sync.RWMutex
	url    string
	events []CalendarEvent
}

func NewCalendarManager(icsURL string) *CalendarManager {
	return &CalendarManager{url: icsURL}
}

func (c *CalendarManager) SetURL(u string) {
	c.mu.Lock()
	c.url = strings.TrimSpace(u)
	c.mu.Unlock()
	go c.Refresh()
}

func (c *CalendarManager) Events() []CalendarEvent {
	c.mu.RLock()
	defer c.mu.RUnlock()
	out := make([]CalendarEvent, len(c.events))
	copy(out, c.events)
	return out
}

func parseICSTime(val string) (time.Time, bool) {
	val = strings.TrimSpace(val)
	layouts := []string{
		"20060102T150405Z",
		"20060102T150405",
		"20060102",
	}
	for _, l := range layouts {
		if t, err := time.ParseInLocation(l, val, time.Local); err == nil {
			if strings.HasSuffix(val, "Z") {
				return t.In(time.Local), true
			}
			return t, true
		}
	}
	return time.Time{}, false
}

func (c *CalendarManager) Refresh() {
	c.mu.RLock()
	u := c.url
	c.mu.RUnlock()
	if u == "" {
		c.mu.Lock()
		c.events = nil
		c.mu.Unlock()
		return
	}
	client := &http.Client{Timeout: 8 * time.Second}
	resp, err := client.Get(u)
	if err != nil {
		return
	}
	defer resp.Body.Close()

	now := time.Now()
	horizon := now.Add(24 * time.Hour)
	var parsed []CalendarEvent
	var inEvent bool
	var title string
	var st, en time.Time
	var hasSt bool

	sc := bufio.NewScanner(resp.Body)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		switch {
		case line == "BEGIN:VEVENT":
			inEvent = true
			title = ""
			hasSt = false
			st, en = time.Time{}, time.Time{}
		case line == "END:VEVENT":
			if inEvent && hasSt && title != "" {
				if en.IsZero() {
					en = st.Add(time.Hour)
				}
				if en.After(now) && st.Before(horizon) {
					parsed = append(parsed, CalendarEvent{
						Title:   title,
						Start:   st.Format("3:04 PM"),
						End:     en.Format("3:04 PM"),
						Current: !now.Before(st) && now.Before(en),
						startTs: st,
						endTs:   en,
					})
				}
			}
			inEvent = false
		case inEvent && strings.HasPrefix(line, "SUMMARY:"):
			title = strings.TrimPrefix(line, "SUMMARY:")
		case inEvent && strings.HasPrefix(line, "DTSTART"):
			if idx := strings.IndexByte(line, ':'); idx > 0 {
				if t, ok := parseICSTime(line[idx+1:]); ok {
					st, hasSt = t, true
				}
			}
		case inEvent && strings.HasPrefix(line, "DTEND"):
			if idx := strings.IndexByte(line, ':'); idx > 0 {
				if t, ok := parseICSTime(line[idx+1:]); ok {
					en = t
				}
			}
		}
	}

	sort.Slice(parsed, func(i, j int) bool { return parsed[i].startTs.Before(parsed[j].startTs) })
	if len(parsed) > 6 {
		parsed = parsed[:6]
	}
	c.mu.Lock()
	c.events = parsed
	c.mu.Unlock()
}

func (c *CalendarManager) StartLoop(onUpdate func()) {
	go func() {
		for {
			c.Refresh()
			if onUpdate != nil {
				onUpdate()
			}
			time.Sleep(5 * time.Minute)
		}
	}()
}
