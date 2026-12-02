import './style.css';
import './webhook';
import './outbox';
import {
  IdleTimeoutSeconds, ModelInfo, Models, StartRecording, StopRecording, UnloadModels,
} from '../wailsjs/go/main/App';
import {EventsOn} from '../wailsjs/runtime/runtime';

type LoadStats = {ms: number; memMB: number};
type ModelEvent = {
  id: string; state: 'unloaded' | 'loading' | 'ready' | 'error';
  expiresAt?: number; reason?: string; load?: LoadStats; error?: string;
};
type LiveStats = {
  firstTextMs: number; loadWaitMs: number; finalAfterStopMs: number; computeMs: number;
  audioSec: number; computeShare: number; decodes: number; updates: number; cold: boolean;
};
type LiveEvent = {
  id: string; run: number; state: 'waiting' | 'listening' | 'final' | 'error';
  committed: string; partial: string; lang?: string; stats?: LiveStats; error?: string;
};
type ProcessStats = {memMB: number; residentMB: number; cpuPercent: number};
type RunRow = {run: number; audio: number; language: string; results: Record<string, LiveStats>};

const MIC_RING_MAX_GROWTH = 0.4;
const MIC_RING_SENSITIVITY = 0.9;

const $ = <T extends HTMLElement>(id: string) => document.getElementById(id) as T;
const mic = $<HTMLButtonElement>('mic');
const ring = $<HTMLSpanElement>('ring');
const status = $<HTMLDivElement>('status');
const modelsEl = $<HTMLElement>('models');
const unloadBtn = $<HTMLButtonElement>('unload');
const historyEl = $<HTMLElement>('history');
const runsEl = $<HTMLElement>('runs');
const procEl = $<HTMLElement>('proc');

const langName: Record<string, string> = {auto: 'Auto', en: 'English', pt: 'Português'};
type Card = {
  root: HTMLElement; badge: HTMLElement; text: HTMLElement; metrics: HTMLElement;
  load: 'unloaded' | 'loading' | 'ready' | 'error'; expiresAt?: number; lastLoad?: LoadStats;
  live?: 'waiting' | 'listening' | 'final' | 'error'; stats?: LiveStats; lang?: string;
};
const cards = new Map<string, Card>();
const rows: RunRow[] = [];
let enabledModelIds: string[] = [];

let recording = false;
let modelsStillFinalising = false;
let currentRun = 0;
let startedAt = 0;
let timer = 0;

function remembered(key: string, fallback: string) {
  try { return localStorage.getItem(key) ?? fallback; } catch { return fallback; }
}
function remember(key: string, value: string) {
  try { localStorage.setItem(key, value); } catch { return; }
}

const language = (() => {
  const el = $<HTMLElement>('language');
  let value = remembered('language', 'auto');
  const paint = () => el.querySelectorAll('button').forEach((b) => {
    b.setAttribute('role', 'radio');
    b.setAttribute('aria-checked', String(b.dataset.value === value));
  });
  el.addEventListener('click', (e) => {
    const b = (e.target as HTMLElement).closest('button');
    if (!b?.dataset.value || recording) return;
    value = b.dataset.value;
    remember('language', value);
    paint();
  });
  paint();
  return () => value;
})();

const selectedModels = (() => {
  const el = $<HTMLElement>('models-toggle');
  let on = new Set<string>();
  const paint = () => {
    el.querySelectorAll('button').forEach((b) => b.setAttribute('aria-pressed', String(on.has(b.dataset.value!))));
    for (const [id, c] of cards) if (!recording && !modelsStillFinalising) c.root.dataset.state = on.has(id) ? stateOf(c) : 'off';
  };
  const init = (models: {id: string; name: string}[]) => {
    el.innerHTML = models.map((m) => `<button data-value="${m.id}">${esc(m.name)}</button>`).join('');
    el.hidden = models.length < 2;
    const saved = remembered('models', '').split(',').filter((id) => models.some((m) => m.id === id));
    on = new Set(saved.length ? saved : models.map((m) => m.id));
    paint();
  };
  el.addEventListener('click', (e) => {
    const b = (e.target as HTMLElement).closest('button');
    if (!b?.dataset.value || recording) return;
    const next = new Set(on);
    if (next.has(b.dataset.value)) next.delete(b.dataset.value); else next.add(b.dataset.value);
    const wouldDeselectEveryModel = next.size === 0;
    if (wouldDeselectEveryModel) return;
    on = next;
    remember('models', [...on].join(','));
    paint();
  });
  return {get: () => [...on], paint, init};
})();

