// Package focus is the portable core of lumio-focusguard: it decides if a
// change of the foreground window was a focus steal, keeps the log and the
// summary, and decides when to hand focus back. The Windows hooks sit behind
// the Sink interface, so everything here is unit tested on any OS.
package focus

import (
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
)

// WinInfo describes one top-level window.
type WinInfo struct {
	HWND  uint64 `json:"hwnd"`
	PID   int    `json:"pid"`
	Proc  string `json:"proc"`
	Title string `json:"title"`
	Class string `json:"class"`
}

// Valid says if the window is a real, identified window.
func (w WinInfo) Valid() bool { return w.HWND != 0 && w.PID != 0 }

// Verdict is how a foreground change was classified.
type Verdict int

// The verdicts.
const (
	Ignored Verdict = iota // taskbar, Start, Alt-Tab and other shell UI, or the same program
	User                   // you were typing or clicking just before
	Allowed                // a program you allowed to take focus
	Stolen                 // no input from you, but another program took focus
)

func (v Verdict) String() string {
	return [...]string{"ignored", "user", "allowed", "STOLEN"}[v]
}

// Config controls the engine.
type Config struct {
	Guard       bool     // hand focus back after a steal
	StealIdleMs int      // no keyboard or mouse input for this long means "not you"
	Allow       []string // program names that may take focus
	Verbose     bool     // also print normal switches
	Self        int      // our own PID, never judged
}

// DefaultIdleMs is how long without input counts as "you did not do this".
const DefaultIdleMs = 1200

// Event is one foreground change.
type Event struct {
	Time     time.Time `json:"time"`
	From     WinInfo   `json:"from"`
	To       WinInfo   `json:"to"`
	IdleMs   int       `json:"idle_ms"`
	Verdict  Verdict   `json:"-"`
	Name     string    `json:"verdict"`
	Restored bool      `json:"restored"`
	Note     string    `json:"note,omitempty"`
}

// Sink is what the Windows side provides for handing focus back.
type Sink interface {
	// Restore brings the window to the front. It reports if it worked.
	Restore(w WinInfo) bool
}

var shellClasses = map[string]bool{
	"shell_traywnd": true, "shell_secondarytraywnd": true, "progman": true, "workerw": true,
	"windows.ui.core.corewindow": true, "multitaskingviewframe": true, "xamlexplorerhostislandwindow": true,
	"tasklistthumbnailwnd": true, "notifyiconoverflowwindow": true, "#32768": true, "tooltips_class32": true,
	"foregroundstaging": true, "taskswitcherwnd": true, "msctfime ui": true, "ime": true, "taskswitchercontrolwnd": true,
}

var shellProcs = map[string]bool{
	"lockapp.exe": true, "consent.exe": true, "logonui.exe": true, "searchhost.exe": true, "searchapp.exe": true,
	"startmenuexperiencehost.exe": true, "shellexperiencehost.exe": true, "textinputhost.exe": true,
	"securityhealthsystray.exe": true, "ctfmon.exe": true,
}

// IsShellUI says if a window belongs to Windows itself (taskbar, Start,
// Alt-Tab, menus). Those are never treated as steals.
func IsShellUI(w WinInfo) bool {
	return shellClasses[strings.ToLower(w.Class)] || shellProcs[strings.ToLower(w.Proc)]
}

func (c Config) allowed(proc string) bool {
	for _, a := range c.Allow {
		if strings.EqualFold(strings.TrimSpace(a), proc) {
			return true
		}
	}
	return false
}

// Classify judges one change of the foreground window.
func Classify(prev, cur WinInfo, idleMs int, c Config) Verdict {
	switch {
	case !cur.Valid() || cur.PID == c.Self:
		return Ignored
	case IsShellUI(cur):
		return Ignored
	case !prev.Valid() || prev.PID == cur.PID:
		return Ignored // the window you start in, or the same program
	case c.allowed(cur.Proc):
		return Allowed
	case idleMs >= c.StealIdleMs:
		return Stolen
	}
	return User
}

const (
	fightWindow = 10 * time.Second
	fightMax    = 3
	fightPause  = 60 * time.Second
)

// Engine keeps the state between foreground changes.
type Engine struct {
	mu     sync.Mutex
	cfg    Config
	sink   Sink
	prev   WinInfo
	events []Event
	fights map[string][]time.Time
	pause  map[string]time.Time
}

// NewEngine makes an engine. sink may be nil when Guard is off.
func NewEngine(c Config, s Sink) *Engine {
	return &Engine{cfg: c, sink: s, fights: map[string][]time.Time{}, pause: map[string]time.Time{}}
}

