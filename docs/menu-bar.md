# Menu bar app and recording indicator

Status: design agreed on 2026-11-30. Built on 2026-11-30, see "How it is built" at the end.

## Goal

Push to Talk runs as a macOS **menu bar app**. Like Wi‑Fi, Bluetooth or Slack, it
has a small icon in the top bar that is always there. Its main job is to show
whether the microphone is recording right now.

## Decisions

| Topic | Decision |
|---|---|
| Where the app lives | Menu bar only. No Dock icon, and no window opens at launch. |
| Window | The current benchmark window still exists. It opens only from the menu. Closing it hides it, and the app keeps running in the menu bar. |
| Talk key | Hold **Caps Lock** to record. Release it to stop. |
| Caps Lock itself | Suppressed while it is used to talk. Holding it never turns caps on. A quick tap (under about 200 ms) still toggles caps as normal. |
| Icon states | Three: **Idle**, **Recording** (rainbow border) and **Transcribing** (running border). See below. |
| Menu | **Open Window**, **Show Logs** and **Quit**. |

## Icon states

| State | When | Look |
|---|---|---|
| Idle | Nothing is happening. This is also the state while the model is unloaded. | Monochrome microphone. It is a macOS template image, so it follows a light or dark menu bar like the system icons do. |
| Recording | From the moment Caps Lock has been held past the tap threshold until it is released. | A smaller microphone inside a rounded **rainbow border** whose colours keep flowing around it. This tells you the mic is live. |
| Transcribing | From the release of Caps Lock until the text has been typed into the active app. | A smaller microphone inside a rounded border, with a bright segment running clockwise around it like a progress tracer. |

Flow:

```
Idle ──hold Caps Lock──▶ Recording (rainbow) ──release──▶ Transcribing ──text typed──▶ Idle
  ▲                                                                              │
  └──────────────────────── quick tap: toggles caps, no recording ───────────────┘
```

Notes:

- Loading the model on demand happens during Recording. Audio is buffered while
  the model loads, so the rainbow border appears as soon as you hold the key. No separate
  "loading" state is shown.
- Missing permissions (microphone, Input Monitoring or Accessibility) have no
  icon state of their own for now.

## Menu

Click the icon to open:

```
Open Window
Show Logs
───────────
Model ▸  NVIDIA Nemotron 3.5 Streaming
       ✓ NVIDIA Parakeet TDT 0.6B v3
         OpenAI Whisper large-v3-turbo
───────────
Quit Push to Talk
```

- **Open Window** shows the benchmark window and brings it to the front.
- **Show Logs** opens the log in Console.app, which updates live. The log is at
  `~/Library/Logs/Push to Talk/push-to-talk.log`. It holds each tap and hold, each
  recording and each transcript. The last session is kept as
  `push-to-talk.previous.log`.
- **Model** lists the models whose files are in `models/` and marks the one
  Caps Lock uses. Picking another applies from the next hold. The choice is
  saved in `~/Library/Application Support/Push to Talk/settings.json`. Hover an
  item to see how it produces live text.
- **Quit** stops recording, unloads the model and exits.

## Behaviour details

- The tap threshold of about 200 ms decides between a tap and a hold. A tap
  behaves like a normal Caps Lock press. A hold starts recording and the caps
  state does not change.
- The rainbow border must appear at the start of a hold. Any delay makes the indicator
  untrustworthy.
- If transcription fails, the icon returns to Idle. Error feedback is out of
  scope for this feature.
- The idle unload after 30 minutes does not change the icon.

## Out of scope for this feature

- Launch at login, choosing the model or language from the menu, and status text
  in the menu.
- Icon states for loading and for errors or missing permissions.

## Implementation notes

These notes are not decisions yet.

- Wails v2 (`v2.17.1`), which the app uses, has no built-in menu bar (status item)
  API. Options:
  - A small cgo/Objective‑C bridge to `NSStatusItem` that runs on the main thread
    Wails already owns. This is the most likely choice.
  - A Go systray library. Most of them want to run their own main loop, which
    conflicts with Wails.
  - Moving to Wails v3, which has a native system tray API.
- Hide the Dock icon with `LSUIElement = true` in `build/darwin/Info.plist`, or
  with `NSApplicationActivationPolicyAccessory` at runtime.
- Start with the window hidden (`StartHidden`). Set `HideWindowOnClose` so
  closing the window does not quit the app.
