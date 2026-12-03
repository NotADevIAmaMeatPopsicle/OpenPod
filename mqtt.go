package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"strings"
	"sync"
	"time"
)

// Minimal pure-Go MQTT v3.1.1 publisher for Home Assistant Auto-Discovery (zero external deps).
type MQTTBridge struct {
	mu      sync.Mutex
	broker  string
	user    string
	pass    string
	nodeID  string
	room    string
	conn    net.Conn
}

func NewMQTTBridge(broker, user, pass, nodeID, room string) *MQTTBridge {
	return &MQTTBridge{
		broker: strings.TrimSpace(broker),
		user:   user,
		pass:   pass,
		nodeID: sanitizeMQTT(nodeID),
		room:   room,
	}
}

func sanitizeMQTT(s string) string {
	s = strings.ToLower(s)
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	if b.Len() == 0 {
		return "openpod"
	}
	return b.String()
}

func mqttEncStr(buf *bytes.Buffer, s string) {
	_ = binary.Write(buf, binary.BigEndian, uint16(len(s)))
	buf.WriteString(s)
}

func mqttEncRemLen(buf *bytes.Buffer, n int) {
	for {
		b := byte(n % 128)
		n /= 128
		if n > 0 {
			b |= 0x80
		}
		buf.WriteByte(b)
		if n == 0 {
			break
		}
	}
}

func (m *MQTTBridge) connectLocked() error {
	if m.broker == "" {
		return nil
	}
	if m.conn != nil {
		return nil
	}
	addr := m.broker
	if !strings.Contains(addr, ":") {
		addr += ":1883"
	}
	c, err := net.DialTimeout("tcp", addr, 4*time.Second)
	if err != nil {
		return err
	}
	var vh, pl bytes.Buffer
	mqttEncStr(&vh, "MQTT")
	vh.WriteByte(4) // v3.1.1
	var flags byte = 0x02 // CleanSession
	if m.user != "" {
		flags |= 0x80
		if m.pass != "" {
			flags |= 0x40
		}
	}
	vh.WriteByte(flags)
	_ = binary.Write(&vh, binary.BigEndian, uint16(60))
	mqttEncStr(&pl, "openpod-"+m.nodeID)
	if m.user != "" {
		mqttEncStr(&pl, m.user)
		if m.pass != "" {
			mqttEncStr(&pl, m.pass)
		}
	}
	var pkt bytes.Buffer
	pkt.WriteByte(0x10)
	mqttEncRemLen(&pkt, vh.Len()+pl.Len())
	pkt.Write(vh.Bytes())
	pkt.Write(pl.Bytes())
	if _, err := c.Write(pkt.Bytes()); err != nil {
		c.Close()
		return err
	}
	var resp [4]byte
	_ = c.SetReadDeadline(time.Now().Add(3 * time.Second))
	if _, err := c.Read(resp[:]); err != nil || resp[0] != 0x20 || resp[3] != 0x00 {
		c.Close()
		return fmt.Errorf("mqtt connack failed")
	}
	_ = c.SetReadDeadline(time.Time{})
	m.conn = c
	m.publishDiscoveryLocked()
	return nil
}

func (m *MQTTBridge) publishLocked(topic string, payload []byte, retain bool) error {
	if m.conn == nil {
		if err := m.connectLocked(); err != nil || m.conn == nil {
			return err
		}
	}
	var body bytes.Buffer
	mqttEncStr(&body, topic)
	body.Write(payload)
	var pkt bytes.Buffer
	var hdr byte = 0x30
	if retain {
		hdr |= 0x01
	}
	pkt.WriteByte(hdr)
	mqttEncRemLen(&pkt, body.Len())
	pkt.Write(body.Bytes())
	if _, err := m.conn.Write(pkt.Bytes()); err != nil {
		m.conn.Close()
		m.conn = nil
		return err
	}
	return nil
}

func (m *MQTTBridge) publishDiscoveryLocked() {
	dev := map[string]any{
		"identifiers":  []string{"openpod_" + m.nodeID},
		"name":         "OpenPod " + m.room,
		"manufacturer": "OpenPod (Mersive SP8096)",
		"model":        "SP8096 APQ8096",
	}
	stateTopic := fmt.Sprintf("openpod/%s/state", m.nodeID)
	entities := []struct {
		comp string
		id   string
		cfg  map[string]any
	}{
		{"binary_sensor", "hdmi_lock", map[string]any{
			"name": "HDMI-IN Signal", "state_topic": stateTopic,
			"value_template": "{{ 'ON' if value_json.hdmi.locked else 'OFF' }}",
			"device_class": "connectivity", "unique_id": "openpod_" + m.nodeID + "_hdmi", "device": dev,
		}},
		{"sensor", "pin", map[string]any{
			"name": "Screen Key", "state_topic": stateTopic,
			"value_template": "{{ value_json.pin }}",
			"unique_id": "openpod_" + m.nodeID + "_pin", "device": dev,
		}},
		{"sensor", "clients", map[string]any{
			"name": "Connected Users", "state_topic": stateTopic,
			"value_template": "{{ value_json.clients | length }}",
			"unique_id": "openpod_" + m.nodeID + "_clients", "device": dev,
		}},
	}
	for _, e := range entities {
		b, _ := json.Marshal(e.cfg)
		topic := fmt.Sprintf("homeassistant/%s/openpod_%s/%s/config", e.comp, m.nodeID, e.id)
		_ = m.publishLocked(topic, b, true)
	}
	log.Printf("MQTT Home Assistant discovery published for %s", m.nodeID)
}

func (m *MQTTBridge) PublishState(state map[string]any) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.broker == "" {
		return
	}
	b, _ := json.Marshal(state)
	topic := fmt.Sprintf("openpod/%s/state", m.nodeID)
	_ = m.publishLocked(topic, b, true)
}
