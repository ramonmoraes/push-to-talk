# Wispr Flow compared with Push to Talk

Written 2026-11-30. Wispr Flow is the dictation app made by Wispr. It is not
OpenAI's Whisper model.

## How sure each claim is

Each claim below is labelled with its source:

- **[Docs]**: Wispr's official help center or blog. Most reliable.
- **[RE]**: one developer's investigation of Wispr Flow v1.4.752 (April 2026), from
  its logs and the app binary. Probably right, but not confirmed by Wispr.
- **[3P]**: reviews and a third-party UX write-up. Useful, but second-hand.
- **[Guess]**: my own inference. Nothing published confirms it.

Sources are listed at the end.

---

## 1. What using it feels like

1. **Hold the key.** On a Mac the default push-to-talk key is **Fn** [3P]. A short
   start sound plays [Docs/3P].
2. **The Flow Bar reacts.** A small floating pill sits at the bottom centre of the
   screen. It is always visible as a small idle bubble, which can be turned off. You
   can drag it to the left, right or bottom edge [Docs].
   - While you talk, **white vertical bars move with your voice level**, like a
     small live waveform [3P]. Zapier calls this the "recorder animation at the
     bottom of your screen".
   - **No words appear while you talk.** You only see that it is listening [3P, Docs blog].
3. **Let go.** The bars stop. There is no separate spinner or "thinking" state [3P].
   Within roughly 0.7 to 1.5 s the **whole cleaned-up text appears at once** in the
   field you were typing in [Docs target, RE measurements].
4. **The text is already polished.** Filler words ("um", "like") are gone, and
   punctuation and capitals are added. Corrections you make while speaking are
   applied: "coffee at 2, actually 3" becomes "coffee at 3". In chat apps the
   final period is dropped [3P].

Other ways to dictate:

- **Hands-free mode:** press `Fn + Space`, or double-tap Fn within 0.5 s, to start.
  Press again, or click ■ on the bar, to stop. Pressing again within 0.5 s of
  starting cancels the dictation [Docs]. "Hands-free" means you don't have to keep
  holding the key. You still press a key to start.
- **No wake word:** I found no way to start a dictation by voice alone. Every
  dictation starts with a key press or a click on the Flow Bar [Docs].
- **Cancel:** `Esc` throws the dictation away [Docs]. While you are dictating the
  app swallows Esc so it does not reach the app underneath [RE].
- **Very short recordings are dropped:** audio is only kept if you spoke for at
  least about 0.5 s [3P].
- **Scratchpad (`Opt+S`):** a window where you dictate and check the text before it
  goes anywhere [3P].

Wispr Flow does **not** support Caps Lock as the talk key [3P]. That is the key we
chose, so the design in [menu-bar.md](menu-bar.md) has to handle the Caps Lock
problems that Wispr avoids.

---

## 2. How it works inside

### App structure [RE]

- An **Electron** app (a web UI shell) with a small **Swift helper process** for
  low-level macOS work. The two talk to each other with JSON messages over
  stdin/stdout.
- The helper runs a **`CGEventTap`**, a hook that sees every key event. It can also
  *block* events: that is how Esc is swallowed. It can update the shortcuts while
  running.
- It is not sandboxed. It needs the **Accessibility** permission [Docs], and
  probably Input Monitoring for the event tap [Guess].

This is the same split we are planning: Go and Wails for the app, a small native
bridge for the menu bar icon and the key hook.

### Audio: streamed while you speak [RE]

- When you press the key, the app opens a **gRPC stream to the server**. A gRPC
  stream is a connection that stays open while data flows both ways.
- Audio is compressed with **Opus** and sent **while you talk**, not uploaded
  after you let go. The log line "Final audio received, ending gRPC stream" marks
  the end.
- "Context" is also sent during the dictation (see below).
- **Why stream if no text appears live?** The server can start recognising speech
  early, so the end-of-speech delay only covers the last few hundred
  milliseconds of audio plus the cleanup step [Guess, but consistent with the
  700 ms target].
- **Long dictations** are handled in several parts. If the connection drops, the
  audio left over is transcribed afterwards. Processing can take up to 5 minutes [Docs].
  The exact chunk size and how silence is detected (VAD, voice activity detection)
  are not published.

### Recognition, then an LLM cleanup step

