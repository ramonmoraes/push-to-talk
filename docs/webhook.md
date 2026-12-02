# Webhook hotkey

Holding the webhook key records exactly like holding Caps Lock: same model (the one picked in the Model menu), same live overlay, same buffered first word. The only difference is where the transcript goes. Nothing is typed. When the last words are transcribed, one HTTP request carries the whole transcript.

![Configure Endpoint form with a successful test](screenshots/window-webhook.png)

![Overlay showing Sending, Sent and Not sent after release](screenshots/webhook-overlay.png)

## The key

- **Choices**: Off, the right-hand modifiers (Option, Command, Control, Shift) and F13 to F20 except F18. F18 is left out because Caps Lock is remapped to it. The left-hand modifiers are left out because they are in every shortcut.
- **One event tap for both keys**: `capslock_darwin.m` now also listens to `kCGEventFlagsChanged`. A right-hand modifier is told apart from the left one by its device-dependent flag bit (`0x40` for Right Option, `0x10` Right Command, `0x2000` Right Control, `0x04` Right Shift).
- **Function keys are swallowed**, like F18. **Modifiers are not**, so the front app still sees them and shortcuts keep working.
- **Shortcuts don't record**: a key pressed while the modifier is down sends `talkKeyUsedInAShortcut`. Before the 200 ms hold threshold, that ends the gesture like a tap: the warm microphone is thrown away. After the threshold, the recording goes on, so a stray key can't cut you off mid-sentence.
- **One recording at a time**: holding the webhook key while a Caps Lock recording is still finishing does nothing, as with Caps Lock itself.

## The request

- Configured in the window (**Configure Endpoint…** opens it): method (POST, PUT, PATCH, GET, DELETE), URL, headers one per line as `Name: value`, body and timeout (1 to 300 s, default 10 s).
- URL, header values and body are Go `text/template`s over `WebhookMessage`: `ID` (the same on every retry of one dictation, for an `Idempotency-Key` header), `Text`, `Language` (`en`/`pt` when the model reports it), `Model`, `AudioSeconds`, `RecordedAt` (RFC 3339). Extra functions: `json`. Built in: `urlquery`, `printf`, `html`, `js`.
- Saving renders every template once with sample values, so a typo or an unknown field is refused at save time, not when you dictate.
- Any 2xx reply means sent. Anything else goes to the outbox below; the overlay shows a short reason for 5 s and the log keeps the first 500 bytes of the reply.
- The request is sent in the background while the menu bar icon returns to idle, so a slow endpoint never blocks the next dictation. The overlay keeps the outcome only while no newer recording has taken it over.
- An empty transcript is not sent.

## The outbox

![Outbox with two dictations retrying and one held](screenshots/window-outbox.png)

Every dictation for the webhook is a row in `webhook_deliveries`, in `push-to-talk.sqlite` next to `settings.json` (mode `0600`, because it holds what you said). The row is written **before** the first attempt, so quitting or crashing mid-send loses nothing.

| State | Got there by | Leaves when |
|---|---|---|
| `retrying` | just recorded; or no answer, timeout, 408, 425, 429, 5xx | the next attempt succeeds or is refused |
| `held` | any other non-2xx, no URL, a template that fails | you press Retry, or save the webhook settings |
| `sent` | a 2xx reply | you press Clear sent |

- **One worker, oldest first.** `outboxworker.go` sends one row at a time. If a row fails in a way that means the server is down, the round stops, so a dead server is asked once per round, not once per row. A held row does not stop the round.
- **Back-off** after attempt 1, 2, 3, 4, 5+: 30 s, 1 min, 2 min, 5 min, 30 min. A `Retry-After` header (seconds or a date, up to 24 h) is honoured when it is longer.
- **Retries use the settings as they are now.** The row keeps the transcript, not the request, so fixing a token or URL fixes everything queued. Saving the settings moves every held row back to retrying.
- **The worker wakes** on a new dictation, on any Outbox action, at the next due attempt, and at least once a minute, because timers don't run while the Mac sleeps.
- **Overlay only for the first attempt.** Run numbers restart at each launch, so a retry of yesterday's run 3 must not write over today's run 3. Retries show up in the log, the Outbox and the menu bar dot.
- **Cleaning up**: Discard deletes a waiting row, Discard all deletes every waiting row (click twice), and Clear sent deletes the sent history. The database is plain SQLite, so `sqlite3 push-to-talk.sqlite` works for anything else.
- **Schema changes** are numbered migrations in `schemaMigrationsInOrder`, tracked with `PRAGMA user_version`. Add one to the end; never edit one that has shipped.
- **If the database can't be opened**, the log says so and each dictation is sent once without being kept, as before.

## Where it is stored

`settings.json` in `~/Library/Application Support/Push to Talk/` gains `webhookHotkey` and `webhook`. Queued and sent dictations are in `push-to-talk.sqlite` in the same folder. Headers often hold tokens, so the file is written with mode `0600`. Earlier saves rewrote the whole file with only the model; now every change reads the file, changes one field and writes it back.

## Known limits

- With a modifier as the key, every press of it starts the microphone for a moment (the orange dot flashes), because recording starts on key down so the first word is not lost.
- The hotkey is picked from a fixed list rather than recorded from any key combination.
