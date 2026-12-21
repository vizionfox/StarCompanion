'use strict';
const $ = (id) => document.getElementById(id);
// Text only ever goes in through textContent, since names come from the game.
const el = (tag, text, cls) => {
  const e = document.createElement(tag);
  if (text !== undefined) e.textContent = text;
  if (cls) e.className = cls;
  return e;
};
const setText = (e, t) => { if (e.textContent !== t) e.textContent = t; };
// Rebuild a list only when its data changed, so selection and focus survive.
const seen = {};
const rebuild = (id, data, make) => {
  const key = JSON.stringify(data);
  if (seen[id] === key) return;
  seen[id] = key;
  $(id).replaceChildren(...make());
};

history.replaceState(null, '', '/');
let state = null, period = 'session', filled = false, badge = '';

const KINDS = {
  flying: 'Flying', quantum: 'Quantum travel', driving: 'Driving', turret: 'Turret', eva: 'EVA',
  foot: 'On foot', seated: 'Seated', down: 'Down', loading: 'Loading', menu: 'Menus',
};
const LINKS = {
  connected: 'Live', waiting: 'Waiting for the game', need_passphrase: 'Not set up yet',
  rejected: 'Passphrase rejected. Copy the current one from the game options.',
  frozen: 'The game has stopped updating its telemetry', failed: 'Problem: ',
};

const num = (v, digits = 0) => v.toLocaleString('en-US', { maximumFractionDigits: digits, minimumFractionDigits: digits });
const time = (s) => {
  s = Math.floor(s || 0);
  const h = Math.floor(s / 3600), m = Math.floor(s / 60) % 60;
  return h ? `${h} h ${m} min` : m ? `${m} min` : `${s} s`;
};
const metres = (v) => Math.abs(v) >= 1e6 ? num(v / 1e6, 1) + ' Mm' : Math.abs(v) >= 1e4 ? num(v / 1e3, 1) + ' km' : num(v) + ' m';
const pct = (v) => num(v * 100) + '%';

function instruments(f) {
  const out = [];
  const add = (label, value, warn) => out.push([label, value, !!warn]);
  const actor = f.actor || {}, v = f.vehicle && f.vehicle.state, st = actor.state || {};
  if (v) {
    const i = v.flight && v.flight.instruments;
    if (i) {
      add('Speed', num(i.speed) + ' m/s');
      if (i.altitude !== undefined) add('Altitude', metres(i.altitude));
      add('Hydrogen', pct(i.hydrogen_fuel), i.hydrogen_fuel < .2);
      if (i.quantum_fuel !== undefined) add('Quantum fuel', pct(i.quantum_fuel), i.quantum_fuel < .2);
      if (i.g_meter) add('G-force', num(i.g_meter.current, 1) + ' g');
    }
    if (v.shields) add('Shields', pct(v.shields.level), v.shields.level < .3);
    if (v.health !== undefined) add('Hull', pct(v.health), v.health < .5);
    const mode = v.master_mode && { navigation: 'NAV', scm: 'SCM', stealth: 'Stealth' }[v.master_mode.mode];
    if (mode) add('Mode', mode);
    const q = v.quantum_travel;
    if (q && q.eta_seconds !== undefined) add('Arrival in', time(q.eta_seconds));
  }
  const vit = actor.vitals;
  if (vit) {
    const gauge = (label, g) => { if (g && g.max > 0) add(label, pct(g.current / g.max), g.current / g.max < .3); };
    gauge('Health', vit.health);
    if (!v) { gauge('Oxygen', vit.oxygen); gauge('Food', vit.hunger); gauge('Water', vit.thirst); }
    add('Heart rate', num(vit.heart_rate) + ' bpm');
  }
  if (st.crime_stat) add('CrimeStat', num(st.crime_stat), true);
  if (st.location && st.location.jurisdiction) add('Jurisdiction', st.location.jurisdiction.display_name);
  const d = f.game && f.game.debug; // only with Game Telemetry Debug Info on
  if (d) {
    add('FPS', num(d.fps));
    if (d.network) add('Ping', num(d.network.ping_ms) + ' ms');
    if (d.server) add('Server FPS', num(d.server.fps, 1));
  }
  return out;
}

