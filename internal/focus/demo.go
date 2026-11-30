package focus

import (
	"fmt"
	"strings"
	"time"
)

type demoSink struct{}

func (demoSink) Restore(WinInfo) bool { return true }

// Demo plays a fixed, made-up session through the real engine and returns
// the text the tool would print. It is labelled as a simulation.
func Demo(guard bool) string {
	c := Config{StealIdleMs: DefaultIdleMs, Guard: guard, Self: 1}
	e := NewEngine(c, demoSink{})
	t := time.Date(2026, 1, 1, 21, 14, 0, 0, time.UTC)
	w := func(pid int, proc, title string) WinInfo {
		return WinInfo{HWND: uint64(pid) * 100, PID: pid, Proc: proc, Title: title, Class: "App"}
	}
	steps := []struct {
		at   int
		w    WinInfo
		idle int
	}{
		{0, w(10, "Code.exe", "main.go - Visual Studio Code"), 300},
		{9, w(11, "OneDrive.exe", "Sign in to OneDrive"), 6200},
		{31, w(12, "chrome.exe", "Stack Overflow"), 400},
		{44, w(13, "AdobeUpdate.exe", "Update available"), 9800},
		{58, w(10, "Code.exe", "main.go - Visual Studio Code"), 200},
		{71, w(13, "AdobeUpdate.exe", "Update available"), 11300},
		{95, w(14, "Teams.exe", "Chat | Teams"), 14000},
	}
	var b strings.Builder
	b.WriteString("lumio-focusguard (SIMULATED session: made-up programs, real engine)\n")
	if guard {
		b.WriteString("guard on: stolen focus is handed back\n")
	}
	for _, s := range steps {
		ev := e.Handle(s.w, s.idle, t.Add(time.Duration(s.at)*time.Second))
		fmt.Fprintln(&b, Line(ev))
	}
	b.WriteString("\n")
	b.WriteString(Summary(e.Events()))
	return b.String()
}
