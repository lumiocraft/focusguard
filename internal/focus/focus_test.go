package focus

import (
	"strings"
	"testing"
	"time"
)

type fakeSink struct {
	n  int
	ok bool
}

func (f *fakeSink) Restore(w WinInfo) bool { f.n++; return f.ok }

func win(pid int, proc, title string) WinInfo {
	return WinInfo{HWND: uint64(pid) * 10, PID: pid, Proc: proc, Title: title, Class: "Win"}
}

var cfg = Config{StealIdleMs: DefaultIdleMs, Self: 1}

func TestClassify(t *testing.T) {
	a, b := win(2, "code.exe", "x"), win(3, "updater.exe", "Update")
	cases := []struct {
		name string
		prev WinInfo
		cur  WinInfo
		idle int
		want Verdict
	}{
		{"typing", a, b, 200, User},
		{"idle steal", a, b, 5000, Stolen},
		{"same program", a, win(2, "code.exe", "y"), 9000, Ignored},
		{"self", a, win(1, "lumio-focusguard.exe", ""), 9000, Ignored},
		{"taskbar", a, WinInfo{HWND: 5, PID: 9, Proc: "explorer.exe", Class: "Shell_TrayWnd"}, 9000, Ignored},
		{"start menu", a, win(9, "StartMenuExperienceHost.exe", ""), 9000, Ignored},
		{"none", a, WinInfo{}, 9000, Ignored},
		{"first window", WinInfo{}, b, 9000, Ignored},
	}
	for _, c := range cases {
		if got := Classify(c.prev, c.cur, c.idle, cfg); got != c.want {
			t.Errorf("%s: got %v want %v", c.name, got, c.want)
		}
	}
	cf := cfg
	cf.Allow = []string{"UPDATER.EXE"}
	if Classify(a, b, 9000, cf) != Allowed {
		t.Error("allow list ignored")
	}
}

func TestGuardRestores(t *testing.T) {
	s := &fakeSink{ok: true}
	c := cfg
	c.Guard = true
	e := NewEngine(c, s)
	now := time.Now()
	e.Handle(win(2, "code.exe", "x"), 100, now)
	ev := e.Handle(win(3, "updater.exe", "Update"), 5000, now.Add(time.Second))
	if ev.Verdict != Stolen || !ev.Restored || s.n != 1 {
		t.Fatalf("%+v n=%d", ev, s.n)
	}
	if !strings.Contains(ev.Note, "code.exe") {
		t.Error("note:", ev.Note)
	}
}

func TestGuardOffDoesNotRestore(t *testing.T) {
	s := &fakeSink{ok: true}
	e := NewEngine(cfg, s)
	now := time.Now()
	e.Handle(win(2, "a.exe", ""), 100, now)
	ev := e.Handle(win(3, "b.exe", ""), 9000, now.Add(time.Second))
	if ev.Verdict != Stolen || ev.Restored || s.n != 0 {
		t.Fatalf("%+v", ev)
	}
}

func TestStopsFighting(t *testing.T) {
	s := &fakeSink{ok: true}
	c := cfg
	c.Guard = true
	e := NewEngine(c, s)
	now := time.Now()
	e.Handle(win(2, "a.exe", ""), 100, now)
	for i := 1; i <= 8; i++ {
		t0 := now.Add(time.Duration(i) * time.Second)
		e.Handle(win(3, "bad.exe", ""), 9000, t0)
		e.Handle(win(2, "a.exe", ""), 100, t0.Add(100*time.Millisecond)) // you click back
	}
	if s.n > fightMax {
		t.Fatalf("restored %d times, wanted at most %d", s.n, fightMax)
	}
}

func TestSummaryAndCSV(t *testing.T) {
	e := NewEngine(cfg, nil)
	now := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	e.Handle(win(2, "a.exe", "doc"), 100, now)
	e.Handle(win(3, "bad.exe", `Say "hi"`), 9000, now.Add(time.Second))
	sum := Summary(e.Events())
	if !strings.Contains(sum, "bad.exe") || !strings.Contains(sum, "PROGRAM") {
		t.Error(sum)
	}
	if !strings.Contains(Summary(nil), "No program") {
		t.Error("empty summary")
	}
	if !strings.Contains(CSV(e.Events()[1]), `""hi""`) {
		t.Error("csv quoting")
	}
}

func TestParseArgs(t *testing.T) {
	o, err := ParseArgs([]string{"--guard", "--allow", "a.exe, b.exe", "--idle", "2000", "--for", "5m", "--log", "x.csv"})
	if err != nil || !o.Config.Guard || len(o.Config.Allow) != 2 || o.Config.StealIdleMs != 2000 || o.ForSecs != 300 || o.Log != "x.csv" {
		t.Fatalf("%+v %v", o, err)
	}
	for _, bad := range [][]string{{"--idle", "5"}, {"--for", "x"}, {"--nope"}, {"--allow"}} {
		if _, err := ParseArgs(bad); err == nil {
			t.Errorf("accepted %v", bad)
		}
	}
}

func TestDemo(t *testing.T) {
	out := Demo(true)
	if !strings.Contains(out, "STOLEN") || !strings.Contains(out, "AdobeUpdate.exe") || !strings.Contains(out, "SIMULATED") {
		t.Error(out)
	}
	if strings.Count(Demo(false), "STOLEN") < 3 {
		t.Error("expected several steals")
	}
}

func TestPathTitleNotEscaped(t *testing.T) {
	e := NewEngine(cfg, nil)
	ev := e.Handle(win(2, "a.exe", `C:\dir\x`), 0, time.Now())
	if strings.Contains(Line(ev), `\\`) {
		t.Error(Line(ev))
	}
}