const nice = (s) => { s = s.replace(/_/g, ' '); return s[0].toUpperCase() + s.slice(1); };
function tree(frame) {
  const out = [];
  const walk = (title, o) => {
    const plain = [], deep = [];
    for (const k of Object.keys(o).sort()) {
      const v = o[k];
      if (v && typeof v === 'object') Array.isArray(v) ? v.forEach((x, i) => (x && typeof x === 'object') ? deep.push([`${title}, ${nice(k).toLowerCase()} ${i + 1}`, x]) : plain.push([`${k} ${i + 1}`, x])) : deep.push([title ? `${title}, ${nice(k).toLowerCase()}` : nice(k), v]);
      else plain.push([k, v]);
    }
    if (plain.length) {
      out.push(el('h4', title));
      for (const [k, v] of plain) {
        const p = el('p');
        p.append(el('span', nice(k)), el('b', typeof v === 'number' ? v.toLocaleString('en-US', { maximumFractionDigits: 2, useGrouping: v < 1e12 }) : v === true ? 'yes' : v === false ? 'no' : v || '-'));
        out.push(p);
      }
    }
    deep.forEach(([t, x]) => walk(t, x));
  };
  out.push(el('h4', 'Latest game events'));
  for (const e of [...(state.events || [])].reverse()) {
    const p = el('p');
    p.append(el('span', e.time), el('b', nice(e.type)));
    out.push(p);
  }
  if (!state.events) out.push(el('p', 'None since StarCompanion started'));
  walk('', frame);
  return out;
}

function rank(id, map, empty) {
  const top = Object.entries(map).sort((a, b) => b[1] - a[1]).slice(0, 6).map(([n, s]) => [n, time(s)]);
  rebuild(id, top, () => top.length ? top.map(([n, t]) => { const li = el('li'); li.append(el('span', n), el('span', t)); return li; }) : [el('li', empty)]);
}

const appName = () => state.discord.id ? 'Your application\'s name' : 'StarCompanion';

// One Discord card. Discord cuts long lines, so hovering shows the whole text.
function card(id, c) {
  const box = $(id), [one, two] = box.querySelectorAll('.lines span'), pic = box.querySelector('.badge');
  setText(one, c.one); setText(two, c.two);
  // Only Discord knows the name of a custom application.
  setText(box.querySelector('b'), appName());
  one.title = c.one; two.title = c.two;
  box.querySelector('.foot').classList.toggle('crew', !!c.crew); // with a crew, the timer shares the line
  box.querySelector('.logo').title = c.hover || 'StarCompanion';
  const found = state.discord.badges.find((x) => x.key === c.badge), src = found && 'art/' + found.key + '.png';
  if (!found) pic.removeAttribute('src');
  else if (pic.getAttribute('src') !== src) pic.src = src;
  pic.title = found ? found.label : '';
  const t = state.discord.since ? Math.max(0, Math.floor(Date.now() / 1000 - state.discord.since)) : 0;
  const pad = (n) => String(n).padStart(2, '0');
  const h = Math.floor(t / 3600), m = Math.floor(t / 60) % 60;
  setText(box.querySelector('time'), (h ? h + ':' + pad(m) : m) + ':' + pad(t % 60));
}

// What the form holds now, saved or not, so the card follows the typing.
function draft() {
  const d = $('discord-form').elements;
  return { On: d.on.checked, Doing: d.doing.value.trim(), Detail: d.detail.value.trim(), Hover: d.hover.value.trim(), Badge: badge,
    Crew: Math.floor(Number(d.crew.value)) || 0, CrewMax: Math.floor(Number(d.crew_max.value)) || 0, Show: d.show.value };
}

