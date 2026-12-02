# Push to Talk

Hold **Caps Lock**, speak, let go, and your words are typed into whatever app you are in.

Push to Talk is a macOS menu bar app for dictation in **English and Brazilian Portuguese**. Speech recognition runs entirely on your Mac with open models through [sherpa-onnx](https://github.com/k2-fsa/sherpa-onnx). No audio leaves the machine.

![Menu bar icon states and the live overlay](docs/screenshots/menu-bar-flow.png)

## How it works

1. **Hold Caps Lock** for longer than about 200 ms. The menu bar icon gets a turning rainbow border: the microphone is live. A quick tap still toggles caps as usual.
2. **Speak.** A floating overlay shows the text as you talk. Finished phrases are white and the current guess is dimmed. The overlay never takes focus, so you keep typing where you were.
3. **Pause or let go.** Finished phrases are typed into the active app once. While the last words are transcribed, a runner laps the icon's border. Then it goes back to idle.

The model loads when you first hold the key and unloads after 30 minutes without use, so it only takes memory while you dictate.

## Send to a webhook

A second hotkey sends what you say to an HTTP endpoint instead of typing it.

1. In the menu bar, pick a key under **Send to Webhook › Hold to Send**: Right Option, Right Command, Right Control, Right Shift, or F13 to F20 (F18 is taken by Caps Lock).
2. Choose **Send to Webhook › Configure Endpoint…** and set the method, URL, headers, body and timeout. **Send test** posts a sample sentence with the form as it is, before you save.
3. Hold the key and speak. The overlay shows the text live. When you let go, the transcript is sent once and the overlay says **Sent ✓** or why it was not sent.

![Configure Endpoint form with a successful test](docs/screenshots/window-webhook.png)

![Overlay showing Sending, Sent and Not sent after release](docs/screenshots/webhook-overlay.png)

The URL, header values and body are [Go templates](https://pkg.go.dev/text/template) with `{{.ID}}`, `{{.Text}}`, `{{.Language}}`, `{{.Model}}`, `{{.AudioSeconds}}` and `{{.RecordedAt}}`. Use `{{json .Text}}` inside JSON and `{{urlquery .Text}}` inside a URL. The default body is `{"text": {{json .Text}}}` with `Content-Type: application/json`.

**Nothing you say is lost when the endpoint is down.** Every dictation is written to a SQLite database before it is sent (`~/Library/Application Support/Push to Talk/push-to-talk.sqlite`). If the server is unreachable, times out, or answers 5xx or 429, the dictation is retried in the background after 30 s, 1 min, 2 min, 5 min, then every 30 min. Any other 4xx is held until you change the webhook settings or retry it. **Send to Webhook › Outbox…** lists what is waiting, with Retry, Copy and Discard, and lets you clear the history of what was sent. An orange dot on the menu bar icon means something is waiting. `{{.ID}}` stays the same across retries, so the server can ignore a duplicate.

![Outbox with two dictations retrying and one held](docs/screenshots/window-outbox.png)

A modifier key still works in shortcuts: pressing another key while it is down cancels the recording. Settings, headers included, are kept in `~/Library/Application Support/Push to Talk/settings.json`, readable only by you.

## Models

Pick the Caps Lock model from the menu bar icon (**Model ▸**).

| Model | How live text works | Notes |
|---|---|---|
| NVIDIA Nemotron 3.5 Streaming | True streaming, text appended every 560 ms | In Auto it runs an English and a Portuguese pass and keeps the more confident one |
| NVIDIA Parakeet TDT 0.6B v3 | Re-transcribes the sentence every 0.5 s and locks it in at each pause | Can't be told the language, so it may hear Portuguese as Spanish |
| OpenAI Whisper large-v3-turbo | Re-transcribes the sentence every 1.5 s and locks it in at each pause | |

## Compare the models side by side

**Open Window** in the menu opens a benchmark window. It records once and runs every model on the same audio, showing load time, memory, how soon the first words appeared and how much compute each one used.

| Recording | Done |
|---|---|
| ![Benchmark window while recording](docs/screenshots/window-recording.png) | ![Benchmark window after a run](docs/screenshots/window-done.png) |

## Install

Push to Talk runs on macOS 11 or later, on Apple Silicon and Intel. It does not run on Windows or Linux yet.

### From a release

1. Download `push-to-talk-<version>-macos-universal.zip` from [Releases](../../releases) and unzip it into `/Applications`.
2. The app is not notarized, so clear the download quarantine before the first launch:
   ```sh
   xattr -dr com.apple.quarantine /Applications/push-to-talk.app
   ```
3. The speech models (about 2.3 GB) are not in the download. Clone this repository and run `make download-models`, then link them where the app looks:
   ```sh
   mkdir -p ~/Library/Application\ Support/Push\ to\ Talk
   ln -s "$PWD/models" ~/Library/Application\ Support/Push\ to\ Talk/models
   ```
4. Open the app and grant **Microphone**, **Input Monitoring** (to read Caps Lock) and **Accessibility** (to type the text) when macOS asks.

### From source

You need Go, Node.js and the [Wails](https://wails.io) CLI.

```sh
make install
```

This downloads the models into `./models`, builds the app, copies it to `/Applications` and links `~/Library/Application Support/Push to Talk/models` to `./models`, so nothing is downloaded twice.

## Development

| Command | What it does |
|---|---|
| `make dev` | Run with live reload |
| `make build` | Build `build/bin/push-to-talk.app` |
| `make install` | Build and install to `/Applications` |
| `make test` | Run the Go tests |
| `make download-models` | Fetch the models into `./models` |
| `make reset-permissions` | Forget Accessibility and Input Monitoring grants from older builds |

Every command takes `MODELS=nemotron,parakeet,whisper` (default: all) to limit which models are downloaded and offered.

### Settings

| Variable | Default | What it does |
|---|---|---|
| `PTT_MODELS_DIR` | found automatically | Folder that holds the models |
| `PTT_MODEL_TTL` | `30m` | How long an idle model stays in memory |
| `PTT_MODELS` | build-time choice | Which models the app offers |

Without `PTT_MODELS_DIR`, the app looks for `models` in the working directory, then in any folder above the app, then in `~/Library/Application Support/Push to Talk/models`.

## Releasing

Push a tag like `v1.2.3`, or run the **Release** workflow with a version. It builds a universal macOS app, bundles the sherpa-onnx libraries into it, and publishes it on the release page.

## Design notes

- [Menu bar app and recording indicator](docs/menu-bar.md)
- [Floating overlay with live voice feedback](docs/overlay.md)
- [Webhook hotkey](docs/webhook.md)
- [Wispr Flow compared with Push to Talk](docs/wispr-flow-comparison.md)
