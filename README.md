# Lanpomo

LAN-first shared Pomodoro sessions built with Go, templ, htmx, Tailwind CSS, and Vite.

## Install

Install the web server:

```bash
go install github.com/salihdev0/lanpomo/cmd/lanpomo@latest
```

Run it:

```bash
lanpomo
```

Then open:

```text
http://127.0.0.1:8080
```

The app also prints a LAN URL such as `http://192.168.1.113:8080` so other devices on the same network can join from their browser.

## macOS launcher

Install the lightweight macOS menubar launcher as a command:

```bash
go install github.com/salihdev0/lanpomo/cmd/lanpomo-macos@latest
```

Run it:

```bash
lanpomo-macos
```

On macOS, this starts or reuses the local Lanpomo server and keeps a menubar item named `LP` running. The menu includes Open Lanpomo, Copy Local URL, Copy LAN URL, and Quit.

For LaunchBar, Spotlight, or Finder, build a local `.app` bundle:

```bash
make macos-app
open dist/Lanpomo.app
```

To make it show up like a normal app, copy it into Applications:

```bash
cp -R dist/Lanpomo.app /Applications/
open /Applications/Lanpomo.app
```

Session-complete notifications are sent through browser notifications on connected devices and through a native macOS notification on the host machine when available.

If `@latest` resolves to an older cached release, install a specific version:

```bash
go install github.com/salihdev0/lanpomo/cmd/lanpomo@v0.0.3
go install github.com/salihdev0/lanpomo/cmd/lanpomo-macos@v0.0.3
```

For unreleased development builds, install from `main`:

```bash
go install github.com/salihdev0/lanpomo/cmd/lanpomo@main
go install github.com/salihdev0/lanpomo/cmd/lanpomo-macos@main
```

## Features

- Shared LAN Pomodoro rooms
- htmx/SSE live timer updates
- Shared timer controls, optionally available to everyone
- In-room chat
- Automatic LAN discovery scan
- Best-effort device names instead of defaulting to `Guest`
- Browser and macOS host notifications when a session completes

## Development

```bash
npm install
go mod tidy
make run
```

Open the printed LAN URL from another device on the same network.

For frontend HMR, run Vite separately:

```bash
npm run dev
make dev
```

## Build

```bash
make check
```