| Stage | What it does | Source |
|---|---|---|
| Speech recognition (ASR) | Cloud model on Baseten. About **0.21 s** of inference per dictation. | RE |
| Context | App name and bundle id, page URL, text near the cursor read through Accessibility (~336 ms to collect), the text box contents, and your dictionary. | RE |
| Proper-noun extraction | A separate LLM call (`/llm/extract_asr_words`, ~750 ms) finds names in the context so the recogniser spells them right. | RE |
| LLM formatting | A fine-tuned Llama model (reported to run on Baseten) cleans the raw transcript into finished text, using the Style for the current app. | 3P |
| Latency target | **≤ 700 ms** from end of speech to text: about 200 ms recognition, 200 ms LLM and 200 ms network. | Docs blog |

Wispr's blog states the main design idea: plain speech recognition "transcribes
and streams in real time". Flow instead **waits, understands, then writes** what
you *meant*. That is why it gives up live text on screen.

**Context-conditioned ASR** [Docs blog]: the recogniser gets hints from what is
on screen. If an email you are replying to mentions "Thiago", it spells "Thiago"
correctly.

### Inserting the text: clipboard and paste, not typing

[Docs] *"On Mac and Windows, Flow pastes text using the clipboard."*

Steps, put together from [Docs] and [RE]:

1. Save the current clipboard, every format on it ("Restoring clipboard contents
   with 4 types" [RE]). It waits up to 1 s for slow apps to hand over their
   clipboard data.
2. Put the dictated text on the clipboard. It is marked as *sensitive*, so
   clipboard managers do not save it.
3. Simulate **Cmd+V** through the helper's `SimulateKeyPress`.
4. After about 7 s, put the old clipboard back. If you copied something else in the
   meantime, your new copy is kept. Files, PDF, RTFD and sound data are **not**
   restored on Mac.
5. If pasting fails, the transcript stays on the clipboard. `Ctrl+Cmd+V` pastes the
   last transcript again.

**Why paste instead of simulating each keystroke?** [Guess] Pasting is
instant for long text. It works the same on any keyboard layout: typing key by key
breaks on non-QWERTY layouts, and Wispr has a help article about exactly that. It
also handles accents like "ç" and "ã" and emoji, and other apps' autocomplete does
not fight it. The cost is a brief change to your clipboard.

**Command Mode** also uses copying: `GetSelectedTextViaCopy` [RE] reads your
selection by sending Cmd+C.

### Privacy (author's findings, unverified) [RE]

- Local history in SQLite: audio, Accessibility text, and **screenshots** columns.
- An upload to `/history/upload` runs every hour, even with sharing turned off
  ("only metadata").
- Telemetry goes to PostHog, Sentry, Segment and Datadog.
- Two keyboard bugs were seen: 145 spacebar presses swallowed, and a modifier key
  stuck down. These are the risks of an active event tap, and **we have the same
  risk with Caps Lock**.

---

## 3. Features Wispr Flow has and Push to Talk doesn't

What Push to Talk has today: a Wails benchmark window, three local models
(Nemotron with true streaming, Parakeet, Whisper turbo), live partial text in
that window, EN/pt-BR/auto language, on-demand model loading with a 30-minute
idle unload, and memory and CPU stats. The design for the menu bar icon and
Caps Lock is written ([menu-bar.md](menu-bar.md)) but not built.

| Feature | Wispr Flow | Push to Talk | Notes for us |
|---|---|---|---|
| Global hotkey, hold to talk | Fn | Designed (Caps Lock), not built | Core gap. |
| Insert text into the active app | Clipboard paste with restore | ❌ | Core gap. Copy their approach. |
| Always-on background app | Flow Bar + Electron | Designed (menu bar), not built | |
| Recording indicator | Floating bar with live level bars | Designed: red menu bar icon | A live level indicator would be a nice next step. `Recorder.Level()` already exists. |
| Start sound | ✅ | ❌ | Cheap to add. |
| Cancel with Esc | ✅ | ❌ | Needs the event tap. |
| Hands-free (toggle) mode | Fn+Space, double-tap | ❌ | |
| Drop very short recordings | ~0.5 s minimum | Partly (tap under ~200 ms toggles caps) | |
| LLM cleanup (fillers, self-corrections, punctuation) | ✅ cloud LLM | ❌ | Could use a small local LLM. Raw recogniser output is less polished. |
| Styles per app (formal or casual) | ✅ English only | ❌ | Needs an LLM. |
| Context from the screen (Accessibility text, URL) | ✅ | ❌ | Privacy-sensitive. Could stay local. |
| Personal dictionary, learns from corrections | ✅ | ❌ | Local version: hotwords or a replacement list. sherpa-onnx supports hotwords for some models. |
| Snippets (spoken shortcut → saved text) | ✅ | ❌ | Easy: a replacement table. |
| Command Mode (edit selection by voice) | ✅ paid | ❌ | Needs an LLM. |
| History, copy or paste last transcript again | ✅ | ❌ | Easy, and a safety net if pasting fails. |
| Scratchpad | ✅ | Benchmark window is close | |
| Whisper mode (quiet speech) | ✅ | ❌ | Mic gain or VAD tuning. |
| Languages | 100+, one per dictation | EN + pt-BR (auto) | Fine for us. |
| Mobile, Windows, sync | ✅ | ❌ | Out of scope. |
| **Offline / local** | ❌ needs internet | ✅ | **Our main advantage.** |
| **Privacy** | Audio, screenshots, uploads | Nothing leaves the Mac | **Our advantage.** |
| **Live text while speaking** | ❌ on purpose | ✅ Nemotron streaming | We could show it in a small overlay, then paste at the end. |
| Cost | Subscription | Free | |

---

## 4. Lessons for our design

1. **Insert text with clipboard and Cmd+V, and restore the clipboard.** Save every
   clipboard type, mark our item as transient or concealed, and restore it after a
   delay unless the user copied something new. Keep a "paste last transcript"
   shortcut as a fallback.
2. **Paste once at the end**, even though we can stream. Typing live into another
   app means correcting text that is already on screen, which breaks easily.
   Showing live text in our own overlay is safe.
3. **Budget about 700 ms from release to text.** That is Wispr's target, including
   the network. A local model with a warm start can beat it. A cold load does not,
   which is why audio is buffered while the model loads.
4. **Stream audio into the model while recording**, so only the last part needs
   decoding on release. Nemotron streaming already does this. For Parakeet and
   Whisper, the "lock in at each pause" approach gives the same benefit.
5. **The key hook is the riskiest part.** Wispr's own users saw swallowed and stuck
   keys. Keep the event tap tiny and always pass through events we don't own. Add a
   watchdog in case macOS disables the tap.
6. **The polish comes from the LLM step**, not from the recogniser. If we want the
   same "zero edit" output, the next big feature after typing into apps is local
   cleanup. That could be a small on-device LLM, or a rules pass for fillers and
   punctuation.

---

## Sources

- Wispr docs: [What to expect: accuracy and limitations](https://docs.wisprflow.ai/articles/4048537120), [Fix text not pasting](https://docs.wisprflow.ai/articles/7971211038-fix-text-not-pasting-after-dictation), [Use Flow hands-free](https://docs.wisprflow.ai/articles/6391241694-use-flow-hands-free), [Move and dock the Flow Bar](https://docs.wisprflow.ai/articles/1790396454-move-and-dock-the-flow-bar-on-desktop), [Non-QWERTY layouts](https://docs.wisprflow.ai/articles/1621472516-flow-fails-to-detect-text-fields-or-inserts-incorrectly-on-non-qwerty-keyboard-layouts), [Features](https://wisprflow.ai/features)
- Wispr blog: [Technical challenges](https://wisprflow.ai/post/technical-challenges), [Designing a natural voice interface](https://wisprflow.ai/post/designing-a-natural-and-useful-voice-interface)
- Investigation of the app: [Inside Wispr Flow: keyboard handling and data collection](https://www.wensenwu.com/thoughts/wispr-flow-investigation)
- Third-party: [Wispr Flow UX reference](https://cdn.jsdelivr.net/npm/@agent-native/core@0.124.6/corpus/templates/clips/desktop/design-refs/wispr-ux.md), [Zapier review](https://www.zapier.com/blog/wispr-flow), [tl;dv review](https://tldv.io/blog/wisprflow/), [eesel overview](https://eesel.ai/blog/wispr-flow-overview), [whispr-bro design spec](https://github.com/Micaxes/whispr-bro/issues/1)