// Handle records one change of the foreground window. idleMs is how long ago
// you last touched the keyboard or mouse.
func (e *Engine) Handle(cur WinInfo, idleMs int, now time.Time) Event {
	e.mu.Lock()
	defer e.mu.Unlock()
	ev := Event{Time: now, From: e.prev, To: cur, IdleMs: idleMs}
	ev.Verdict = Classify(e.prev, cur, idleMs, e.cfg)
	if ev.Verdict == Stolen && e.cfg.Guard && e.sink != nil && e.prev.Valid() {
		key := strings.ToLower(cur.Proc)
		if until, ok := e.pause[key]; ok && now.Before(until) {
			ev.Note = "not fighting: this program kept taking focus"
		} else {
			var recent []time.Time
			for _, t := range e.fights[key] {
				if now.Sub(t) < fightWindow {
					recent = append(recent, t)
				}
			}
			if len(recent) >= fightMax {
				e.pause[key] = now.Add(fightPause)
				ev.Note = fmt.Sprintf("stopped fighting %s for a minute: it took focus %d times in 10 seconds", cur.Proc, len(recent)+1)
				e.fights[key] = nil
			} else {
				e.fights[key] = append(recent, now)
				ev.Restored = e.sink.Restore(e.prev)
				if !ev.Restored {
					ev.Note = "could not hand focus back"
				}
			}
		}
	}
	ev.Name = ev.Verdict.String()
	if !ev.From.Valid() && ev.Verdict == Ignored {
		ev.Name = "start"
	}
	if ev.Restored {
		// the window we gave focus back to is the foreground again
		// (the hook will report it, and it will count as the same program or a user change)
		ev.Note = "focus handed back to " + e.prev.Proc
	}
	// after a hand-back the restored window stays the current one
	if !ev.Restored && (cur.Valid() && ev.Verdict != Ignored || !e.prev.Valid()) {
		e.prev = cur
	}
	if ev.Verdict == Ignored && cur.Valid() && !IsShellUI(cur) && cur.PID != e.cfg.Self {
		e.prev = cur // same program, another window
	}
	e.events = append(e.events, ev)
	return ev
}

// Events returns a copy of everything recorded.
func (e *Engine) Events() []Event {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]Event(nil), e.events...)
}

func short(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "..."
}

// Line is the text printed for one event.
func Line(ev Event) string {
	to := ev.To.Proc + " \"" + short(ev.To.Title, 40) + "\""
	from := "nothing"
	if ev.From.Valid() {
		from = ev.From.Proc + " \"" + short(ev.From.Title, 40) + "\""
	}
	s := fmt.Sprintf("%s  %-7s  %s  <-  %s  (idle %.1fs)", ev.Time.Format("15:04:05"), ev.Name, to, from, float64(ev.IdleMs)/1000)
	if ev.Note != "" {
		s += "  [" + ev.Note + "]"
	}
	return s
}

// Summary is the table of who took focus without being asked.
func Summary(evs []Event) string {
	type agg struct {
		n        int
		restored int
		last     time.Time
		title    string
	}
	m := map[string]*agg{}
	for _, ev := range evs {
		if ev.Verdict != Stolen {
			continue
		}
		a := m[ev.To.Proc]
		if a == nil {
			a = &agg{}
			m[ev.To.Proc] = a
		}
		a.n++
		if ev.Restored {
			a.restored++
		}
		a.last, a.title = ev.Time, ev.To.Title
	}
	if len(m) == 0 {
		return "No program took focus without you asking.\n"
	}
	names := make([]string, 0, len(m))
	for n := range m {
		names = append(names, n)
	}
	sort.Slice(names, func(i, j int) bool {
		if m[names[i]].n != m[names[j]].n {
			return m[names[i]].n > m[names[j]].n
		}
		return names[i] < names[j]
	})
	w := len("PROGRAM")
	for _, n := range names {
		if len(n) > w {
			w = len(n)
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%-*s  %6s  %8s  %-8s  %s\n", w, "PROGRAM", "STEALS", "RETURNED", "LAST", "LAST WINDOW")
	for _, n := range names {
		a := m[n]
		fmt.Fprintf(&b, "%-*s  %6d  %8d  %-8s  \"%s\"\n", w, n, a.n, a.restored, a.last.Format("15:04:05"), short(a.title, 40))
	}
	return b.String()
}

// CSVHeader is the first line of the log file.
const CSVHeader = "time,verdict,to_program,to_title,from_program,from_title,idle_ms,restored\n"

func csvq(s string) string { return `"` + strings.ReplaceAll(s, `"`, `""`) + `"` }

// CSV is one log line for an event.
func CSV(ev Event) string {
	return fmt.Sprintf("%s,%s,%s,%s,%s,%s,%d,%v\n", ev.Time.Format(time.RFC3339), ev.Name,
		csvq(ev.To.Proc), csvq(ev.To.Title), csvq(ev.From.Proc), csvq(ev.From.Title), ev.IdleMs, ev.Restored)
}
