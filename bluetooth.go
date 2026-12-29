package main

import (
	"regexp"
	"strconv"
	"strings"
	"sync"
)

const audioSinkUUID = "0000110b-0000-1000-8000-00805f9b34fb"

type headphone struct {
	mac       string
	name      string
	connected bool
	battery   int // -1 if not reported
}

var (
	deviceLine  = regexp.MustCompile(`(?m)Device ((?:[0-9A-F]{2}:){5}[0-9A-F]{2})`)
	batteryLine = regexp.MustCompile(`Battery Percentage: 0x([0-9a-fA-F]+)`)
	aliasLine   = regexp.MustCompile(`(?m)^\s*Alias: (.+)$`)
)

func parseMACs(out string) []string {
	var macs []string
	for _, m := range deviceLine.FindAllStringSubmatch(out, -1) {
		macs = append(macs, m[1])
	}
	return macs
}

// parseInfo reads the output of `bluetoothctl info`. ok is false if the device
// cannot play audio (a mouse, for example).
func parseInfo(mac, out string) (h headphone, ok bool) {
	h = headphone{mac: mac, name: mac, battery: -1}
	if m := aliasLine.FindStringSubmatch(out); m != nil {
		h.name = strings.TrimSpace(m[1])
	}
	h.connected = strings.Contains(out, "Connected: yes")
	if m := batteryLine.FindStringSubmatch(out); m != nil {
		if n, err := strconv.ParseInt(m[1], 16, 0); err == nil {
			h.battery = int(n)
		}
	}
	return h, strings.Contains(out, audioSinkUUID)
}

func pairedHeadphones() ([]headphone, error) {
	if err := checkBluetoothService(); err != nil {
		return nil, err
	}
	out, err := run("bluetoothctl", "devices", "Paired")
	if err != nil {
		return nil, err
	}
	var phones []headphone
	for _, mac := range parseMACs(out) {
		info, err := run("bluetoothctl", "info", mac)
		if err != nil {
			return nil, err
		}
		if h, ok := parseInfo(mac, info); ok {
			phones = append(phones, h)
		}
	}
	return phones, nil
}

// connectAll tries every disconnected headphone in parallel. Failures are
// ignored: a headphone that is off cannot be reached, and the caller re-reads
// the state afterwards.
func connectAll(phones []headphone) {
	var wg sync.WaitGroup
	for _, p := range phones {
		if !p.connected {
			wg.Go(func() { run("bluetoothctl", "--timeout", "15", "connect", p.mac) })
		}
	}
	wg.Wait()
}

func countConnected(phones []headphone) int {
	n := 0
	for _, p := range phones {
		if p.connected {
			n++
		}
	}
	return n
}