const ms = (v: number) => (v >= 1000 ? `${(v / 1000).toFixed(2)} s` : `${Math.round(v)} ms`);
const mbText = (v: number) => (Math.abs(v) >= 1024 ? `${(v / 1024).toFixed(2)} GB` : `${Math.round(v)} MB`);
const avg = (xs: number[]) => xs.reduce((a, b) => a + b, 0) / xs.length;
const clock = (secs: number) => {
  const s = Math.max(0, Math.round(secs));
  return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, '0')}`;
};
const esc = (s: string) => s.replace(/[&<>"]/g, (ch) => ({'&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;'}[ch]!));

function card(id: string, label: string, method: string) {
  const root = document.createElement('article');
  root.className = 'card';
  root.innerHTML = `
    <header>
      <h2 class="name"></h2>
      <span class="badge"><span class="dot"></span><span class="label"></span></span>
    </header>
    <p class="method"></p>
    <p class="text placeholder"></p>
    <dl class="metrics" hidden></dl>`;
  root.querySelector('.name')!.textContent = label;
  root.querySelector('.method')!.textContent = method;
  modelsEl.appendChild(root);
  cards.set(id, {
    root, badge: root.querySelector('.label')!, text: root.querySelector('.text')!,
    metrics: root.querySelector('.metrics')!, load: 'unloaded',
  });
}

function stateOf(c: Card): string {
  if (c.live && c.live !== 'final') return c.live;
  return c.load === 'ready' ? 'ready' : c.load;
}

function paintBadge(id: string) {
  const c = cards.get(id)!;
  const on = selectedModels.get().includes(id);
  c.root.dataset.state = !on && !c.live ? 'off' : stateOf(c);
  if (c.live === 'waiting') {
    c.badge.textContent = c.load === 'loading' ? 'Loading model… audio is kept' : 'Waiting to load…';
  } else if (c.live === 'listening') {
    c.badge.textContent = (recording ? 'Live' : 'Finishing…') + (c.lang ? ` · ${c.lang.toUpperCase()}` : '');
  } else if (c.live === 'error' || c.load === 'error') {
    c.badge.textContent = 'Error';
  } else if (c.load === 'loading') {
    c.badge.textContent = 'Loading model…';
  } else if (c.load === 'ready') {
    const left = c.expiresAt ? (c.expiresAt - Date.now()) / 1000 : 0;
    const done = c.live === 'final' ? `Done${c.lang ? ` · ${c.lang.toUpperCase()}` : ''} · ` : '';
    c.badge.textContent = `${done}In memory · unloads in ${clock(left)}`;
  } else {
    c.badge.textContent = 'Not loaded · loads when you record';
  }
}

function renderMetrics(id: string) {
  const c = cards.get(id)!;
  const items: [string, string, string?][] = [];
  const s = c.stats;
  if (s) {
    items.push(['First words', s.firstTextMs ? ms(s.firstTextMs) + (s.cold ? ' <span class="cold-tag">cold</span>' : '') : '–',
      s.loadWaitMs > 50 ? `after pressing record, incl. ${ms(s.loadWaitMs)} loading` : 'after pressing record']);
    items.push(['Final text', ms(s.finalAfterStopMs), 'after you stopped']);
    items.push(['Compute', `${Math.round(s.computeShare * 100)}% of real time`, `${ms(s.computeMs)} for ${s.audioSec.toFixed(1)} s of audio`]);
    items.push(['Model calls', `${s.decodes}`, `${s.updates} text updates`]);
  }
  const warm = rows.map((r) => r.results[id]).filter((x) => x && !x.cold && x.firstTextMs);
  if (warm.length) {
    items.push(['Average', `${ms(avg(warm.map((x) => x.firstTextMs)))} / ${ms(avg(warm.map((x) => x.finalAfterStopMs)))}`,
      `first words / final · ${warm.length} warm run${warm.length > 1 ? 's' : ''}`]);
  }
  if (c.lastLoad) items.push(['Last load', `${ms(c.lastLoad.ms)} · +${mbText(c.lastLoad.memMB)}`, 'cold start']);
  c.metrics.innerHTML = items
    .map(([k, v, sub]) => `<dt>${k}</dt><dd>${v}${sub ? ` <span class="sub">${sub}</span>` : ''}</dd>`)
    .join('');
  c.metrics.hidden = items.length === 0;
}

function setLiveText(c: Card, committed: string, partial: string) {
  if (!committed && !partial) return;
  c.text.classList.remove('placeholder');
  c.text.innerHTML = esc(committed) + (partial ? `${committed ? ' ' : ''}<span class="partial">${esc(partial)}</span>` : '');
}

function onModel(ev: ModelEvent) {
  const c = cards.get(ev.id);
  if (!c) return;
  c.load = ev.state;
  if (ev.expiresAt) c.expiresAt = ev.expiresAt;
  if (ev.load) c.lastLoad = ev.load;
  if (ev.state === 'error' && !c.live) {
    c.text.classList.add('placeholder');
    c.text.textContent = ev.error ?? 'Could not load the model.';
  }
  if (ev.state === 'unloaded' && ev.reason === 'idle' && !c.live) {
    c.text.classList.add('placeholder');
    c.text.textContent = 'Unloaded after sitting unused. It loads again when you record.';
  }
  paintBadge(ev.id);
  renderMetrics(ev.id);
}

function onLive(ev: LiveEvent) {
  if (ev.run !== currentRun) return;
  const c = cards.get(ev.id);
  if (!c) return;
  c.live = ev.state;
  if (ev.lang) c.lang = ev.lang;
  if (ev.state === 'error') {
    c.text.classList.add('placeholder');
    c.text.textContent = ev.error ?? 'Error';
  } else {
    setLiveText(c, ev.committed, ev.partial);
  }
  if (ev.state === 'final') {
    if (!ev.committed) {
      c.text.classList.add('placeholder');
      c.text.textContent = 'No speech detected.';
    }
    if (ev.stats) {
      c.stats = ev.stats;
      const row = rows.find((r) => r.run === ev.run);
      if (row) row.results[ev.id] = ev.stats;
      renderHistory();
    }
  }
  paintBadge(ev.id);
  renderMetrics(ev.id);
}

const refreshUnloadCountdowns = () => { for (const id of cards.keys()) paintBadge(id); };
window.setInterval(refreshUnloadCountdowns, 1000);

function renderHistory() {
  historyEl.hidden = rows.length === 0;
  const cell = (s?: LiveStats) =>
    s ? `${s.firstTextMs ? ms(s.firstTextMs) : '–'} / ${ms(s.finalAfterStopMs)}${s.cold ? ' <span class="cold-tag">cold</span>' : ''}` : '–';
  runsEl.innerHTML = rows.slice().reverse().map((r) => `
    <tr>
      <td>${r.run}</td><td>${r.audio.toFixed(1)} s</td><td>${langName[r.language] ?? r.language}</td>
      ${enabledModelIds.map((id) => `<td>${cell(r.results[id])}</td>`).join('')}
    </tr>`).join('');
  const foot = historyEl.querySelector('tfoot') ?? historyEl.querySelector('table')!.createTFoot();
  const avgCell = (id: string) => {
    const warm = rows.map((r) => r.results[id]).filter((x) => x && !x.cold && x.firstTextMs);
    return warm.length ? `${ms(avg(warm.map((x) => x.firstTextMs)))} / ${ms(avg(warm.map((x) => x.finalAfterStopMs)))}` : '–';
  };
  foot.innerHTML = `<tr><td colspan="3">Average (warm runs)</td>${enabledModelIds.map((id) => `<td>${avgCell(id)}</td>`).join('')}</tr>`;
  for (const id of cards.keys()) renderMetrics(id);
}

$<HTMLButtonElement>('clear').addEventListener('click', () => {
  rows.length = 0;
  renderHistory();
});

function refreshButtons() {
  mic.disabled = modelsStillFinalising && !recording;
  unloadBtn.disabled = recording || modelsStillFinalising;
}

function tick() {
  const s = (performance.now() - startedAt) / 1000;
  status.textContent = `Recording · ${s.toFixed(1)}s — click or press Space to stop`;
}

async function toggle() {
  if (!recording) {
    if (modelsStillFinalising) return;
    let res;
    try {
      res = await StartRecording({models: selectedModels.get(), language: language()});
    } catch (e) {
      status.textContent = `Could not start recording: ${e}`;
      return;
    }
    recording = true;
    currentRun = res.run;
    rows.push({run: res.run, audio: 0, language: language(), results: {}});
    for (const [id, c] of cards) {
      c.live = undefined;
      c.stats = undefined;
      c.lang = undefined;
      if (res.models.includes(id)) {
        c.text.classList.add('placeholder');
        c.text.textContent = 'Listening…';
      }
      paintBadge(id);
      renderMetrics(id);
    }
    mic.classList.add('recording');
    mic.setAttribute('aria-label', 'Stop recording');
    startedAt = performance.now();
    tick();
    timer = window.setInterval(tick, 100);
    refreshButtons();
    return;
  }

  recording = false;
  modelsStillFinalising = true;
  window.clearInterval(timer);
  mic.classList.remove('recording');
  mic.setAttribute('aria-label', 'Start recording');
  ring.style.transform = 'scale(1)';
  const res = await StopRecording();
  const row = rows.find((r) => r.run === res.run);
  if (row) row.audio = res.audioSeconds;
  refreshButtons();
  status.textContent = `${res.audioSeconds.toFixed(1)}s of audio · modelsStillFinalising…`;
  for (const id of cards.keys()) paintBadge(id);
}

EventsOn('run:done', (run: number) => {
  if (run !== currentRun) return;
  modelsStillFinalising = false;
  refreshButtons();
  renderHistory();
  const r = rows.find((x) => x.run === run);
  status.textContent = `${r ? r.audio.toFixed(1) + 's of audio · ' : ''}click or press Space to record again`;
  for (const id of cards.keys()) paintBadge(id);
});

mic.addEventListener('click', toggle);
const typingIntoAField = (target: EventTarget | null) =>
  target instanceof HTMLInputElement || target instanceof HTMLTextAreaElement || target instanceof HTMLSelectElement;
const aDialogIsOpen = () => document.querySelector('dialog[open]') !== null;
window.addEventListener('keydown', (e) => {
  if (typingIntoAField(e.target) || aDialogIsOpen()) return;
  if (e.code === 'Space' && !e.repeat && !(e.target instanceof HTMLButtonElement && e.target !== mic)) {
    e.preventDefault();
    toggle();
  }
});
unloadBtn.addEventListener('click', () => UnloadModels());

EventsOn('level', (level: number) => {
  if (!recording) return;
  const scale = 1 + Math.min(MIC_RING_MAX_GROWTH, Math.sqrt(level) * MIC_RING_SENSITIVITY);
  ring.style.transform = `scale(${scale.toFixed(3)})`;
});
EventsOn('model', onModel);
EventsOn('live', onLive);
EventsOn('stats', (s: ProcessStats) => {
  procEl.textContent =
    `Process · memory ${mbText(s.memMB)} · resident ${mbText(s.residentMB)} · CPU ${Math.round(s.cpuPercent)}%`;
});

(async () => {
  const info = await ModelInfo();
  enabledModelIds = info.map((m) => m.id);
  for (const m of info) card(m.id, m.label, m.method);
  $<HTMLElement>('runs-head').innerHTML =
    `<th>#</th><th>Audio</th><th>Language</th>${info.map((m) => `<th>${esc(m.name)}</th>`).join('')}`;
  selectedModels.init(info);
  for (const ev of await Models()) {
    const e = ev as unknown as ModelEvent;
    onModel(e);
    const c = cards.get(e.id)!;
    c.text.classList.add('placeholder');
    c.text.textContent = e.state === 'ready' ? 'In memory. Press record and start talking.' : 'Not in memory yet. Record to load it.';
  }
  selectedModels.paint();
  const ttl = await IdleTimeoutSeconds();
  unloadBtn.title = `Models unload by themselves after ${Math.round(ttl / 60)} min unused. This frees them now; they load again (while you talk) on the next recording.`;
  refreshButtons();
})();