- To detect and suppress Caps Lock, use a `CGEventTap` on flags-changed events.
  This needs the Input Monitoring permission (and Accessibility for typing text
  later). Suppressing caps reliably may also need `hidutil` key remapping or
  resetting the caps state through IOKit. Prototype this first.

## How it is built

- **Menu bar icon**: `menubar_darwin.m` adds an `NSStatusItem` through cgo, on the
  main thread that Wails already runs. The icon is drawn by an `NSImageView`
  inside the status item's button, with a layer-backed view on top for the animated border. Idle is
  `mic.fill` as a template image. Recording and Transcribing show a 12 pt
  `mic.fill` inside a rounded border drawn with Core Animation:
  - Recording: a conic rainbow gradient masked to the border, turning once
    every 2 s.
  - Transcribing: a faint track in the menu bar's text colour, and a dash
    covering 30% of the border that laps clockwise every 1.1 s (an animated
    `lineDashPhase`).
  With Reduce Motion on, nothing moves: the rainbow stays still, and only the
  track is shown.
- **No Dock icon**: `LSUIElement` is set in both plists, and the activation
  policy is set to Accessory at startup, because Wails sets it to Regular on launch.
  The window starts hidden (`StartHidden`), and closing it only hides it
  (`HideWindowOnClose`).
- **Caps Lock**: macOS sends only one event per Caps Lock press, so a release
  can't be seen. When the app starts it remaps Caps Lock to F18 with
  `hidutil property --set '{"UserKeyMapping":...}'`. A `CGEventTap`
  (`capslock_darwin.m`) then swallows F18 down and up. When the app quits it sets
  `UserKeyMapping` back to empty. The remap is applied only after the event tap is
  running, so Caps Lock is never lost when the permission is missing.
- **Tap or hold**: `talkkey.go` decides. A press under 200 ms is a tap. The app
  toggles the caps state itself through `IOHIDSetModifierLockState`. A longer
  press is a hold and starts recording.
- **No lost first word**: the microphone starts on key down and the samples are
  buffered. If the press becomes a hold, that audio is the start of the recording.
  If it was a tap, the audio is thrown away.
- **Model for the hotkey**: the one picked in the Model menu. With nothing
  saved, it is Parakeet, or the first installed model if Parakeet is missing. Parakeet transcribes the sentence in progress again every 0.5 s.
  Complete words from that guess are typed as you speak, and a word is corrected
  if a later guess changes it. Parakeet can't be told the language, so it
  sometimes hears Brazilian Portuguese as Spanish. Whisper was the only model to
  get a test recording right.
- **The icon follows every recording**: it also shows the rainbow border for recordings started
  from the window.
- **Live overlay, finished phrases typed**: this follows Claude Code's voice
  mode (dimmed interim text, committed only at an endpoint) and Codex's realtime
  transcript (deltas in its own UI). Neither types guesses into another app.
  - While you hold Caps Lock, a small panel at the bottom centre of the focused
    screen (`overlay_darwin.m`) shows the finished phrases, then the current
    guess, dimmed. It is a non-activating panel that ignores the mouse, so it
    never takes focus from the app you are dictating into.
  - The app you are in only receives **finished phrases**. A phrase is finished
    when you pause for about 0.5 s. The phrase is typed once, as Unicode
    keystrokes (`typing_darwin.m`), and is never erased or edited
    (`livetyping.go`). When you release, the rest is typed and the overlay
    closes.
  - If the model later changes text that was already typed, the typed version
    stays and the log says so.
  - Recordings started from the window are not typed. The icon stays in
    Transcribing until the last phrase is typed.
- **Debugging**: each Caps Lock recording is saved as `last-recording.wav` next
  to the log, and the log shows its loudness every half second.
- **Permission**: the event tap needs **Accessibility**. The app asks for it once,
  then checks again every 2 s until it is granted.

Known limits:

- If the app crashes, Caps Lock stays mapped to F18 until the next launch or a
  reboot. To undo it by hand, run
  `hidutil property --set '{"UserKeyMapping":[]}'`.
- Any other `hidutil` UserKeyMapping is replaced while the app runs.
- The overlay updates about 0.5 to 1 s behind your voice, because Parakeet re-transcribes every 0.5 s.
- A phrase reaches your app only after you pause or release. If you speak
  without pausing, everything is typed at release, while the overlay still shows
  it live.
