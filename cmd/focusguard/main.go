// Command focusguard finds the program that steals your keyboard focus
// on Windows and can hand focus back.
package main

import (
	"fmt"
	"os"

	"github.com/lumiocraft/focusguard/internal/focus"
)

// version is stamped by build.ps1 / the release workflow; the default
// matches the latest changelog entry so plain `go build` (as the README
// shows) still reports a real version.
var version = "1.0.1"

func main() {
	o, err := focus.ParseArgs(os.Args[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, "focusguard:", err)
		fmt.Fprint(os.Stderr, focus.Usage)
		os.Exit(2)
	}
	switch {
	case o.Help:
		fmt.Print(focus.Usage)
	case o.Version:
		fmt.Println("focusguard", version)
	case o.Demo:
		fmt.Print(focus.Demo(o.Config.Guard))
	default:
		os.Exit(platformMain(o))
	}
}
