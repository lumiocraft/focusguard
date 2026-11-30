//go:build windows

package main

import (
	"fmt"
	"os"
	"os/signal"
	"time"

	"github.com/botyoiu852/lumio-focusguard/internal/focus"
	"github.com/botyoiu852/lumio-focusguard/internal/winfocus"
)

func platformMain(o focus.Options) int {
	if o.Selftest {
		return winfocus.Selftest()
	}
	o.Config.Self = os.Getpid()
	var logf *os.File
	if o.Log != "" {
		f, err := os.OpenFile(o.Log, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
		if err != nil {
			fmt.Fprintln(os.Stderr, "lumio-focusguard:", err)
			return 2
		}
		defer f.Close()
		if st, _ := f.Stat(); st != nil && st.Size() == 0 {
			f.WriteString(focus.CSVHeader)
		}
		logf = f
	}
	eng := focus.NewEngine(o.Config, winfocus.Sink{})
	fmt.Println("lumio-focusguard is watching. Press Ctrl+C for the summary.")
	if o.Config.Guard {
		fmt.Println("guard on: stolen focus is handed back.")
	}
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() {
		winfocus.Watch(func(w focus.WinInfo, idle int) {
			ev := eng.Handle(w, idle, time.Now())
			if ev.Verdict == focus.Stolen || o.Config.Verbose || ev.Note != "" && ev.Verdict != focus.Ignored {
				fmt.Println(focus.Line(ev))
			}
			if logf != nil && ev.Verdict != focus.Ignored {
				logf.WriteString(focus.CSV(ev))
			}
		}, stop)
		close(done)
	}()
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt)
	var timer <-chan time.Time
	if o.ForSecs > 0 {
		timer = time.After(time.Duration(o.ForSecs) * time.Second)
	}
	select {
	case <-sig:
	case <-timer:
	}
	close(stop)
	<-done
	fmt.Println()
	fmt.Print(focus.Summary(eng.Events()))
	if o.ForSecs > 0 {
		for _, ev := range eng.Events() {
			if ev.Verdict == focus.Stolen {
				return 1
			}
		}
	}
	return 0
}
