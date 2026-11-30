package focus

import (
	"fmt"
	"strconv"
	"strings"
)

// Usage is the help text.
const Usage = `lumio-focusguard - find the program that steals your focus, and take it back

Usage:
  lumio-focusguard                 watch and print every focus steal (Ctrl+C for a summary)
  lumio-focusguard --guard         also hand focus back to the window you were using
  lumio-focusguard --allow a.exe,b.exe   programs that may take focus (comma list)
  lumio-focusguard --idle 1200     ms without input that counts as "not you" (default 1200)
  lumio-focusguard --all           also print normal switches
  lumio-focusguard --log file.csv  write every change to a CSV file
  lumio-focusguard --for 10m       stop after a while and print the summary
  lumio-focusguard --demo          show a made-up session (no Windows needed)
  lumio-focusguard --selftest      check that the Windows hooks work
  lumio-focusguard --version

Exit code: 0 normally, 1 if --for ended and a steal was seen, 2 on a usage error.
`

// Options are the parsed command line flags.
type Options struct {
	Config   Config
	Log      string
	ForSecs  int
	Demo     bool
	Selftest bool
	Help     bool
	Version  bool
}

// ParseDuration reads 90s, 10m, 2h or a bare number of seconds.
func ParseDuration(s string) (int, error) {
	s = strings.TrimSpace(strings.ToLower(s))
	mult := 1
	switch {
	case strings.HasSuffix(s, "h"):
		mult, s = 3600, strings.TrimSuffix(s, "h")
	case strings.HasSuffix(s, "m"):
		mult, s = 60, strings.TrimSuffix(s, "m")
	case strings.HasSuffix(s, "s"):
		s = strings.TrimSuffix(s, "s")
	}
	n, err := strconv.Atoi(s)
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("bad duration %q (use 90s, 10m or 2h)", s)
	}
	return n * mult, nil
}

// ParseArgs reads the command line.
func ParseArgs(args []string) (Options, error) {
	o := Options{Config: Config{StealIdleMs: DefaultIdleMs}}
	need := func(i int, name string) (string, error) {
		if i+1 >= len(args) {
			return "", fmt.Errorf("%s needs a value", name)
		}
		return args[i+1], nil
	}
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch a {
		case "-h", "--help":
			o.Help = true
		case "--version":
			o.Version = true
		case "--guard":
			o.Config.Guard = true
		case "--all":
			o.Config.Verbose = true
		case "--demo":
			o.Demo = true
		case "--selftest":
			o.Selftest = true
		case "--allow", "--idle", "--log", "--for":
			v, err := need(i, a)
			if err != nil {
				return o, err
			}
			i++
			switch a {
			case "--allow":
				for _, p := range strings.Split(v, ",") {
					if p = strings.TrimSpace(p); p != "" {
						o.Config.Allow = append(o.Config.Allow, p)
					}
				}
			case "--idle":
				n, err := strconv.Atoi(v)
				if err != nil || n < 100 || n > 60000 {
					return o, fmt.Errorf("--idle must be 100 to 60000 ms")
				}
				o.Config.StealIdleMs = n
			case "--log":
				o.Log = v
			case "--for":
				n, err := ParseDuration(v)
				if err != nil {
					return o, err
				}
				o.ForSecs = n
			}
		default:
			return o, fmt.Errorf("unknown option %q", a)
		}
	}
	return o, nil
}
