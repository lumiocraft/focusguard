# Lumio FocusGuard

[![CI](https://github.com/lumiocraft/lumio-focusguard/actions/workflows/ci.yml/badge.svg)](https://github.com/lumiocraft/lumio-focusguard/actions/workflows/ci.yml) [![Release](https://img.shields.io/github/v/release/lumiocraft/lumio-focusguard?color=555555)](https://github.com/lumiocraft/lumio-focusguard/releases/latest) [![License: MIT](https://img.shields.io/github/license/lumiocraft/lumio-focusguard?color=555555)](LICENSE) ![Platform](https://img.shields.io/badge/platform-Windows%2010%20%7C%2011-555555)

**Something just stole your keyboard focus while you were typing. Which program was it?**

`lumio-focusguard` watches which window comes to the front, tells a switch you made from one a program forced on you, names the program, and can hand focus back to the window you were using. One small console exe. No installer, no account, no network.

[**Download for Windows**](../../releases/latest) | [Use](#use) | [Build it yourself](#build-it-yourself)

## What it looks like

A simulated session (made-up programs, but the real engine and the real output format). `--demo` prints it without Windows, and CI records it on a Windows runner:

![lumio-focusguard demo session](assets/demo.png)

And a real run recorded by the Windows runner in this repo's CI, with the watcher running while Notepad opens (it was caught and focus was handed back):

![A real lumio-focusguard run on a Windows runner](assets/real-steal.png)

The raw text of both is in [`assets/`](assets/) and the CI run that produced them is linked in the commit. The pictures are that recorded text drawn on a charcoal backdrop, with nothing added or changed.

## The problem

Windows apps pop up over what you are doing: updaters, sign-in prompts, chat apps, installers. You lose a keystroke or type a password into the wrong box. Microsoft's own PowerToys has a long-standing request for a "disable focus stealing" option (PowerToys issue #65, 169 upvotes), and no built-in setting exists. The first step is knowing who does it. This tool tells you.

## What it does

| Command | What happens |
|---|---|
| `lumio-focusguard` | prints every focus steal with program, window title and how long you had been idle |
| `--guard` | also hands focus back to the window you were using |
| `--allow a.exe,b.exe` | programs that are allowed to take focus |
| `--idle 1200` | how many ms without keyboard or mouse count as "not you" |
| `--all` | also print your own switches |
| `--log focus.csv` | write every change to a CSV file |
| `--for 10m` | watch for a while, print the summary, exit 1 if a steal was seen |

When you press Ctrl+C (or `--for` ends), you get a table: who stole focus, how often, how many times it was handed back, and the last window title.

### How it decides

A change of the foreground window counts as **stolen** when you had no keyboard or mouse input for the last 1.2 seconds (adjustable), the new window belongs to another program, and it is not Windows itself (taskbar, Start menu, Alt+Tab, menus, lock screen). If you were typing or clicking just before, it is your own switch.

### What `--guard` does and does not do

It brings your previous window back with `SetForegroundWindow`. Windows blocks that call for programs that do not own the foreground, so the tool taps the Alt key once to lift the block (a widely used trick). If a program keeps grabbing focus (3 times in 10 seconds), it stops fighting that program for a minute and says so, so it never turns into a tug of war. It does not close or block the other program: the stolen window still exists and stays open.

## Install

1. Open the [latest release](../../releases/latest) and download `lumio-focusguard-1.0.1-windows-amd64.zip` (`arm64` for Windows on ARM).
2. Unzip it and open a terminal in that folder.
3. Run `lumio-focusguard.exe`, or `lumio-focusguard.exe --guard`.

> Windows SmartScreen may warn about a new, unsigned download. Choose **More info**, then **Run anyway**. You can also [build it yourself](#build-it-yourself) and read every line first.

Every release has a `SHA256SUMS.txt`. To check your download, run `Get-FileHash lumio-focusguard-1.0.1-windows-amd64.zip` in PowerShell and compare it with the matching line.

## Privacy

It reads the title, program name and class of the window that comes to the front, and the time since your last input (not what you typed). Nothing leaves your PC. A file is written only if you pass `--log`.

## Build it yourself

You need [Go](https://go.dev/dl/) 1.22 or newer.

```sh
git clone https://github.com/lumiocraft/lumio-focusguard.git
cd lumio-focusguard
go test ./...
GOOS=windows GOARCH=amd64 go build -ldflags "-s -w" -o lumio-focusguard.exe ./cmd/lumio-focusguard
```

On Windows, `.\build.ps1` builds both architectures and a zip.

## How it works

- `internal/winfocus` installs a `SetWinEventHook` for `EVENT_SYSTEM_FOREGROUND`, reads the window and process with `GetWindowText`, `GetClassName` and `QueryFullProcessImageName`, and reads input idle time with `GetLastInputInfo`.
- `internal/focus` holds the decisions: steal or not, the allow list, the fight limit, the summary and the CSV. It has no Windows code, so the unit tests cover all of it on any OS.
- CI runs the real thing on Windows: it checks that the hook installs, then runs the watcher while another program opens a window.

## Known limits

- Windows 10 and 11 only.
- It does not run on a physical PC in my tests, only on the GitHub Windows runner and in unit tests. A runner is not a normal desktop, so please open an issue with your Windows version and the output if something looks wrong.
- Idle time is a guess about intent. A program that opens a window right after you type is counted as your own action; raise `--idle` if you get that.
- `--guard` cannot always win against programs that run as administrator.
- Not code-signed, so SmartScreen warns the first time.

## License

MIT, see [LICENSE](LICENSE).

---

Made by **Lumio**: small, useful and fun things for your desktop.
[Payhip](https://payhip.com/lumiodigitalshop) | [Redbubble](https://www.redbubble.com/people/LumioDesignsCo/shop) | [Ko-fi](https://ko-fi.com/lumiostudio)
