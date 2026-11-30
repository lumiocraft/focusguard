//go:build !windows

package main

import (
	"fmt"

	"github.com/lumiocraft/lumio-focusguard/internal/focus"
)

func platformMain(focus.Options) int {
	fmt.Println("lumio-focusguard watches Windows. Use --demo to see a simulated session.")
	return 2
}
