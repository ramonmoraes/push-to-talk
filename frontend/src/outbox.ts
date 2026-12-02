import {
  ClearSentDeliveries, DiscardAllWaitingDeliveries, DiscardDelivery, Outbox, RetryAllDeliveries, RetryDelivery,
} from '../wailsjs/go/main/App';
import {main} from '../wailsjs/go/models';
import {ClipboardSetText, EventsOn} from '../wailsjs/runtime/runtime';

const ASK_AGAIN_BEFORE_DISCARDING_ALL_MS = 3000;
const REFRESH_COUNTDOWNS_EVERY_MS = 1000;

const byId = <T extends HTMLElement>(id: string) => document.getElementById(id) as T;
const dialog = byId<HTMLDialogElement>('outbox');
const list = byId<HTMLOListElement>('outbox-list');
const summary = byId<HTMLParagraphElement>('outbox-summary');
const empty = byId<HTMLParagraphElement>('outbox-empty');
const outcome = byId<HTMLParagraphElement>('outbox-outcome');
const retryAll = byId<HTMLButtonElement>('outbox-retry-all');
const discardAll = byId<HTMLButtonElement>('outbox-discard-all');
const clearSent = byId<HTMLButtonElement>('outbox-clear-sent');

let waiting: main.Delivery[] = [];
let countdownTimer = 0;
let discardAllArmedUntil = 0;

const esc = (s: string) => s.replace(/[&<>"]/g, (ch) => ({'&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;'}[ch]!));
const plural = (n: number, word: string) => `${n} ${word}${n === 1 ? '' : 's'}`;

function when(ms: number) {
  const date = new Date(ms);
  const sameDay = date.toDateString() === new Date().toDateString();
  const time = date.toLocaleTimeString([], {hour: '2-digit', minute: '2-digit'});
  return sameDay ? time : `${date.toLocaleDateString([], {day: 'numeric', month: 'short'})} ${time}`;
}

function inHowLong(ms: number) {
  const seconds = Math.max(0, Math.round((ms - Date.now()) / 1000));
  if (seconds === 0) return 'now';
  if (seconds < 60) return `in ${seconds} s`;
  return `in ${Math.round(seconds / 60)} min`;
}

function describe(d: main.Delivery) {
  const tried = d.attempts ? `${plural(d.attempts, 'attempt')} · ${esc(d.lastError)}` : 'not tried yet';
  const next = d.state === 'held'
    ? 'held until you retry it or save new webhook settings'
    : `next try ${inHowLong(d.nextAttemptMs)}`;
  return `<span class="state">${d.state === 'held' ? 'Held' : 'Retrying'}</span> · recorded ${when(d.createdMs)} · ${tried} · ${next}`;
}

function render() {
  list.innerHTML = waiting.map((d) => `
    <li class="outbox-item" data-id="${d.id}" data-state="${d.state}">
      <p class="outbox-text">${esc(d.message.Text)}</p>
      <p class="outbox-meta">${describe(d)}</p>
      <div class="outbox-actions">
        <button class="plain small" data-action="retry">Retry</button>
        <button class="plain small" data-action="copy">Copy</button>
        <button class="plain small" data-action="discard">Discard</button>
      </div>
    </li>`).join('');
  empty.hidden = waiting.length > 0;
  retryAll.disabled = discardAll.disabled = waiting.length === 0;
}

function say(text: string, tone: 'ok' | 'error' | '' = '') {
  outcome.textContent = text;
  outcome.dataset.tone = tone;
}

async function refresh() {
  try {
    const view = await Outbox();
    waiting = view.waiting ?? [];
    const {retrying, held, sent} = view.counts;
    summary.textContent = `${retrying} retrying · ${held} held · ${sent} sent and kept as history`;
    clearSent.textContent = sent ? `Clear sent (${sent})` : 'Clear sent';
    clearSent.disabled = sent === 0;
    render();
  } catch (err) {
    say(`${err}`, 'error');
  }
}

async function act(work: () => Promise<unknown>, done: string) {
  try {
    await work();
    say(done, 'ok');
  } catch (err) {
    say(`${err}`, 'error');
  }
  await refresh();
}

async function open() {
  say('');
  await refresh();
  if (!dialog.open) dialog.showModal();
  window.clearInterval(countdownTimer);
  countdownTimer = window.setInterval(render, REFRESH_COUNTDOWNS_EVERY_MS);
}

list.addEventListener('click', async (e) => {
  const button = (e.target as HTMLElement).closest('button');
  const id = Number(button?.closest('li')?.dataset.id);
  const delivery = waiting.find((d) => d.id === id);
  if (!button || !delivery) return;
  if (button.dataset.action === 'retry') await act(() => RetryDelivery(id), 'Retrying now.');
  if (button.dataset.action === 'copy') await act(() => ClipboardSetText(delivery.message.Text), 'Copied to the clipboard.');
  if (button.dataset.action === 'discard') await act(() => DiscardDelivery(id), 'Discarded.');
});

retryAll.addEventListener('click', () => act(RetryAllDeliveries, 'Retrying everything waiting.'));
clearSent.addEventListener('click', () => act(ClearSentDeliveries, 'Sent history cleared.'));
discardAll.addEventListener('click', async () => {
  const confirmedBySecondClick = Date.now() < discardAllArmedUntil;
  if (!confirmedBySecondClick) {
    discardAllArmedUntil = Date.now() + ASK_AGAIN_BEFORE_DISCARDING_ALL_MS;
    say(`Click Discard all again to delete ${plural(waiting.length, 'waiting dictation')}. This can't be undone.`, 'error');
    return;
  }
  discardAllArmedUntil = 0;
  await act(DiscardAllWaitingDeliveries, 'Everything waiting was discarded.');
});

byId<HTMLButtonElement>('outbox-close').addEventListener('click', () => dialog.close());
dialog.addEventListener('close', () => window.clearInterval(countdownTimer));
byId<HTMLButtonElement>('open-outbox').addEventListener('click', open);
EventsOn('outbox:open', open);
EventsOn('outbox', () => { if (dialog.open) refresh(); });
