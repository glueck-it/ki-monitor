"use strict";
// Alle Texte aus Prozessen gehen über textContent in die Seite, nie über innerHTML.

let token = location.hash.slice(1);
const $ = id => document.getElementById(id);
const el = (tag, cls, text) => {
  const e = document.createElement(tag);
  if (cls) e.className = cls;
  if (text !== undefined) e.textContent = text;
  return e;
};
const svg = (tag, cls) => {
  const e = document.createElementNS("http://www.w3.org/2000/svg", tag);
  e.setAttribute("class", cls);
  return e;
};
const setText = (e, t) => { if (e.textContent !== t) e.textContent = t; };
const pct = v => v.toLocaleString("de-DE", { minimumFractionDigits: 1, maximumFractionDigits: 1 }) + " %";
const cores = v => (v / 100).toLocaleString("de-DE", { minimumFractionDigits: 2, maximumFractionDigits: 2 });
const SCRIPTS = "Skripte ohne KI"; // wie groupScripts in sampler.go
const size = b => b >= 2 ** 30
  ? (b / 2 ** 30).toLocaleString("de-DE", { maximumFractionDigits: 1 }) + " GB"
  : Math.round(b / 2 ** 20) + " MB";
const bytes = b => {
  const i = b < 1000 ? 0 : b < 1e6 ? 1 : b < 1e9 ? 2 : 3;
  return (b / 1000 ** i).toLocaleString("de-DE", { maximumFractionDigits: i ? 1 : 0 }) + [" B", " kB", " MB", " GB"][i];
};
const span = ms => {
  const s = Math.max(0, Math.round(ms / 1000));
  return s < 60 ? s + " s" : s < 3600 ? `${Math.floor(s / 60)} min ${s % 60} s` : `${Math.floor(s / 3600)} h ${Math.floor(s % 3600 / 60)} min`;
};
const time = t => new Date(t).toLocaleTimeString("de-DE");
const plural = (n, one, many) => `${n} ${n === 1 ? one : many}`;

// Tooltip neben dem Zeiger; ohne Text verschwindet er.
function showTip(e, text) {
  const tip = $("tip");
  tip.hidden = !text;
  if (!text) return;
  tip.textContent = text;
  tip.style.left = 0; // sonst bricht er am rechten Rand um, bevor seine Breite gemessen ist
  tip.style.left = Math.max(8, Math.min(e.clientX + 12, document.documentElement.clientWidth - tip.offsetWidth - 8)) + "px";
  const above = e.clientY - tip.offsetHeight - 10;
  tip.style.top = (above > 0 ? above : e.clientY + 18) + "px";
}

let ended = false;
let snap = null;
let group = null;          // gewählte Gruppe oder null = alle
let netTab = false;
let onlyProc = null;       // Netzwerk nur für diesen Prozess: { key, label }
const openTargets = new Set();
const targetRows = new Map();
const procKey = p => p.pid + "-" + p.start;
const wanted = g => (!group || g === group) && ($("scripts").checked || g !== SCRIPTS);
const open = new Set();    // aufgeklappte Prozesse
const rows = new Map();    // Schlüssel -> Zeilenelemente, damit Auswahl und Fokus erhalten bleiben
const cards = new Map();

async function poll() {
  if (ended) return;
  let wait = 2000;
  try {
    const r = await fetch("api/snapshot", { headers: { "X-Token": token } });
    if (r.status === 403) return showError("Der Schlüssel in der Adresse fehlt oder ist abgelaufen. Bitte die Adresse aus dem Programmfenster öffnen.");
    snap = await r.json();
    wait = snap.interval;
    showError(snap.error ? "Messung fehlgeschlagen: " + snap.error : "");
    render();
  } catch (e) {
    console.error(e);
    showError("Keine Verbindung zum KI-Monitor. Läuft das Programm noch? Die Werte unten sind veraltet.");
  }
  setTimeout(poll, wait);
}

function showError(text) {
  $("error").hidden = !text;
  setText($("error"), text);
}

