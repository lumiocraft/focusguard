// Command lumio-focusguard finds the program that steals your keyboard focus
// on Windows and can hand focus back.
package main

import (
	"fmt"
	"os"

	"github.com/botyoiu852/lumio-focusguard/internal/focus"
)

var version = "dev"

func main() {
	o, err := focus.ParseArgs(os.Args[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, "lumio-focusguard:", err)
		fmt.Fprint(os.Stderr, focus.Usage)
		os.Exit(2)
	}
	switch {
	case o.Help:
		fmt.Print(focus.Usage)
	case o.Version:
		fmt.Println("lumio-focusguard", version)
	case o.Demo:
		fmt.Print(focus.Demo(o.Config.Guard))
	default:
		os.Exit(platformMain(o))
	}
}