function cards() {
  const d = draft(), crew = d.Crew > 0 && d.CrewMax >= d.Crew, two = d.Detail || (crew ? 'In a crew' : '');
  card('card-mine', { one: d.Doing, two: two + (crew ? ` (${d.Crew} of ${d.CrewMax})` : ''), hover: d.Hover, badge: d.Badge, crew });
  const short = (d.Show === 'doing' && d.Doing) || (d.Show === 'detail' && two) || appName();
  const s = state.discord;
  const changed = d.Doing !== s.doing || d.Detail !== s.detail || d.Hover !== s.hover || d.Badge !== s.badge || d.Crew !== s.crew || d.CrewMax !== s.crew_max || d.Show !== s.show;
  setText($('card-short'), `Short status: ${short}.` + (changed ? ' Not saved yet.' : ''));
  for (const b of $('badges').children) b.setAttribute('aria-pressed', b.dataset.key === badge);
  const live = !!state.frame, now = state.now;
  card('card-auto', live ? { one: now.headline, two: now.place || now.seat || '', hover: now.ship, badge: now.badge } : { one: 'Waiting for the game', two: '' });
}

function render() {
  const s = state;
  $('link').dataset.state = s.link;
  setText($('link'), LINKS[s.link] + (s.link === 'failed' ? s.problem : ''));
  $('setup').hidden = s.link !== 'need_passphrase' && s.link !== 'rejected';
  $('now').hidden = !$('setup').hidden;
  const live = !!s.frame, now = s.now;
  setText($('headline'), live ? now.headline : s.link === 'waiting' ? 'Waiting for Star Citizen' : 'No signal from the game yet');
  const route = live ? now.route || [] : [];
  rebuild('route', route, () => route.map((r) => el('li', r)));

  const strip = s.stats.strip.filter((x) => x.seconds > 0);
  rebuild('strip', strip, () => strip.map((x) => { const i = el('i', undefined, 'k-' + x.kind); i.style.flexGrow = x.seconds; i.title = `${KINDS[x.kind]}, ${time(x.seconds)}`; return i; }));
  const by = Object.entries(s.stats.session.seconds).filter((x) => x[1] >= 1).sort((a, b) => b[1] - a[1]).map(([k, t]) => [k, `${KINDS[k]} ${time(t)}`]);
  rebuild('legend', by, () => by.map(([k, t]) => el('li', t, 'k-' + k)));
  $('strip').setAttribute('aria-label', 'Your session so far: ' + (by.map((x) => x[1]).join(', ') || 'nothing recorded yet'));

  const ins = live ? instruments(s.frame) : [];
  rebuild('instruments', ins, () => ins.map(([l, v, w]) => { const d = el('div', undefined, w ? 'warn' : ''); d.append(el('span', l), el('b', v)); return d; }));

  const t = s.stats[period];
  const play = Object.entries(t.seconds).reduce((a, [k, x]) => a + (k === 'menu' || k === 'loading' ? 0 : x), 0);
  const rows = [['Time in the universe', time(play)], ['Quantum jumps', num(t.quantum_jumps)], ['Top speed', num(t.top_speed) + ' m/s'],
    ['Peak G-force', num(t.peak_g, 1) + ' g'], ['Times downed', num(t.downs)], ['Deaths', num(t.deaths)]];
  if (period === 'session' && s.stats.earned !== null) rows.push(['aUEC change', (s.stats.earned > 0 ? '+' : '') + num(s.stats.earned)]);
  if (period === 'all_time') rows.push(['Sessions', num(t.sessions)]);
  rebuild('totals', rows, () => rows.map(([k, v]) => { const d = el('div'); d.append(el('dt', k), el('dd', v)); return d; }));
  rank('ships', t.ships, 'Take a pilot seat to start this list.');
  rank('places', t.places, 'Places appear once you spawn.');

  setText($('discord-note'), { live: 'Your card is on Discord now.', off: 'Not sharing anything.' }[s.discord.note] || s.discord.note || '');
  setText($('version'), 'Version ' + s.version);
  setText($('pass-note'), s.settings.passphrase_saved ? 'Saved, encrypted for your Windows account. Leave empty to keep it.' : s.settings.has_passphrase ? 'Kept until you close StarCompanion.' : 'Not set.');
  if ($('raw').open && live) $('tree').replaceChildren(...tree(s.frame));
  if (!filled) {
    filled = true;
    const d = $('discord-form').elements, c = s.discord;
    d.on.checked = c.on; d.doing.value = c.doing; d.detail.value = c.detail; d.hover.value = c.hover;
    d.crew.value = c.crew || ''; d.crew_max.value = c.crew_max || ''; d.show.value = c.show;
    badge = c.badge;
    $('badges').append(...c.badges.map((x) => {
      const b = el('button'), i = el('img');
      b.type = 'button'; b.title = x.label; b.dataset.key = x.key; b.setAttribute('aria-label', x.label);
      i.src = 'art/' + x.key + '.png'; i.alt = '';
      b.append(i);
      b.onclick = () => {
        // Replace the first line only if it is empty or another suggestion.
        const line = d.doing.value.trim();
        const suggested = !line || c.badges.some((y) => y.text === line);
        if (badge === x.key) badge = '';
        else { badge = x.key; if (suggested) d.doing.value = x.text; }
        cards();
      };
      return b;
    }));
  }
  cards();
}