function render() {
  const os = { windows: "Windows", linux: "Linux" }[snap.os];
  setText($("host"), `${snap.host} · ${os} · ${snap.cores} logische Kerne · ${snap.total} Prozesse insgesamt`);
  setText($("version"), snap.version);
  const busy = snap.cpu / 100 * snap.cores, count = v => v.toLocaleString("de-DE", { minimumFractionDigits: 1, maximumFractionDigits: 1 });
  setText($("cpu"), count(busy));
  setText($("cpuOf"), `von ${snap.cores} Kernen belegt`);
  setText($("mem"), size(snap.memUsed));
  setText($("memOf"), `von ${size(snap.memTotal)} belegt`);
  renderGroups();
  renderStrip("cpuStrip", snap.cores, busy, g => g.cpu / 100, v => count(v) + " Kerne");
  renderStrip("memStrip", snap.memTotal, snap.memUsed, g => g.mem, size);
  drawRuler("cpuRuler", snap.cores, "Kerne");
  drawRuler("memRuler", snap.memTotal / 2 ** 30, "GB");
  const rate = counted(), net = lanes[rate ? "rate" : "conns"];
  renderTotal("aiCpu", "KI-CPU", p => p.ai.cpu / 100, v => count(v) + (count(v) === "1,0" ? " Kern" : " Kerne"), count, [snap.cores * .5, snap.cores * .9]);
  renderTotal("aiNet", "KI-Netz nach außen", p => rate ? p.ai.rate : p.ai.conns, net.tip, net.format, undefined, !rate);
  setText($("scriptsLabel"), `${SCRIPTS} (${snap.procs.filter(p => p.group === SCRIPTS).length})`);
  if (netTab) renderNet(); else { renderRows(); renderEvents(); }
}

function showTab(net) {
  netTab = net;
  $("procView").hidden = net;
  $("netView").hidden = !net;
  $("tabProcs").setAttribute("aria-pressed", String(!net));
  $("tabNet").setAttribute("aria-pressed", String(net));
  $(net ? "netTools" : "procTools").prepend($("search")); // ein Suchfeld für beide Listen
  showTip();
  if (snap) render();
}

