package main

import (
	"reflect"
	"strings"
	"testing"
)

func TestParseMACsIgnoresColors(t *testing.T) {
	out := "Device AA:BB:CC:DD:EE:01 One\n\x1b[1;30mDevice AA:BB:CC:DD:EE:02 Two\x1b[0m\n"
	want := []string{"AA:BB:CC:DD:EE:01", "AA:BB:CC:DD:EE:02"}
	if got := parseMACs(out); !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestParseInfo(t *testing.T) {
	out := "\tName: Original\n\tAlias: Our Headphones\n\tConnected: yes\n" +
		"\tUUID: Audio Sink (" + audioSinkUUID + ")\n\tBattery Percentage: 0x1e (30)\n"
	got, ok := parseInfo("M", out)
	if want := (headphone{"M", "Our Headphones", true, 30}); !ok || got != want {
		t.Errorf("got %+v ok=%v, want %+v", got, ok, want)
	}
	got, ok = parseInfo("M", "\tAlias: Mouse\n\tConnected: no\n")
	if want := (headphone{"M", "Mouse", false, -1}); ok || got != want {
		t.Errorf("got %+v ok=%v, want %+v ok=false", got, ok, want)
	}
}

func TestParseGraph(t *testing.T) {
	g, err := parseGraph([]byte(`[
	 {"id":1,"type":"PipeWire:Interface:Node","info":{"props":{"node.name":"output.duet_bluez_output.A"}}},
	 {"id":2,"type":"PipeWire:Interface:Node","info":{"props":{"node.name":"bluez_output.A"}}},
	 {"id":3,"type":"PipeWire:Interface:Node","info":{"props":{"node.name":"bluez_output.B"}}},
	 {"id":4,"type":"PipeWire:Interface:Link","info":{"output-node-id":1,"input-node-id":2,"props":{}}},
	 {"id":5,"type":"PipeWire:Interface:Metadata","props":{"metadata.name":"settings"},
	  "metadata":[{"key":"clock.rate","value":48000}]},
	 {"id":6,"type":"PipeWire:Interface:Metadata","props":{"metadata.name":"default"},
	  "metadata":[{"key":"default.audio.sink","value":{"name":"other"}},
	              {"key":"default.configured.audio.sink","value":{"name":"speaker"}}]}]`))
	if err != nil {
		t.Fatal(err)
	}
	if !g.linked("A") || g.linked("B") {
		t.Errorf("linked: A=%v B=%v, want true false", g.linked("A"), g.linked("B"))
	}
	if g.configuredSink != "speaker" || g.activeSink != "other" {
		t.Errorf("configuredSink = %q, activeSink = %q", g.configuredSink, g.activeSink)
	}
}

func TestLinkedNodeNames(t *testing.T) {
	for _, sink := range []string{"bluez_output.AA:BB", "bluez_output.AA_BB.1", "bluez_output.AA_BB.a2dp-sink"} {
		g := graph{
			nodes: map[string]int{"output." + appName + "_" + sink: 1, sink: 2},
			links: map[[2]int]bool{{1, 2}: true},
		}
		if !g.linked("AA:BB") || g.linked("AA:CC") {
			t.Errorf("%s: AA:BB=%v AA:CC=%v, want true false", sink, g.linked("AA:BB"), g.linked("AA:CC"))
		}
	}
}

func TestEngineConfUsesAppName(t *testing.T) {
	conf := engineConf()
	if strings.Contains(conf, "@NAME@") || !strings.Contains(conf, `node.name = "`+appName+`"`) {
		t.Error("app name missing from the config")
	}
}
