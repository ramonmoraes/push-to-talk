import {SaveWebhookSettings, SendTestToWebhook, WebhookSettings} from '../wailsjs/go/main/App';
import {main} from '../wailsjs/go/models';
import {EventsOn} from '../wailsjs/runtime/runtime';

type Header = {name: string; value: string};

const byId = <T extends HTMLElement>(id: string) => document.getElementById(id) as T;
const dialog = byId<HTMLDialogElement>('webhook');
const form = byId<HTMLFormElement>('webhook-form');
const method = byId<HTMLSelectElement>('webhook-method');
const url = byId<HTMLInputElement>('webhook-url');
const headers = byId<HTMLTextAreaElement>('webhook-headers');
const body = byId<HTMLTextAreaElement>('webhook-body');
const timeout = byId<HTMLInputElement>('webhook-timeout');
const hotkey = byId<HTMLParagraphElement>('webhook-hotkey');
const outcome = byId<HTMLParagraphElement>('webhook-outcome');
const testButton = byId<HTMLButtonElement>('webhook-test');

const headerLines = (list: Header[] | null) => (list ?? []).map((h) => `${h.name}: ${h.value}`).join('\n');

function parsedHeaders(text: string): Header[] {
  return text.split('\n').map((line) => line.trim()).filter(Boolean).map((line) => {
    const colon = line.indexOf(':');
    const hasNoValue = colon < 0;
    return hasNoValue
      ? {name: line, value: ''}
      : {name: line.slice(0, colon).trim(), value: line.slice(colon + 1).trim()};
  });
}

function configFromForm() {
  return main.WebhookConfig.createFrom({
    url: url.value.trim(),
    method: method.value,
    headers: parsedHeaders(headers.value),
    body: body.value,
    timeoutSeconds: Number(timeout.value) || 0,
  });
}

function say(text: string, tone: 'ok' | 'error' | '' = '') {
  outcome.textContent = text;
  outcome.dataset.tone = tone;
}

function describe(result: main.WebhookResult) {
  const reply = result.response ? `\n${result.response}` : '';
  return `${result.statusText} in ${result.ms} ms${reply}`;
}

async function open() {
  const settings = await WebhookSettings();
  method.innerHTML = settings.methods.map((m: string) => `<option>${m}</option>`).join('');
  method.value = settings.config.method;
  url.value = settings.config.url;
  headers.value = headerLines(settings.config.headers);
  body.value = settings.config.body;
  timeout.value = String(settings.config.timeoutSeconds);
  hotkey.textContent = settings.hotkey === 'Off'
    ? 'Pick a key in the menu bar under Send to Webhook › Hold to Send, then hold it to talk. The text is sent here instead of typed.'
    : `Hold ${settings.hotkey} to talk. When you let go, the text is sent here instead of typed. Change the key in the menu bar under Send to Webhook.`;
  say('');
  if (!dialog.open) dialog.showModal();
  url.focus();
}

form.addEventListener('submit', async (e) => {
  e.preventDefault();
  try {
    await SaveWebhookSettings(configFromForm());
    dialog.close();
  } catch (err) {
    say(`${err}`, 'error');
  }
});

testButton.addEventListener('click', async () => {
  testButton.disabled = true;
  say('Sending…');
  try {
    say(`Sent · ${describe(await SendTestToWebhook(configFromForm()))}`, 'ok');
  } catch (err) {
    say(`Not sent: ${err}`, 'error');
  } finally {
    testButton.disabled = false;
  }
});

byId<HTMLButtonElement>('webhook-cancel').addEventListener('click', () => dialog.close());
byId<HTMLButtonElement>('open-webhook').addEventListener('click', open);
EventsOn('webhook:configure', open);
