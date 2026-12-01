# Changelog

## 1.0.1

Docs only. The Go code is unchanged.

- `assets/demo.png` and `assets/real-steal.png` are redrawn from the unchanged CI recordings (`assets/demo-output.txt`, `assets/real-steal.txt`) on a flat warm charcoal backdrop, cream text, and a coral-red STOLEN line (the event this tool exists to flag). The old pictures used a blue-black backdrop.
- No web assets or service worker in this repo.

## 1.0.0

- First release: watches foreground changes with a Windows event hook, tells a steal from your own switch by input idle time, prints a summary, optional CSV log.
- `--guard` hands focus back, with an allow list and a stop after repeated fights.
- `--demo` plays a simulated session; `--selftest` checks the hooks.
