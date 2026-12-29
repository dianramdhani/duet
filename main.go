// Duet plays system audio on several Bluetooth headphones at once.
package main

import (
	"fmt"
	"os"
	"time"
)

// appName names the audio output, the systemd unit and the state directory.
const appName = "duet"

// version is set by build.sh for releases.
var version = "dev"

const usage = `Play audio on several Bluetooth headphones at once.

Usage:
  ` + appName + `          start sharing; run again to go back to the previous output
  ` + appName + ` on       connect headphones and start sharing
  ` + appName + ` off      stop sharing and restore the previous output
  ` + appName + ` status   show the current state and battery levels
  ` + appName + ` version  show the version
  ` + appName + ` help     show this help
`

func main() {
	cmd := "toggle"
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}
	var err error
	switch {
	case len(os.Args) > 2:
		err = fmt.Errorf("too many arguments, see `%s help`", appName)
	case cmd == "toggle":
		err = checked(toggle)
	case cmd == "on":
		err = checked(turnOn)
	case cmd == "off":
		err = checked(turnOff)
	case cmd == "status":
		err = checked(showStatus)
	case cmd == "version" || cmd == "--version":
		fmt.Println(appName, version)
	case cmd == "help" || cmd == "-h" || cmd == "--help":
		fmt.Print(usage)
	default:
		err = fmt.Errorf("unknown command %q, see `%s help`", cmd, appName)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(1)
	}
}

func checked(action func() error) error {
	if err := checkSystem(); err != nil {
		return err
	}
	return action()
}

// toggle stops only while audio is actually being shared. If the user has since
// switched to another output, running it again means they want to share again.
func toggle() error {
	g, err := readGraph()
	if err != nil {
		return err
	}
	if engineRunning() && g.configuredSink == appName {
		return turnOff()
	}
	return turnOn()
}

func turnOn() error {
	phones, err := pairedHeadphones()
	if err != nil {
		return err
	}
	if len(phones) == 0 {
		return fmt.Errorf("no paired Bluetooth headphones found")
	}
	if countConnected(phones) < 2 && countConnected(phones) < len(phones) {
		fmt.Println("Connecting headphones...")
		connectAll(phones)
		if phones, err = pairedHeadphones(); err != nil {
			return err
		}
	}
	want := countConnected(phones)
	if want == 0 {
		return fmt.Errorf("no headphones connected; make sure Bluetooth and the headphones are on, then try again")
	}

	if err := startEngine(); err != nil {
		return err
	}
	g, err := waitForGraph(10*time.Second, func(g graph) bool {
		return g.hasNode(appName) && countLinked(g, phones) >= want
	})
	if err != nil {
		return err
	}
	if !g.hasNode(appName) {
		stopEngine()
		return fmt.Errorf("the shared output did not appear; check `journalctl --user -u %s`", unitName)
	}
	if err := makeDefault(g); err != nil {
		return err
	}

	printPhones(g, phones)
	switch linked := countLinked(g, phones); {
	case linked < want:
		return fmt.Errorf("only %d of %d connected headphones are receiving audio", linked, want)
	case linked == 1:
		fmt.Println("Sharing is on with 1 headphone. Others join automatically once connected.")
	default:
		fmt.Printf("Sharing audio to %d headphones.\n", linked)
	}
	return nil
}

func turnOff() error {
	g, err := readGraph()
	if err != nil {
		return err
	}
	if err := restoreDefault(g); err != nil {
		return err
	}
	if !engineRunning() {
		fmt.Println("Sharing is already off.")
		return nil
	}
	if err := stopEngine(); err != nil {
		return err
	}
	fmt.Println("Sharing stopped. Previous output restored.")
	return nil
}

func showStatus() error {
	phones, err := pairedHeadphones()
	if err != nil {
		return err
	}
	g, err := readGraph()
	if err != nil {
		return err
	}
	switch {
	case !engineRunning():
		fmt.Println("Sharing: off")
	case g.configuredSink != appName:
		fmt.Println("Sharing: running, but not the default output")
	default:
		fmt.Println("Sharing: on")
	}
	printPhones(g, phones)
	return nil
}

func countLinked(g graph, phones []headphone) int {
	n := 0
	for _, p := range phones {
		if g.linked(p.mac) {
			n++
		}
	}
	return n
}

func printPhones(g graph, phones []headphone) {
	for _, p := range phones {
		state := "not connected"
		if g.linked(p.mac) {
			state = "receiving audio"
		} else if p.connected {
			state = "connected"
		}
		battery := ""
		if p.connected && p.battery >= 0 {
			battery = fmt.Sprintf(", battery %d%%", p.battery)
		}
		fmt.Printf("  %s (%s): %s%s\n", p.name, p.mac, state, battery)
	}
}
