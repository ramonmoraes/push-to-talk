# Floating overlay with live voice feedback

Status: proposal written on 2026-11-30. Not built yet.

## Goal

Replace "look at a tiny icon in the menu bar" with feedback that feels alive. A
small floating pill appears near the bottom of the screen while you dictate. Its
bars and rainbow glow react to your voice, it shimmers while the text is being
transcribed, and it fades out when the text is pasted.

The inspiration is two products:

- **Wispr Flow's Flow Bar:** white level bars on a dark pill at the bottom of the
  screen. See [wispr-flow-comparison.md](wispr-flow-comparison.md).
- **Apple Intelligence / Siri:** a moving multicolour (rainbow) glow.

Both are built the same way, so this design combines them: a dark pill with level
bars and a rainbow glow around it.

## Why the current feedback feels bad

1. **Wrong place.** The only signal is a 15 pt icon in the menu bar. Your eyes are
   on the text field you are dictating into, often more than 1000 px away.
2. **It does not react to you.** The icon is red or it is not. You cannot tell if
   the mic hears you, if it uses the right mic, or if you are too quiet. Most of
   Wispr's "I hear you" feeling comes from this reaction.
3. **Transcribing looks disabled.** The icon at 35% opacity is how macOS draws
   items that are unavailable. It reads as "broken", not "working".
4. **No motion.** States switch instantly. Nothing links "I let go" to "the text
   appeared".
5. **No sound.** You have to look to know anything happened.

## The experience

| Moment | What you see | Timing |
|---|---|---|
| Caps Lock down, still under the 200 ms tap threshold | Nothing, or a faint dot fading in to 20% | Only if it does not distract on normal Caps Lock taps |
| It becomes a hold (Recording) | The pill springs in at the bottom centre: scale 0.6 → 1 with a small overshoot. A soft tick plays. The rainbow edge starts to turn. | Visible within one frame of the 200 ms threshold |
| Speaking | The bars follow your voice. The glow gets brighter, wider and faster when you speak louder, and settles into a slow dim swirl when you pause. | 60 fps. Rises in about 30 ms, falls in about 150 to 250 ms. |
| Silent while holding | The bars flatten into a gently breathing line, so it is still clearly live | |
| Release (Transcribing) | The bars fold into three dots or a short line. The glow becomes a fast shimmer across the pill. It should look like thinking, not dimmed. | Until the paste |
| Text pasted | A short brighter flash, then the pill shrinks and fades out | About 250 ms |
| Nothing heard, or an error | The pill turns grey, shakes sideways briefly, then fades | About 400 ms |

Optional, and something Wispr cannot do: show the **live partial text** from
Nemotron inside the pill while you talk. The app already streams it as
`LiveEvent`s. The pill is a safe place for text that is still changing. The final
text is still pasted once at the end.

## Design

### 1. A native floating panel, not a Wails window

Wails v2 gives us one webview window, and that window can take keyboard focus. If
the overlay takes focus, **Cmd+V pastes into the overlay instead of the user's
app**. So the overlay is a native `NSPanel`, built through cgo in
`overlay_darwin.m`, `overlay_darwin.h` and `overlay_darwin.go`, the same way as
`menubar_darwin.m`.

Panel settings:

| Setting | Value | Why |
|---|---|---|
| Style mask | `NSWindowStyleMaskNonactivatingPanel \| NSWindowStyleMaskBorderless` | Never activates our app |
| `canBecomeKeyWindow` | `NO` | Never takes keyboard focus, so the paste lands in the right app |
| `ignoresMouseEvents` | `YES` | Clicks go through to the app underneath |
| `backgroundColor`, `opaque`, `hasShadow` | clear, `NO`, `NO` | The glow acts as the shadow |
| `level` | `NSStatusWindowLevel` | Above normal windows |
| `collectionBehavior` | `canJoinAllSpaces \| fullScreenAuxiliary \| stationary \| ignoresCycle` | Shows on every Space and over full-screen apps, and stays out of Cmd+Tab and Mission Control |
| Position | Centred, about 80 px above the bottom of the screen's `visibleFrame` | Clears the Dock |
| Screen | The screen with the mouse, or better, the screen of the focused window. Checked again on every show. | Works with several monitors |

Create the panel once at startup. Show and hide it; do not rebuild it.

### 2. Drawing it with Core Animation

Core Animation runs on the GPU, needs no new dependency and fits the existing
Objective‑C bridge. Metal is more than this needs. A webview in the panel would
cost about 30 to 50 MB and add delay when it first appears.

Layers, from back to front:

1. **Glow:** a `CAGradientLayer` with `type = kCAGradientLayerConic` and about six
   colours: pink → orange → yellow → green → cyan → violet → pink. It is masked to a
   rounded rectangle a little larger than the pill and blurred with
   `CIGaussianBlur` in `layer.filters`, which needs `layerUsesCoreImageFilters = YES`.
   A repeating `CABasicAnimation` on `transform.rotation.z` makes it turn.
2. **Rainbow edge:** the same conic gradient, masked by a `CAShapeLayer` stroke
   about 1.5 px wide. This gives a crisp coloured border.
3. **Pill body:** `NSVisualEffectView` with the `.hudWindow` material, or a plain
   black fill at 85%.
4. **Bars:** 9 to 15 `CALayer`s. The middle bars are weighted taller with a small
   bell curve, so it looks like a voice and not a music equaliser.

How the voice level moves the glow:

