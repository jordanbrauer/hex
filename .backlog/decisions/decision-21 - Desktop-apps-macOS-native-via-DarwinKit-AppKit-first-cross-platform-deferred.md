---
id: decision-21
title: >-
  Desktop apps: macOS-native via DarwinKit (AppKit) first, cross-platform
  deferred
date: '2026-12-07T13:34:00Z'
status: proposed
---

## Context

Owner direction (2026-12-06): hex should be able to build more than TUI and
web apps, with a genuine **native macOS** GUI rather than a webview shell.
Cross-platform native widgets do not exist in Go today, so this is an
explicitly platform-first decision.

Audited options:

- **DarwinKit** (`github.com/progrium/darwinkit` v0.5.0) exposes Apple
  frameworks to Go: AppKit, WebKit, Foundation, CoreGraphics/CoreData/Metal,
  AVFoundation, Vision, and ~37 framework packages in total, with cgo/ObjC
  under the hood. `macos.RunApp` locks the OS thread, creates the shared
  `NSApplication`, and runs the Cocoa event loop. It is macOS-only by
  construction; no Windows/Linux path exists.
- **Wails** (v2.17.1 stable, v3 still nightly as of 2026-12) is a native
  window around the system webview (WKWebView/WebView2/WebKitGTK): good
  cross-platform reach and reuses hex's frontend stack, but the UI is web
  technology, not AppKit.
- **Fyne** (v2.8.4) and **Gio** (v0.10.3) are pure-Go, custom-rendered,
  cross-platform (including mobile), but neither gives native widgets nor
  reuses hex's web stack.
- **Flutter** requires a second language/toolchain (Go via FFI); rejected for
  the framework. Electron/Tauri are not Go. GTK/Qt bindings are cgo,
  platform-specific, and carry licensing/packaging weight.

DarwinKit's practical gaps: cgo means per-arch macOS builds, macOS CI and
Xcode command-line tools; the bindings are generated and the project is
small/single-maintainer; there is no UserNotifications/Sparkle binding
(notifications/auto-update would be custom or deferred); SwiftUI is not
exposed (AppKit is).

## Decision (direction; details open)

**macOS-native first, built on DarwinKit/AppKit; no cross-platform desktop
promise in v1.**

- New `hex/desktop` package (darwin-only implementation behind build tags)
  hosting a native AppKit UI in the same process as the hex kernel. No
  webview requirement, no JS bridge: UI controllers call Go services
  directly, and the Lua environment/REPL remains available in-process.
- **Startup inversion:** AppKit requires the event loop on the main thread,
  so desktop cannot be "just another provider Boot". The runner boots the
  kernel, then calls `macos.RunApp` with window/menu setup; termination
  drains the app (providers, resources) before exit. Provider lifecycle rules
  and main-thread guarantees must be documented.
- Native surface via AppKit: windows, menus/menu bar, toolbars, table/outline
  views, panels/dialogs, drag-and-drop, clipboard, document/window state.
  WebKit stays available through DarwinKit if a project wants a hybrid
  webview pane, but it is not the default.
- Tooling: `hex init --desktop` / `hex make desktop` scaffolding and
  `hex desktop dev|build` commands (dev = build + run the .app; build =
  bundle), analogous to the site/TUI commands. The Cobra CLI remains the
  shell; desktop is another runtime target for the same kernel.
- Packaging: build a `.app` bundle with `Info.plist`, universal binary via
  per-arch cgo builds + `lipo`, codesign with hardened runtime, notarize for
  direct distribution. CI runs on macOS runners; non-macOS platforms are
  explicitly unsupported in v1.
- Testing: Go-side services/controllers are unit-testable; AppKit UI needs a
  documented manual/smoke procedure (no headless driver). The runner and
  window setup should be structured so business logic is testable without
  launching the event loop.

Explicitly rejected as the default: Wails/webview-first (kept as the
cross-platform fallback if a non-macOS story is ever required), Fyne/Gio
(community alternatives, not hex subsystems), Flutter, Electron/Tauri, and a
generic "native widgets for all platforms" abstraction.

## Open questions

- **Windows/Linux:** never? A later platform-driver interface with
  `desktop/windows` (walk/webview) and `desktop/linux` (GTK) packages? Or
  recommend Wails for those consumers and keep `hex/desktop` macOS-only?
- **Distribution:** notarized direct download vs Mac App Store (sandbox
  entitlements change file/system access); minimum macOS version; universal
  vs arm64-only builds.
- **Auto-update:** no Sparkle binding in DarwinKit — defer, custom, or shell
  out to a helper?
- **Native capabilities:** notifications, tray/menu-bar extras, global
  shortcuts — which are in v1 vs deferred?
- **UI architecture:** AppKit controllers vs a declarative view layer written
  by hex; how much scaffolding `make desktop` owns vs the app.
- **Threading rules:** which calls may cross from AppKit callbacks into the
  kernel, how to marshal background work back to the main thread, and how
  `RunApp`'s locked thread interacts with provider goroutines.
- **Testing:** any viable snapshot/automation path (XCTest via cgo,
  accessibility automation), or manual-only with a documented checklist.
- **Hybrid webview:** is WKWebView-backed UI a supported second mode, or a
  userland choice inside a native window?
- **Dependency policy:** DarwinKit's maintenance/fork risk; an ADR when this
  direction is accepted.
- **Lua/Tinker:** embed a console window for decision-19's workbench/REPL, or
  keep the REPL terminal-only initially?

## Groom note (2026-12-21)

Parked/deferred by owner call during backlog grooming: no task or doc
references this proposal; it stays as a future option only.

## Consequences

- No desktop code or DarwinKit dependency lands until this is accepted and an
  ADR is written; the framework stays web/TUI-only meanwhile.
- Acceptance implies: cgo, macOS-only CI runners, .app packaging/signing
  work, and no Windows/Linux builds. That trade is deliberate and must be
  stated in the ADR.
- When accepted, work splits into: `hex/desktop` runner/lifecycle, AppKit
  helpers/windowing, scaffolding + CLI commands, packaging/signing pipeline,
  and a sample desktop app.
