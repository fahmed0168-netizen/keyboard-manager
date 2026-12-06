# Keyboard Manager

A tiny keyboard remapper for Windows. One `.exe`, about 2 MB, no installer, no
.NET, no Electron. It sits in the notification area and rewrites keys as they
are pressed.

Written in Go against the Win32 API directly, so it starts instantly and uses
almost no memory. It runs fine on old hardware (tested target: Core 2 Duo,
8 GB RAM, Windows 10).

## What it does

- Remap **a key to another key** - `CapsLock -> Escape`
- Remap **a key to a shortcut** - `CapsLock -> Ctrl+Shift+S`
- Remap **a shortcut to a shortcut** - `Ctrl+Q -> Alt+F4`
- **Per-app rules** - a rule can apply only in one program, for example
  `Ctrl+D -> Escape` only in `chrome.exe`
- **Tray icon** with a one-click on/off switch, so you can disable everything
  without quitting
- **GUI** to add, edit and remove rules, with a "press keys" capture box
- Settings live in one readable JSON file
- Optional **start with Windows**

Rules are applied in this order for a given keypress: a rule scoped to the
program in front wins, otherwise the rule that applies to every program.

## Install

1. Download `KeyboardManager-1.0.0.zip` from the
   [releases page](https://github.com/fahmed0168-netizen/keyboard-manager/releases).
2. Unzip it anywhere, for example `C:\KeyboardManager`.
3. Double-click `KeyboardManager.exe`. It opens a window and puts an icon next
   to the clock. It starts with no rules, so nothing changes until you add one.

No admin rights are needed. There is no installer: delete the folder to remove
it.

## Using it

- **Add** a rule, then click **Press keys** and type the shortcut you want. The
  box fills itself in. You can also type a shortcut by hand.
- **Only in app** takes an exe name such as `chrome.exe` (or just `chrome`).
  Leave it empty and the rule applies everywhere.
- Closing the window keeps the program running in the tray. Right-click the tray
  icon to switch remapping off or to quit.
- The green tray icon means remapping is on. Grey means off.

## Settings file

The program ships with **no settings file at all**. The first time you run it,
it creates `keyboard-manager.json` next to the exe (or in
`%APPDATA%\KeyboardManager\` if that folder is not writable), with no rules and
remapping switched off. Nothing is remapped until you add a rule yourself.

Adding a rule switches remapping on, so a new rule takes effect immediately.
After that, the checkbox in the window is in charge.

An existing `keyboard-manager.json` is never overwritten or rewritten by the
program: it only reads it, unless you change something in the window.

```json
{
  "version": 1,
  "enabled": true,
  "startWithWindows": false,
  "rules": [
    { "id": "r1", "from": "CapsLock", "to": "Escape", "enabled": true },
    { "id": "r2", "from": "Ctrl+Q", "to": "Ctrl+W", "enabled": true },
    { "id": "r3", "from": "Ctrl+D", "to": "Escape", "app": "chrome.exe", "enabled": true }
  ]
}
```

More examples, including a rule that is switched off, are in `examples.json`.
That file is documentation only: the program never reads it. Copy anything you
want from it into `keyboard-manager.json` and press **Reload file**.

Shortcut names: `A`-`Z`, `0`-`9`, `F1`-`F24`, `Num0`-`Num9`, `CapsLock`,
`Tab`, `Enter`, `Space`, `Backspace`, `Escape`, `Delete`, `Insert`, `Home`,
`End`, `PageUp`, `PageDown`, `Left`, `Right`, `Up`, `Down`, `PrintScreen`,
`NumLock`, `ScrollLock`, `Pause`, `Apps`, `Semicolon`, `Equals`, `Comma`,
`Minus`, `Period`, `Slash`, `Backquote`, `LeftBracket`, `RightBracket`,
`Backslash`, `Quote`, `VolumeUp`, `VolumeDown`, `VolumeMute`,
`MediaPlayPause`, `MediaNext`, `MediaPrev`, `MediaStop`.

Modifiers: `Ctrl`, `Alt`, `Shift`, `Win`. You can be specific about the side
with `LeftCtrl`, `RightCtrl`, `LeftAlt`, `RightAlt`, `LeftShift`, `RightShift`.
A rule written `Ctrl` matches either Ctrl key.

`from` can be a single key, a shortcut, or a modifier on its own (`Ctrl`).
`to` can be a single key, a shortcut, or a modifier on its own.

## How it stays out of your way

- It uses a low-level keyboard hook and swallows only the keys that match a
  rule. Everything else passes through untouched, so normal typing, games and
  `Ctrl+Alt+Del` behave as usual.
- Keys it synthesises are tagged, so it never remaps its own output (no loops).
- Every key it holds down is released when you switch remapping off, when the
  window closes, or when a key-up is missed (for example after locking the
  screen). A remapped key cannot stay stuck.
- Only one copy runs at a time; starting it again just brings the window back.

## Not done yet

- No macros or text expansion (one chord in, one chord out).
- No chained rules: `A -> B` then `B -> C` does not turn `A` into `C`.
- `AltGr` is reported by Windows as Ctrl+Alt, so rules that start with
  `Ctrl+Alt+` also fire on layouts that use AltGr.
- Rules are matched per key, not per scan code, so a remapped key still types
  whatever the active layout says.

## Build from source

Needs Go 1.21 or newer. No C compiler, no external dependencies.

```
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -H=windowsgui" -o KeyboardManager.exe .
```

Tests for the remapping logic and the Windows struct layouts run on any OS:

```
go test ./...
```