// Das Band teilt die ganze Rechenleistung bzw. den ganzen Speicher auf: je Programm ein Abschnitt, dann alles
// Übrige, der Rest ist frei.
function renderStrip(id, total, used, value, format) {
  const strip = $(id), width = strip.clientWidth;
  const parts = snap.groups.filter(g => value(g) / total * width >= 4).sort((a, b) => value(b) - value(a))
    .map(g => ({ name: g.name, v: value(g) }));
  parts.push({ name: "", v: Math.max(0, used - parts.reduce((n, p) => n + p.v, 0)) });
  while (strip.children.length > parts.length) strip.lastChild.remove();
  parts.forEach((p, i) => {
    const b = strip.children[i] || strip.appendChild(el("button"));
    const label = p.name || "übrige Programme", px = p.v / total * width;
    b.type = "button";
    b.disabled = !p.name;
    b.style.width = Math.max(0, px - 2) + "px";
    b.className = p.name ? "" : "rest";
    setText(b, label.replace(/ \(.*/, ""));
    if (b.scrollWidth > b.clientWidth) setText(b, "");
    b.setAttribute("aria-label", `${label}: ${format(p.v)}`);
    b.setAttribute("aria-pressed", String(!!p.name && group === p.name));
    b.onclick = () => choose(p.name);
    b.onpointermove = e => showTip(e, `${label}\n${format(p.v)}`);
    b.onpointerleave = () => showTip();
  });
}

function drawRuler(id, total, unit) {
  const step = [1, 2, 4, 8, 16, 32, 64, 128, 256, 512].find(s => total / s <= 8) || total;
  const marks = [];
  for (let v = 0; v < total - step / 2; v += step) marks.push(v);
  const text = [...marks, `${Math.round(total)} ${unit}`].join("|");
  if ($(id).dataset.text === text) return;
  $(id).dataset.text = text;
  $(id).replaceChildren(...text.split("|").map((t, i) => {
    const m = el("span", "", t);
    m.style.left = (i < marks.length ? marks[i] / total * 100 : 100) + "%";
    return m;
  }));
}

function choose(name) {
  group = group === name ? null : name;
  render();
}

// Mini-Verlauf aller KI-Programme zusammen, auf derselben Zeitachse wie die Programmzeilen.
const totals = new Map();
function renderTotal(id, label, value, format, formatPeak, levels, line = false) {
  let t = totals.get(id);
  if (!t) {
    totals.set(id, t = { chart: newLane(k => t.format(t.values[k])), text: el("p") });
    $(id).append(t.chart, t.text);
  }
  t.format = format;
  t.values = snap.history.map(value);
  const peak = Math.max(0, ...t.values);
  t.chart.classList.toggle("line", line);
  if (line) drawLine(t.chart, t.values); else drawBars(t.chart, t.values, Math.max(1, peak), levels);
  setText(t.text, `${label}: ${format(t.values.at(-1) || 0)} · Spitze ${formatPeak(peak)}`);
}

// newLane ist ein Verlauf über alle Messungen; der Strich am Zeiger steht in allen Verläufen an derselben Stelle.
function newLane(text) {
  const s = newBars(LANE);
  s.append(svg("path", "x"));
  const cross = d => document.querySelectorAll(".x").forEach(x => x.setAttribute("d", d));
  s.onpointermove = e => {
    const box = s.getBoundingClientRect(), h = snap.history;
    const k = Math.min(h.length - 1, Math.floor((e.clientX - box.left) / box.width * LANE) - LANE + h.length);
    cross(k < 0 ? "" : `M${LANE - h.length + k + .5},0V20`);
    showTip(e, k < 0 ? "" : `${text(k)} um ${time(h[k].t)}`);
  };
  s.onpointerleave = () => { showTip(); cross(""); };
  return s;
}

const LANE = 150; // Messungen in der Zeitachse der Programme, wie maxHistory in sampler.go

// Was die Programmzeilen zeigen, hängt am Reiter. Ohne freigegebene Datenmengen bleibt die Zahl der Verbindungen.
const counted = () => snap.links.some(l => l.counted);
const perSecond = v => bytes(v) + "/s";
const lanes = {
  cpu: { head: "Kerne", title: "Belegte Kerne, alle Prozesse des Programms zusammen", lane: "Volle Höhe: Spitze der Zeile, mindestens ein Kern. Gelb ab der Hälfte aller Kerne, rot ab 90 %.", format: cores, tip: v => cores(v) + " Kerne" },
  rate: { head: "Datenrate", title: "Empfangen und gesendet zusammen, auch Verbindungen auf diesem Rechner", lane: "Volle Höhe: Spitze der Zeile", format: perSecond, tip: perSecond },
  conns: { head: "Verbindungen", title: "Offene TCP-Verbindungen, auch auf diesem Rechner", lane: "Offene Verbindungen, volle Höhe: Spitze der Zeile", format: String, tip: v => plural(v, "Verbindung", "Verbindungen") },
};
const laneField = () => !netTab ? "cpu" : counted() ? "rate" : "conns";

function renderGroups() {
  const groups = snap.groups.filter(g => $("scripts").checked || g.name !== SCRIPTS);
  const field = laneField(), lane = lanes[field];
  $("programs").dataset.lane = field;
  setText($("nowHead"), lane.head);
  $("nowHead").title = lane.title;
  $("laneHead").title = lane.lane;
  const shown = new Set(groups.map(g => g.name));
  for (const [name, c] of cards) if (!shown.has(name)) { c.root.remove(); cards.delete(name); }
  if (group && !shown.has(group)) group = null;
  setText($("laneFrom"), `vor ${span(LANE * snap.interval).replace(" 0 s", "")}`);
  groups.forEach((g, i) => {
    let c = cards.get(g.name);
    if (!c) cards.set(g.name, c = newProgram(g.name));
    if ($("groups").children[i] !== c.root) $("groups").insertBefore(c.root, $("groups").children[i] || null);
    c.root.toggleAttribute("data-on", group === g.name);
    c.name.setAttribute("aria-pressed", String(group === g.name));
    const values = snap.history.map(p => p[field][g.name] || 0);
    setNumber(c.now, values.at(-1) || 0, lane.format);
    setNumber(c.peak, Math.max(0, ...values), lane.format);
    setText(c.mem, size(g.mem));
    setNumber(c.procs, g.procs, String);
    setNumber(c.conns, g.conns, String);
    if (field === "rate") {
      const sum = f => snap.links.reduce((n, l) => l.group === g.name ? n + l[f] : n, 0);
      setNumber(c.rx, sum("rxRate"), perSecond);
      setNumber(c.tx, sum("txRate"), perSecond);
    }
    c.chart.classList.toggle("line", field === "conns");
    if (field === "conns") drawLine(c.chart, values);
    else if (field === "rate") drawBars(c.chart, values, Math.max(1, ...values));
    else drawBars(c.chart, values, Math.max(100, ...values), [50 * snap.cores, 90 * snap.cores]);
  });
}

// setNumber nimmt Nullwerte optisch zurück, damit auffällt, was arbeitet.
function setNumber(e, v, format) {
  const text = format(v);
  setText(e, text);
  e.classList.toggle("zero", text === format(0));
}

function newProgram(name) {
  const c = { root: el("tr"), name: el("button"), now: el("td", "n now"), peak: el("td", "n"), mem: el("td", "n p"), procs: el("td", "n"),
    conns: el("td", "n o"), rx: el("td", "n v"), tx: el("td", "n v"), chart: newLane(k => lanes[laneField()].tip(snap.history[k][laneField()][name] || 0)) };
  const [, program, form] = name.match(/^(.*?)(?: \((.*)\))?$/);
  c.name.type = "button";
  c.name.title = "Nur dieses Programm zeigen";
  c.name.append(el("strong", "", program), el("span", "form", form ? "  " + form : ""));
  const first = el("td"), lane = el("td", "lane");
  first.append(c.name);
  lane.append(c.chart);
  c.root.append(first, c.now, lane, c.peak, c.mem, c.rx, c.tx, c.conns, c.procs);
  c.root.onclick = () => choose(name);
  return c;
}

function matches(p, q) {
  return !q || [p.name, p.cmd, p.lang, p.db, p.ai, p.form, p.model, String(p.pid), p.net, ...p.listen, ...p.conns.map(c => c.text + (names.get(c.ip) || ""))]
    .some(t => t && t.toLowerCase().includes(q));
}

function renderRows() {
  const q = $("search").value.trim().toLowerCase();
  const sort = $("sort").value;
  const showHelpers = $("helpers").checked;
  let list = snap.procs.filter(p => wanted(p.group) && matches(p, q));
  setText($("helpersLabel"), `Hilfsprozesse (${list.filter(p => p.helper).length})`);
  list = list.filter(p => showHelpers || !p.helper);
  if (sort !== "tree") list.sort((a, b) => b[sort] - a[sort]);
  setText($("count"), plural(list.length, "Prozess", "Prozesse") + (group ? ` · nur ${group}` : ""));

  const body = $("rows");
  const used = new Set();
  let next = body.firstChild;
  const place = tr => { if (tr === next) next = next.nextSibling; else body.insertBefore(tr, next); };
  for (const p of list) {
    const key = procKey(p);
    used.add(key);
    let r = rows.get(key);
    if (!r) rows.set(key, r = newRow(key));
    r.tr.classList.toggle("ai", !!p.ai);
    r.name.style.marginLeft = (sort === "tree" ? p.depth * 18 : 0) + "px";
    setText(r.label, p.name);
    setText(r.pid, " " + p.pid);
    setText(r.lang, p.lang || "");
    setNumber(r.cpu, p.cpu, pct);
    r.cpu.classList.toggle("hot", p.cpu >= 50);
    r.cpu.classList.toggle("max", p.cpu >= 90);
    setText(r.mem, size(p.mem));
    drawBars(r.cpuSpark, p.cpuHist, 100, [50, 90]);
    drawLine(r.memSpark, p.memHist);
    r.proc = p;
    setText(r.net, p.net);
    r.net.disabled = !p.conns.length;
    setText(r.info, p.info);
    r.name.setAttribute("aria-expanded", String(open.has(key)));
    place(r.tr);
    if (open.has(key)) { fillDetail(r, p); place(r.detail); } else r.detail.remove();
  }
  for (const [key, r] of rows) if (!used.has(key)) {
    r.tr.remove(); r.detail.remove(); rows.delete(key);
    if (!snap.procs.some(p => procKey(p) === key)) open.delete(key);
  }
}

function newRow(key) {
  const r = { tr: el("tr", "row"), name: el("button", "name"), label: el("span"), pid: el("small"), lang: el("td"),
    cpu: el("span"), mem: el("span"), cpuSpark: newSpark(""), memSpark: newSpark("line"), net: el("button", "link"), info: el("td", "info"),
    detail: el("tr", "detail"), body: el("td"), shown: "" };
  const cell = (cls, ...kids) => { const td = el("td", cls); td.append(...kids); return td; };
  r.name.type = "button";
  r.name.append(r.label, r.pid);
  r.tr.append(cell("", r.name), r.lang, cell("n", r.cpu), cell("h", r.cpuSpark), cell("n", r.mem), cell("h", r.memSpark), cell("net", r.net), r.info);
  hoverSpark(r.cpuSpark, () => r.proc.cpuHist, pct);
  hoverSpark(r.memSpark, () => r.proc.memHist, v => size(v * 2 ** 20));
  r.net.onpointermove = e => showTip(e, netLines(r.proc, 15).join("\n"));
  r.net.onpointerleave = () => showTip();
  r.net.type = "button";
  r.net.onclick = e => {
    e.stopPropagation();
    onlyProc = { key, label: `${r.proc.name} ${r.proc.pid}` };
    $("search").value = ""; // die Suche galt den Prozessen
    showTab(true);
  };
  r.body.colSpan = 8;
  r.detail.append(r.body);
  r.tr.onclick = () => { open.has(key) ? open.delete(key) : open.add(key); renderRows(); };
  return r;
}

function newBars(slots, cls = "") {
  const s = svg("svg", cls);
  s.setAttribute("viewBox", `0 0 ${slots} 20`);
  s.setAttribute("preserveAspectRatio", "none");
  s.setAttribute("aria-hidden", "true");
  s.append(svg("path", "b"), svg("path", "w"), svg("path", "c"));
  return s;
}
const newSpark = cls => newBars(60, "spark " + cls);

// drawBars zeichnet je Messung einen Balken, der letzte steht rechts. levels: ab wann gelb, ab wann rot.
function drawBars(s, values, top, levels = [Infinity, Infinity]) {
  const d = ["", "", ""], slots = s.viewBox.baseVal.width;
  values.forEach((v, k) => {
    if (v / top < .015) return;
    const y = (20 - Math.max(1, Math.min(1, v / top) * 20)).toFixed(1);
    d[v >= levels[1] ? 2 : v >= levels[0] ? 1 : 0] += `M${slots - values.length + k},20V${y}h1.02V20z`;
  });
  d.forEach((p, i) => s.children[i].setAttribute("d", p));
}

// drawLine zeichnet nur die Oberkante, für Werte, die sich selten ändern: Als Fläche wären sie graue Klötze.
function drawLine(s, values) {
  const top = Math.max(1, ...values), first = s.viewBox.baseVal.width - values.length;
  s.children[1].setAttribute("d", "");
  s.children[2].setAttribute("d", "");
  s.children[0].setAttribute("d", !values.some(v => v) ? "" : values.map((v, k) => `${k ? "L" : "M"}${first + k},${(19 - v / top * 17).toFixed(1)}h1`).join(""));
}

function hoverSpark(s, values, format) {
  s.onpointermove = e => {
    const box = s.getBoundingClientRect(), v = values();
    const k = Math.min(v.length - 1, Math.max(0, Math.round((e.clientX - box.left) / box.width * 60) - 61 + v.length));
    showTip(e, `${format(v[k])} um ${time(snap.t - (v.length - 1 - k) * snap.interval)}\nSpitze ${format(Math.max(...v))}`);
  };
  s.onpointerleave = () => showTip();
}

// Namen fremder Rechner werden erst abgefragt, wenn jemand die Details öffnet.
const names = new Map();
async function askName(ip) {
  if (names.has(ip)) return;
  names.set(ip, "");
  try {
    const r = await fetch("api/name?ip=" + encodeURIComponent(ip), { headers: { "X-Token": token } });
    if (r.ok) names.set(ip, await r.json());
    if (names.get(ip)) render();
  } catch { names.delete(ip); }
}

function netLines(p, max) {
  if (!p.netKnown) return ["Ohne Administrator- oder root-Rechte nicht lesbar."];
  const lines = p.conns.map(c => `${c.count > 1 ? c.count + "× " : ""}${c.text}${names.get(c.ip) ? " · " + names.get(c.ip) : ""}`)
    .concat(p.listen.map(l => "lauscht: " + l));
  if (!lines.length) return ["Keine TCP-Verbindungen."];
  return lines.length > max ? lines.slice(0, max).concat(`… und ${lines.length - max} weitere (Zeile anklicken)`) : lines;
}

function fillDetail(r, p) {
  p.conns.forEach(c => c.ip && askName(c.ip));
  const lines = netLines(p, Infinity);
  const now = JSON.stringify([p.cmd, lines]);
  if (r.shown === now) return;
  r.shown = now;
  const net = el("ul");
  net.append(...lines.map(l => el("li", "", l)));
  r.body.replaceChildren(
    el("code", "", p.cmd || "Kommandozeile ohne Administrator- oder root-Rechte nicht lesbar."),
    el("p", "", `Gestartet: ${new Date(p.start).toLocaleString("de-DE")} · Gruppe: ${p.group}`), net);
}

let lastEvent = "";
function renderEvents() {
  const events = snap.events.filter(e => wanted(e.group));
  const key = JSON.stringify(events[0] || "") + events.length;
  if (key === lastEvent) return;
  lastEvent = key;
  const items = events.map(e => {
    const li = el("li", e.start ? "" : "gone");
    li.append(el("time", "", time(e.t)), el("span", "", `${e.name} ${e.start ? "gestartet" : "beendet"}`),
      el("small", "", `${e.group}${e.parent ? " · von " + e.parent : ""} · PID ${e.pid}`), el("small", "", e.cmd));
    li.title = e.cmd;
    return li;
  });
  $("events").replaceChildren(...(items.length ? items : [el("p", "hint", "Seit dem Start noch keine Änderung.")]));
}

// Netzwerk: eine Zeile je Ziel. Verbindungen zum selben Betreiber und Dienst gehören zusammen, auch über mehrere Adressen.
const targetKey = l => JSON.stringify([l.in, l.scope, l.who || l.addr, l.service]);

function renderNet() {
  const q = $("search").value.trim().toLowerCase(), scope = $("scope").value;
  const volume = counted();
  if (onlyProc && !snap.links.some(l => l.pid + "-" + l.procStart === onlyProc.key)) onlyProc = null;
  const list = snap.links.filter(l => wanted(l.group) && ($("ended").checked || !l.end) &&
    (!scope || (scope === "db" ? l.db : l.scope === scope)) &&
    (!onlyProc || l.pid + "-" + l.procStart === onlyProc.key) &&
    (!q || [l.name, String(l.pid), l.group, l.service, l.who, l.addr, String(l.port), names.get(l.ip)].some(t => t && t.toLowerCase().includes(q))));
  const targets = new Map();
  for (const l of list) {
    const key = targetKey(l);
    if (!targets.has(key)) targets.set(key, { key, links: [], open: 0, rx: 0, tx: 0, rxRate: 0, txRate: 0, counted: false, last: 0 });
    const t = targets.get(key);
    t.links.push(l);
    if (!l.end) t.open++;
    for (const f of ["rx", "tx", "rxRate", "txRate"]) t[f] += l[f];
    t.counted ||= l.counted;
    t.last = Math.max(t.last, l.end || snap.t);
  }
  const sorted = [...targets.values()].sort((a, b) =>
    (b.open > 0) - (a.open > 0) || b.rx + b.tx - a.rx - a.tx || b.open - a.open || b.last - a.last || a.key.localeCompare(b.key));

  $("procFilter").hidden = !onlyProc;
  if (onlyProc) setText($("procFilter"), `nur ${onlyProc.label} ✕`);
  const sum = f => sorted.reduce((n, t) => n + t[f], 0);
  setText($("netCount"), `${plural(sorted.length, "Ziel", "Ziele")} · ${sum("open")} offen` + (volume ? ` · ↓ ${bytes(sum("rxRate"))}/s ↑ ${bytes(sum("txRate"))}/s` : "") + (group ? ` · nur ${group}` : ""));
  setText($("volumeHint"), volume ? "Datenmengen zählen ab dem Start des Monitors."
    : snap.os === "windows" ? "Datenmengen gibt Windows nur frei, wenn der KI-Monitor als Administrator gestartet wurde."
    : "Datenmengen stehen hier nicht zur Verfügung.");
  $("netView").classList.toggle("novolume", !volume);
  setText($("netHist"), volume ? "Verlauf Datenrate" : "Verlauf offen");

  const body = $("targets");
  const used = new Set();
  let next = body.firstChild;
  const place = tr => { if (tr === next) next = next.nextSibling; else body.insertBefore(tr, next); };
  for (const t of sorted) {
    used.add(t.key);
    let r = targetRows.get(t.key);
    if (!r) targetRows.set(t.key, r = newTarget(t.key));
    const l = t.links[0], addrs = new Set(t.links.map(l => l.addr));
    r.tr.classList.toggle("ended", !t.open);
    setText(r.label, (l.in ? "← " : "→ ") + (l.who || names.get(l.ip) || l.addr));
    setText(r.sub, `${l.scope}${l.who || names.get(l.ip) ? " · " + (addrs.size > 1 ? addrs.size + " Adressen" : l.addr) : ""}`);
    setText(r.service, l.service);
    const procs = [...new Set(t.links.map(l => `${l.name} ${l.pid}`))];
    setText(r.procs, procs.slice(0, 3).join(", ") + (procs.length > 3 ? ` und ${procs.length - 3} weitere` : ""));
    setText(r.open, String(t.open));
    setText(r.seen, String(t.links.length));
    setText(r.rx, t.counted ? bytes(t.rx) : "–");
    setText(r.tx, t.counted ? bytes(t.tx) : "–");
    setText(r.rxRate, t.open && t.counted ? bytes(t.rxRate) + "/s" : "");
    setText(r.txRate, t.open && t.counted ? bytes(t.txRate) + "/s" : "");
    setText(r.last, t.open ? "jetzt" : time(t.last));
    r.spark.classList.toggle("line", !volume);
    r.hist = volume ? rateHistory(t.links) : openHistory(t.links);
    r.format = volume ? perSecond : v => plural(v, "Verbindung", "Verbindungen");
    if (volume) drawBars(r.spark, r.hist, Math.max(1, ...r.hist)); else drawLine(r.spark, r.hist);
    r.name.setAttribute("aria-expanded", String(openTargets.has(t.key)));
    place(r.tr);
    if (openTargets.has(t.key)) { fillTarget(r, t); place(r.detail); } else r.detail.remove();
  }
  for (const [key, r] of targetRows) if (!used.has(key)) { r.tr.remove(); r.detail.remove(); targetRows.delete(key); }
  $("noTargets").hidden = sorted.length > 0;
}

// Beide Verläufe haben je Messung einen Wert, der letzte ist die aktuelle.
const measured = () => Math.min(60, snap.history.length);
const openHistory = links => snap.history.slice(-measured()).map(p => links.filter(l => l.start <= p.t && (!l.end || l.end > p.t)).length);
function rateHistory(links) {
  const sums = new Array(measured()).fill(0);
  for (const l of links) {
    const hist = l.hist || [];
    // Eine beendete Verbindung lieferte ihren letzten Wert in der Messung vor ihrem Ende.
    const end = l.end ? snap.history.findIndex(p => p.t >= l.end) : snap.history.length;
    if (end < 0) continue;
    const last = end - (snap.history.length - sums.length) - 1;
    hist.forEach((v, i) => { const k = last - (hist.length - 1 - i); if (k >= 0) sums[k] += v; });
  }
  return sums;
}

function newTarget(key) {
  const r = { tr: el("tr", "row"), name: el("button", "name"), label: el("span"), sub: el("small", "sub"), service: el("td"), procs: el("td", "net"),
    open: el("td", "n"), seen: el("td", "n"), rx: el("span"), tx: el("span"), rxRate: el("small", "sub"), txRate: el("small", "sub"),
    last: el("td", "n"), spark: newSpark(""), detail: el("tr", "detail"), body: el("td") };
  const cell = (cls, ...kids) => { const td = el("td", cls); td.append(...kids); return td; };
  r.name.type = "button";
  r.name.append(r.label, r.sub);
  r.tr.append(cell("", r.name), r.service, r.procs, r.open, r.seen, cell("h", r.spark), cell("n v", r.rx, r.rxRate), cell("n v", r.tx, r.txRate), r.last);
  hoverSpark(r.spark, () => r.hist, v => r.format(v));
  r.body.colSpan = 9;
  r.detail.append(r.body);
  r.tr.onclick = () => { openTargets.has(key) ? openTargets.delete(key) : openTargets.add(key); renderNet(); };
  return r;
}

const maxLinks = 100;
function fillTarget(r, t) {
  new Set(t.links.map(l => l.ip)).forEach(ip => ip && askName(ip));
  const head = el("tr"), table = el("table");
  head.append(...["Prozess", "Eigener Port", "Gegenstelle", "Zuerst gesehen", "Dauer", "Zustand", "Empfangen", "Gesendet"].map((h, i) => el("th", i > 5 ? "v" : "", h)));
  table.append(head, ...t.links.slice(0, maxLinks).map(l => {
    const tr = el("tr", l.end ? "ended" : "");
    tr.append(...[`${l.name} ${l.pid}`, l.port, l.addr + (names.get(l.ip) ? " · " + names.get(l.ip) : ""), l.older ? "vor dem Monitor" : time(l.start),
      (l.older ? "über " : "") + span((l.end || snap.t) - l.start), l.end ? "beendet " + time(l.end) : "offen",
      l.counted ? bytes(l.rx) : "–", l.counted ? bytes(l.tx) : "–"].map((v, i) => el("td", i > 5 ? "v" : "", v)));
    return tr;
  }));
  r.body.replaceChildren(table);
  if (t.links.length > maxLinks) r.body.append(el("p", "hint", `… und ${t.links.length - maxLinks} weitere`));
}

addEventListener("resize", () => snap && render());
for (const id of ["search", "sort", "helpers", "scripts", "scope", "ended"]) $(id).addEventListener("input", () => snap && render());
$("aboutOpen").onclick = () => $("about").showModal();
$("tabProcs").onclick = () => showTab(false);
$("tabNet").onclick = () => showTab(true);
$("procFilter").onclick = () => { onlyProc = null; renderNet(); };
$("quit").onclick = async () => {
  try {
    const r = await fetch("api/quit", { method: "POST", headers: { "X-Token": token } });
    if (!r.ok) return showError("Beenden fehlgeschlagen: " + await r.text());
    ended = true;
    $("quit").hidden = true;
    showError("Der KI-Monitor ist beendet. Dieses Fenster kann geschlossen werden, die Werte unten sind der letzte Stand.");
  } catch { showError("Keine Verbindung zum KI-Monitor. Er läuft vermutlich nicht mehr."); }
};

// Der beim Start geöffnete Browser tauscht seinen Einmalschlüssel gegen den eigentlichen, der dann auch ein Neuladen übersteht.
async function login() {
  if (!token.startsWith("start-")) return;
  const r = await fetch("api/login", { method: "POST", headers: { "X-Token": token } });
  if (!r.ok) return;
  token = await r.json();
  history.replaceState(null, "", "#" + token);
}
login().catch(console.error).finally(poll);
