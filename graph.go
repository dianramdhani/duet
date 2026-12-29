package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	configuredSinkKey = "default.configured.audio.sink"
	activeSinkKey     = "default.audio.sink"
)

// graph is a snapshot of the PipeWire state, taken from pw-dump.
type graph struct {
	nodes          map[string]int  // node.name -> id
	links          map[[2]int]bool // {output node, input node}
	configuredSink string          // default sink chosen by the user, "" if automatic
	activeSink     string          // default sink currently in use
}

func parseGraph(data []byte) (graph, error) {
	g := graph{nodes: map[string]int{}, links: map[[2]int]bool{}}
	var objects []struct {
		ID    int            `json:"id"`
		Type  string         `json:"type"`
		Props map[string]any `json:"props"`
		Info  struct {
			Out   int            `json:"output-node-id"`
			In    int            `json:"input-node-id"`
			Props map[string]any `json:"props"`
		} `json:"info"`
		Metadata []struct {
			Key   string          `json:"key"`
			Value json.RawMessage `json:"value"`
		} `json:"metadata"`
	}
	if err := json.Unmarshal(data, &objects); err != nil {
		return g, fmt.Errorf("cannot parse pw-dump output: %w", err)
	}
	for _, o := range objects {
		switch o.Type {
		case "PipeWire:Interface:Node":
			if name, ok := o.Info.Props["node.name"].(string); ok {
				g.nodes[name] = o.ID
			}
		case "PipeWire:Interface:Link":
			g.links[[2]int{o.Info.Out, o.Info.In}] = true
		case "PipeWire:Interface:Metadata":
			if o.Props["metadata.name"] != "default" {
				continue
			}
			for _, m := range o.Metadata {
				var v struct{ Name string }
				if json.Unmarshal(m.Value, &v) != nil {
					continue
				}
				switch m.Key {
				case configuredSinkKey:
					g.configuredSink = v.Name
				case activeSinkKey:
					g.activeSink = v.Name
				}
			}
		}
	}
	return g, nil
}

func readGraph() (graph, error) {
	out, err := run("pw-dump")
	if err != nil {
		return graph{}, err
	}
	return parseGraph([]byte(out))
}

func (g graph) hasNode(name string) bool {
	_, ok := g.nodes[name]
	return ok
}

// linked reports whether the shared output feeds this headphone. Depending on
// the version, its node is called bluez_output.AA:BB:... or bluez_output.AA_BB_....1.
func (g graph) linked(mac string) bool {
	want := "bluez_output." + strings.ReplaceAll(mac, ":", "_")
	for name, from := range g.nodes {
		sink, ok := strings.CutPrefix(name, "output."+appName+"_")
		if !ok || !strings.HasPrefix(strings.ReplaceAll(sink, ":", "_"), want) {
			continue
		}
		if to, ok := g.nodes[sink]; ok && g.links[[2]int{from, to}] {
			return true
		}
	}
	return false
}

// waitForGraph polls until ready is satisfied. On timeout it still returns the
// last snapshot, so the caller can explain what is missing.
func waitForGraph(timeout time.Duration, ready func(graph) bool) (graph, error) {
	deadline := time.Now().Add(timeout)
	for {
		g, err := readGraph()
		if err != nil || ready(g) || time.Now().After(deadline) {
			return g, err
		}
		time.Sleep(200 * time.Millisecond)
	}
}

func setConfiguredSink(name string) error {
	if name == "" {
		_, err := run("pw-metadata", "-d", "0", configuredSinkKey)
		return err
	}
	value, err := json.Marshal(map[string]string{"name": name})
	if err != nil {
		return err
	}
	_, err = run("pw-metadata", "0", configuredSinkKey, string(value), "Spa:String:JSON")
	return err
}

func previousSinkFile() (string, error) {
	dir := os.Getenv("XDG_STATE_HOME")
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		dir = filepath.Join(home, ".local", "state")
	}
	return filepath.Join(dir, appName, "previous-sink"), nil
}

// makeDefault makes the shared output the default sink and remembers the
// previous choice for restoreDefault.
func makeDefault(g graph) error {
	if g.configuredSink == appName {
		return nil
	}
	path, err := previousSinkFile()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(path, []byte(g.configuredSink+"\n"+g.activeSink+"\n"), 0o644); err != nil {
		return err
	}
	return setConfiguredSink(appName)
}

// restoreDefault changes nothing if the user has already picked another sink.
func restoreDefault(g graph) error {
	if g.configuredSink != appName {
		return nil
	}
	path, err := previousSinkFile()
	if err != nil {
		return err
	}
	previous, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	configured, rest, _ := strings.Cut(string(previous), "\n")
	active := strings.TrimSpace(rest)
	if err := setConfiguredSink(configured); err != nil || configured != "" || active == "" {
		return err
	}

	// The choice was automatic before. Headphones share the same priority, so
	// the system may pick another one; if so, select the one that was in use.
	g, err = waitForGraph(2*time.Second, func(g graph) bool { return g.activeSink == active })
	if err != nil || g.activeSink == active || !g.hasNode(active) {
		return err
	}
	return setConfiguredSink(active)
}