async function send(path, body, form) {
  const err = form && form.querySelector('.error');
  if (err) err.textContent = '';
  let problem;
  try {
    const r = await fetch(path, { method: 'POST', body: JSON.stringify(body) });
    if (r.ok) return true;
    problem = (await r.text()).trim();
  } catch { problem = 'StarCompanion has closed. Open it again.'; }
  if (err) err.textContent = problem[0].toUpperCase() + problem.slice(1) + (/[.!]$/.test(problem) ? '' : '.');
  return false;
}
const saveDiscord = (form, card) => {
  const c = state.discord;
  return send('/discord', { On: c.on, ID: c.id, Doing: c.doing, Detail: c.detail, Hover: c.hover, Badge: c.badge, Crew: c.crew, CrewMax: c.crew_max, Show: c.show, ...card }, form);
};

$('setup-form').onsubmit = async (e) => {
  e.preventDefault();
  const f = e.target.elements;
  if (await send('/passphrase', { Passphrase: f.passphrase.value, Port: state.settings.port }, e.target)) f.passphrase.value = '';
};
$('discord-form').onsubmit = (e) => { e.preventDefault(); saveDiscord(e.target, draft()); };
$('discord-form').oninput = () => { if (state) cards(); };
$('discord-form').elements.on.onchange = (e) => saveDiscord($('discord-form'), { On: e.target.checked });
for (const b of document.querySelectorAll('[data-period]')) b.onclick = () => {
  period = b.dataset.period;
  document.querySelectorAll('[data-period]').forEach((x) => x.setAttribute('aria-pressed', x === b));
  render();
};
$('open-settings').onclick = () => {
  const f = $('settings-form').elements;
  f.port.value = state.settings.port; f.id.value = state.discord.id; f.passphrase.value = '';
  $('settings').showModal();
};
$('close-settings').onclick = () => $('settings').close();
$('settings-form').onsubmit = async (e) => {
  e.preventDefault();
  const f = e.target.elements, port = Number(f.port.value);
  if ((f.passphrase.value || port !== state.settings.port) && !await send('/passphrase', { Passphrase: f.passphrase.value, Port: port || 0 }, e.target)) return;
  if (await saveDiscord(e.target, { ID: f.id.value })) $('settings').close();
};
$('forget').onclick = async () => { if (await send('/forget', {}, $('settings-form'))) $('settings').close(); };
$('clear').onclick = async () => {
  if (confirm('Delete your saved stats from this PC? This can\'t be undone.') && await send('/clear-stats', {}, $('settings-form'))) $('settings').close();
};

const events = new EventSource('/events');
events.onmessage = (e) => { state = JSON.parse(e.data); render(); };
events.onerror = () => { $('link').dataset.state = 'failed'; setText($('link'), 'StarCompanion has closed. Open it again.'); };