| Property | Silence | Loud speech |
|---|---|---|
| Glow opacity | 0.35 | 1.0 |
| Glow size (blur radius, inset) | Small | Large, so the glow "breathes out" |
| Rotation | About 6 s per turn | About 1.5 s per turn. Change the layer's `speed`, do not restart the animation. |

While transcribing, the glow is at full brightness with a fixed fast rotation, and
a highlight sweeps across the pill (an animated `startPoint` and `endPoint` on a
linear gradient mask).

A **display link** drives the frames: `NSView.displayLink` on macOS 14 and later,
otherwise `CVDisplayLink`. On each frame it reads the latest level and sets the
layer values inside `[CATransaction setDisableActions:YES]`. **The display link
stops while the pill is hidden**, so it uses no CPU or battery when idle.

If `NSWorkspace.accessibilityDisplayShouldReduceMotion` is on, there is no rotation
and no shimmer. The pill keeps a still gradient and the bars.

### 3. A better voice level from Go

Today `Recorder.Level()` holds the RMS of the latest Core Audio chunk, and
`pumpMicrophoneIntoRecording` sends it once per `pollInterval`. That works for a
meter in the window, but not for smooth motion. Changes:

- **Perceptual scale.** Raw RMS is linear, so normal speech sits around 0.01 to 0.1
  and looks dead. Convert to dBFS (`20·log10(rms)`), map about −55 dB → 0 and
  −15 dB → 1, and clamp.
- **Noise gate.** Fan and room noise rest at exactly zero.
- **Fast rise, slow fall.** The level rises quickly so speech feels instant, and
  falls slowly so the bars glide down instead of flickering. This one change gives
  most of the polished feel.
- **Bar shape.** Keep a short history of recent chunk levels and scroll it through
  the bars, like Wispr. A small FFT into about nine bands, like Siri, is an option
  for later. The history is simpler and looks good.
- **Hand-off to the overlay.** Go does not `dispatch_async` to the main thread for
  each value. Go stores the level in a C `_Atomic float` through a small setter
  such as `pttOverlaySetVoiceLevel(float)`, and the display link reads it on each
  frame.

All of the level logic stays in Go, in a pure `levelmeter.go` with tests, for
example `TestSilenceRestsAtZeroAfterNoiseGate` and `TestLevelFallsSlowerThanItRises`.
The Objective‑C side only draws.

### 4. Connecting to the existing states

The state changes already happen in the right places in `app.go`. Each
`showIndicator(...)` call updates both the menu bar icon and the overlay:

| Where | Overlay state |
|---|---|
| `startRecording` | Recording. Only for Caps Lock recordings (`pasteTranscriptIntoFrontApp`). Recordings from the benchmark window do not show the pill. |
| `StopRecording` | Transcribing |
| End of `loadInPriorityOrderAndStream` | Pasted, Nothing heard or Failed |

For the last row, `pasteTranscriptIfAsked` has to return what happened, so the
overlay knows which ending to play.

Cold model load: recording carries on while the model loads. The glow could be a
little cooler or slower until `LiveListening`, as a quiet "still waking up" hint.
This is an open question, because [menu-bar.md](menu-bar.md) currently says there
is no loading state.

The menu bar icon also changes: Transcribing uses an animated SF Symbol effect,
such as variable colour or pulse, instead of 35% opacity, so it no longer looks
disabled.

### 5. Sound

- A short soft tick when the hold is confirmed. An optional tick after the paste.
  Use `NSSound` with a small bundled `.aiff`, loaded at startup so it plays without
  delay.
- **Problem:** the start tick plays while the mic is recording, so it ends up in
  the audio. Whisper in particular can turn noise like that into made-up words
  such as "Thank you." Either keep the tick very short and quiet (under 80 ms, high
  pitch), or drop the first ~100 ms of audio after the tick. Test this with each
  model.
- A menu item turns sounds off.

### 6. Edge cases

- **Secure input** (password fields): the paste is blocked. Show the error ending,
  not a fake success.
- **Several monitors and Spaces:** handled by the collection behaviour and by
  choosing the screen on every show.
- **Holding again during the fade-out:** reverse the animation from where it is.
  Do not start again from nothing.
- **Light menu bar or light wallpaper:** a dark pill with a coloured glow is
  readable on both. That is why Wispr and Siri use one.
- **Energy:** no display link and no running animations while hidden. Check with
  the process stats the app already publishes that idle CPU stays at about 0%.

## Plan

| Step | Work | Estimate |
|---|---|---|
| 1 | `levelmeter.go` and tests: dB mapping, noise gate, rise and fall, history | Half a day |
| 2 | `overlay_darwin.*`: non-activating panel with a still pill, shown and hidden on the three states. Check that the paste still goes to the right app. | Half a day |
| 3 | Bars driven by the display link and the shared level | Half a day |
| 4 | Rainbow glow: conic gradient, blur, rotation that follows the voice, transcribing shimmer, spring in and out, Reduce Motion | 1 to 2 days, mostly tuning by eye |
| 5 | Endings (pasted, nothing heard, error) and the animated menu bar icon | Half a day |
| 6 | Sounds and the mic-bleed test | Half a day |
| 7 | Optional: live partial text in the pill | Half a day |

The risky steps are step 2, where taking focus would break the paste, and step 4,
where the feel depends on tuning. The rest is wiring that already has a place in
the code.

## Open questions

- Show a faint dot during the first 200 ms, before we know it is a hold?
- Show a cool "still loading" glow during a cold model load?
- Show live partial text in the pill?
- Play a sound at the end as well as the start?
