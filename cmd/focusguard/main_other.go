//go:build !windows

package main

import (
	"fmt"

	"github.com/lumiocraft/focusguard/internal/focus"
)

func platformMain(focus.Options) int {
	fmt.Println("focusguard watches Windows. Use --demo to see a simulated session.")
	return 2
}
