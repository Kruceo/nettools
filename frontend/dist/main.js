// Frontend for the Wails app. The Go side binds an `App` object exposed as
// window.go.main.App and pushes progress through Wails events.

const app = () => window.go.main.App;
const events = () => window.runtime.EventsOn;

const $ = (id) => document.getElementById(id);

/* ---------------------------- shared helpers ---------------------------- */

function toast(msg, isError = false) {
  const el = $("toast");
  el.textContent = msg;
  el.classList.toggle("error", isError);
  el.classList.add("show");
  clearTimeout(toast._t);
  toast._t = setTimeout(() => el.classList.remove("show"), 2600);
}

// FAILED marks a rejected guard() call. Bound methods that return nothing
// resolve to undefined, so undefined cannot double as the error signal.
const FAILED = Symbol("failed");

async function guard(fn, label) {
  try {
    return await fn();
  } catch (err) {
    toast(`${label}: ${err?.message ?? err}`, true);
    return FAILED;
  }
}

function fmt(v, digits = 2, suffix = "") {
  if (v === null || v === undefined || Number.isNaN(v)) return "—";
  return v.toFixed(digits) + suffix;
}

function setBusy(ui, busy) {
  ui.start.disabled = busy;
  ui.cancel.disabled = !busy;
  if (ui.export) ui.export.disabled = busy;
}

function csvEscape(v) {
  const s = v === null || v === undefined ? "" : String(v);
  return /[",\n]/.test(s) ? `"${s.replace(/"/g, '""')}"` : s;
}

function toCSV(header, rows) {
  return [header, ...rows].map((r) => r.map(csvEscape).join(",")).join("\n") + "\n";
}

/* -------------------------------- tabs -------------------------------- */

document.querySelectorAll(".tab").forEach((tab) => {
  tab.addEventListener("click", () => {
    document.querySelectorAll(".tab").forEach((t) => t.classList.remove("active"));
    document.querySelectorAll(".pane").forEach((p) => p.classList.remove("active"));
    tab.classList.add("active");
    $(`pane-${tab.dataset.tab}`).classList.add("active");
    selectLog(tab.dataset.tab);
  });
});

/* ------------------------------- language ------------------------------ */

$("langSelect").addEventListener("change", (e) => {
  applyLang(e.target.value);
});

/* ---------------------------- version label ---------------------------- */

const versionUI = {
  label: $("versionLabel"),
  text: $("versionText"),
};

const versionState = { url: "", outdated: false };

function renderVersion(st) {
  if (!st) return;
  versionState.url = st.url || "";
  versionState.outdated = Boolean(st.update_available);
  versionUI.text.textContent = st.current || "dev";
  versionUI.label.classList.toggle("outdated", versionState.outdated);

  const title = versionState.outdated
    ? t("version.updateAvailable", st.latest)
    : t("version.upToDate", st.current);
  versionUI.label.title = title;
  versionUI.label.setAttribute("aria-label", title);
}

versionUI.label.addEventListener("click", async () => {
  if (!versionState.outdated || !versionState.url) return;
  await guard(() => app().OpenRelease(versionState.url), "Open release");
});

events()("update:status", renderVersion);

/* ------------------------------ TCP PING ------------------------------ */

const tcpUI = {
  form: $("tcpForm"),
  hosts: $("tcpHosts"),
  ports: $("tcpPorts"),
  count: $("tcpCount"),
  interval: $("tcpInterval"),
  timeout: $("tcpTimeout"),
  workers: $("tcpWorkers"),
  start: $("tcpStart"),
  cancel: $("tcpCancel"),
  export: $("tcpExport"),
  bar: $("tcpBar"),
  status: $("tcpStatus"),
  log: $("tcpLog"),
  counter: $("tcpCounter"),
  table: $("tcpTable").querySelector("tbody"),
};

const tcpState = { attempts: [], summaries: [], total: 0, done: 0 };

function tcpAppend(line) {
  tcpUI.log.textContent += line + "\n";
  tcpUI.log.scrollTop = tcpUI.log.scrollHeight;
}

events()("tcp:started", () => {
  setBusy(tcpUI, true);
  tcpUI.export.disabled = true;
  tcpState.attempts = [];
  tcpState.summaries = [];
  tcpState.total = 0;
  tcpState.done = 0;
  tcpUI.table.innerHTML = "";
  tcpUI.log.textContent = "";
  tcpUI.counter.textContent = "";
  tcpUI.bar.style.width = "0%";
  tcpUI.status.textContent = t("common.starting");
});

let tcpSubmitting = false;
tcpUI.form.addEventListener("submit", async (e) => {
  e.preventDefault();
  if (tcpSubmitting || tcpUI.start.disabled) return;
  tcpSubmitting = true;
  await guard(
    () =>
      app().StartTCPPing({
        hosts: tcpUI.hosts.value,
        ports: tcpUI.ports.value,
        count: Number(tcpUI.count.value) || 10,
        intervalMs: Math.round((Number(tcpUI.interval.value) || 0) * 1000),
        timeoutMs: Math.round((Number(tcpUI.timeout.value) || 3) * 1000),
        workers: Number(tcpUI.workers.value) || 200,
        lang: I18N.lang,
      }),
    "TCP ping",
  );
  tcpSubmitting = false;
});

tcpUI.cancel.addEventListener("click", () => app().Cancel());

tcpUI.export.addEventListener("click", async () => {
  const csv = toCSV(
    ["host", "port", "sent", "recv", "loss_pct", "min_ms", "avg_ms", "max_ms", "last_error"],
    tcpState.summaries.map((s) => [
      s.host, s.port, s.sent, s.recv, s.loss_pct,
      s.min_ms, s.avg_ms, s.max_ms, s.last_error,
    ]),
  );
  const path = await guard(
    () => app().SaveCSV("tcp-ping.csv", csv, I18N.lang),
    "Export",
  );
  if (path) toast(t("msg.csvSaved", path));
});

events()("tcp:attempt", (a) => {
  tcpState.attempts.push(a);
  tcpAppend(
    a.ok
      ? `${a.host}:${a.port}  OK    ${fmt(a.rtt_ms)} ms`
      : `${a.host}:${a.port}  FAIL  ${a.error}`,
  );
});

function tcpRowHTML(s) {
  const lossClass = s.loss_pct === 0 ? "ok" : s.loss_pct < 100 ? "warn" : "fail";
  return `
    <td>${s.host}</td>
    <td>${s.port}</td>
    <td>${s.sent}</td>
    <td>${s.recv}</td>
    <td class="${lossClass}">${fmt(s.loss_pct, 1, "%")}</td>
    <td>${s.min_ms ? fmt(s.min_ms) : "—"}</td>
    <td>${s.avg_ms ? fmt(s.avg_ms) : "—"}</td>
    <td>${s.max_ms ? fmt(s.max_ms) : "—"}</td>
    <td class="muted">${s.last_error ?? ""}</td>`;
}

// Upsert the pair's row so the table fills while the run is still going.
function tcpUpsertRow(s) {
  const key = `${s.host}:${s.port}`;
  const idx = tcpState.summaries.findIndex((x) => `${x.host}:${x.port}` === key);
  if (idx >= 0) {
    tcpState.summaries[idx] = s;
    tcpUI.table.children[idx].innerHTML = tcpRowHTML(s);
  } else {
    tcpState.summaries.push(s);
    const tr = document.createElement("tr");
    tr.innerHTML = tcpRowHTML(s);
    tcpUI.table.appendChild(tr);
  }
}

// Live per-attempt totals: table only.
events()("tcp:update", tcpUpsertRow);

// Final per-pair summary: table row plus the log line.
events()("tcp:summary", (s) => {
  tcpUpsertRow(s);
  tcpAppend(
    t("msg.tcpSum", s.host, s.port, s.sent, s.recv,
      fmt(s.loss_pct, 1, "%"), fmt(s.min_ms), fmt(s.avg_ms), fmt(s.max_ms)),
  );
});

events()("tcp:progress", (done, total) => {
  tcpState.done = done;
  tcpState.total = total;
  const pct = total ? Math.round((done / total) * 100) : 0;
  tcpUI.bar.style.width = `${pct}%`;
  tcpUI.status.textContent = `${done}/${total} (${pct}%)`;
  tcpUI.counter.textContent = t("msg.attempts", tcpState.attempts.length);
});

events()("tcp:error", (msg) => {
  tcpAppend(`${t("msg.errorPrefix")}: ${msg}`);
  toast(msg, true);
});

events()("tcp:done", () => {
  setBusy(tcpUI, false);
  tcpUI.export.disabled = tcpState.summaries.length === 0;
  tcpAppend(t("tcp.finished"));
});

/* --------------------------------- MTR --------------------------------- */

const mtrUI = {
  form: $("mtrForm"),
  target: $("mtrTarget"),
  interval: $("mtrInterval"),
  maxHop: $("mtrMaxHop"),
  start: $("mtrStart"),
  cancel: $("mtrCancel"),
  barWrap: $("mtrBarWrap"),
  status: $("mtrStatus"),
  log: $("mtrLog"),
  counter: $("mtrCounter"),
  table: $("mtrTable").querySelector("tbody"),
};

const mtrState = { rounds: 0, running: false };

function mtrAppend(line) {
  mtrUI.log.textContent += line + "\n";
  // Keep the pane light on long sessions.
  const lines = mtrUI.log.textContent.split("\n");
  if (lines.length > 400) mtrUI.log.textContent = lines.slice(-300).join("\n");
  mtrUI.log.scrollTop = mtrUI.log.scrollHeight;
}

// lossClass colors a hop the way WinMTR does: loss is what matters.
function lossClass(loss) {
  if (loss === 0) return "ok";
  if (loss < 100) return "warn";
  return "fail";
}

// renderHops redraws the accumulated statistics table.
function renderHops(hops) {
  mtrUI.table.innerHTML = "";
  for (const h of hops) {
    const tr = document.createElement("tr");
    const dead = h.host === "*" || !h.sent;
    tr.innerHTML = `
      <td>${h.index}</td>
      <td class="${dead ? "muted" : ""}">${h.host}</td>
      <td class="${lossClass(h.loss)}">${dead ? "100%" : fmt(h.loss, 0, "%")}</td>
      <td>${h.sent}</td>
      <td class="${h.recv ? "" : "fail"}">${h.recv}</td>
      <td>${h.recv ? fmt(h.best, 1) : "—"}</td>
      <td>${h.recv ? fmt(h.avg, 1) : "—"}</td>
      <td>${h.recv ? fmt(h.worst, 1) : "—"}</td>
      <td>${h.recv ? fmt(h.stdev, 1) : "—"}</td>
      <td>${h.recv ? fmt(h.last, 1) : "—"}</td>`;
    mtrUI.table.appendChild(tr);
  }
  const hopCount = mtrUI.table.children.length;
  mtrUI.counter.textContent = t("mtr.rounds", mtrState.rounds, hopCount);
}

mtrUI.form.addEventListener("submit", async (e) => {
  e.preventDefault();
  mtrUI.table.innerHTML = "";
  mtrUI.log.textContent = "";
  mtrUI.counter.textContent = "";
  mtrState.rounds = 0;
  mtrUI.status.textContent = t("common.running");
  mtrUI.barWrap.classList.remove("done");
  mtrUI.barWrap.classList.add("running");

  const ok = await guard(
    () =>
      app().StartMTR({
        target: mtrUI.target.value,
        rounds: 0, // run until stopped
        maxHop: Number(mtrUI.maxHop.value) || 30,
        lang: I18N.lang,
      }),
    "MTR",
  );
  if (ok === FAILED) {
    mtrUI.status.textContent = t("common.ready");
    mtrUI.barWrap.classList.remove("running");
    return;
  }
  mtrState.running = true;
  mtrUI.start.disabled = true;
  mtrUI.cancel.disabled = false;
});

mtrUI.cancel.addEventListener("click", async () => {
  mtrUI.cancel.disabled = true;
  mtrUI.status.textContent = t("common.cancelling");
  await app().Cancel();
});

events()("mtr:line", (line) => mtrAppend(line));

// The builtin engine needs ICMP permission; show the per-OS hint inline.
events()("mtr:privileges", (msg) => {
  mtrAppend(`${t("msg.errorPrefix")}: ${msg}`);
  mtrStop(t("mtr.needsPrivileges"));
  toast(t("mtr.needsPrivileges"), true);
});

events()("mtr:stats", (hops, rounds) => {
  mtrState.rounds = rounds;
  renderHops(hops || []);
  mtrUI.status.textContent = t("mtr.running", rounds);
});

events()("mtr:error", (msg) => {
  mtrAppend(`${t("msg.errorPrefix")}: ${msg}`);
  toast(msg, true);
});

const mtrStop = (label) => {
  mtrState.running = false;
  mtrUI.start.disabled = false;
  mtrUI.cancel.disabled = true;
  mtrUI.barWrap.classList.remove("running");
  mtrUI.barWrap.classList.add("done");
  mtrUI.status.textContent = label;
};

events()("mtr:cancelled", () => {
  mtrStop(t("mtr.stopped"));
  mtrAppend(t("mtr.stopped"));
});

events()("mtr:done", (rounds) => {
  mtrStop(t("common.completed"));
  mtrAppend(t("mtr.finished", rounds ?? mtrState.rounds));
});

/* --------------------------- DISCOVERY ICMP --------------------------- */

const icmpUI = {
  form: $("icmpForm"),
  network: $("icmpNetwork"),
  workers: $("icmpWorkers"),
  count: $("icmpCount"),
  timeout: $("icmpTimeout"),
  start: $("icmpStart"),
  cancel: $("icmpCancel"),
  export: $("icmpExport"),
  bar: $("icmpBar"),
  status: $("icmpStatus"),
  log: $("icmpLog"),
  counter: $("icmpCounter"),
  table: $("icmpTable").querySelector("tbody"),
};

const icmpState = { results: [] };

function icmpAppend(line) {
  icmpUI.log.textContent += line + "\n";
  icmpUI.log.scrollTop = icmpUI.log.scrollHeight;
}

icmpUI.form.addEventListener("submit", async (e) => {
  e.preventDefault();
  icmpState.results = [];
  icmpUI.table.innerHTML = "";
  icmpUI.log.textContent = "";
  icmpUI.counter.textContent = "";
  icmpUI.bar.style.width = "0%";
  icmpUI.status.textContent = t("common.starting");

  const n = await guard(() => app().DiscoveryHostCount(icmpUI.network.value), "Network");
  if (n === FAILED) {
    icmpUI.status.textContent = t("common.ready");
    return;
  }

  setBusy(icmpUI, true);
  icmpAppend(t("icmp.scanning", n, icmpUI.network.value));
  const ok = await guard(
    () =>
      app().StartDiscovery({
        network: icmpUI.network.value,
        workers: Number(icmpUI.workers.value) || 50,
        pingCount: Number(icmpUI.count.value) || 5,
        timeoutMs: Number(icmpUI.timeout.value) || 1000,
        lang: I18N.lang,
      }),
    "Discovery",
  );
  if (ok === FAILED) {
    setBusy(icmpUI, false);
    icmpUI.status.textContent = t("common.ready");
  }
});

icmpUI.cancel.addEventListener("click", () => app().Cancel());

icmpUI.export.addEventListener("click", async () => {
  const csv = toCSV(
    ["subnet", "found", "found_ip", "attempts", "packet_loss"],
    icmpState.results.map((r) => [r.subnet, r.found, r.found_ip, r.attempts, r.packet_loss]),
  );
  const path = await guard(
    () => app().SaveCSV("discovery.csv", csv, I18N.lang),
    "Export",
  );
  if (path) toast(t("msg.csvSavedGeneric", path));
});

events()("discovery:result", (r, done, total) => {
  const pct = total ? Math.floor((done / total) * 100) : 0;
  icmpUI.bar.style.width = `${pct}%`;
  icmpUI.status.textContent = `${done}/${total} (${pct}%)`;
  if (!r.found) return;
  icmpState.results.push(r);
  const status = r.cancelled ? "CANCELLED" : r.found ? "FOUND" : "-";
  const cls = r.cancelled ? "warn" : r.found ? "ok" : "muted";

  const tr = document.createElement("tr");
  tr.innerHTML = `
    <td>${r.subnet}</td>
    <td class="${cls}">${status}</td>
    <td>${r.found_ip || "—"}</td>
    <td>${r.attempts}</td>
    <td class="muted">${r.packet_loss || ""}</td>`;
  icmpUI.table.appendChild(tr);

  icmpAppend(`${r.subnet}\t${status}\t${r.found_ip || ""}\ttries:${r.attempts}`);
  icmpUI.counter.textContent = t("icmp.hostsFound", icmpState.results.length);

});

events()("discovery:cancelled", () => {
  setBusy(icmpUI, false);
  icmpUI.export.disabled = icmpState.results.length === 0;
  icmpUI.status.textContent = "CANCELLED";
});

events()("discovery:error", (msg) => {
  setBusy(icmpUI, false);
  icmpUI.export.disabled = icmpState.results.length === 0;
  icmpAppend(`${t("msg.errorPrefix")}: ${msg}`);
  toast(msg, true);
});

events()("discovery:privileges", (msg) => {
  icmpAppend(`${t("msg.errorPrefix")}: ${msg}`);
  setBusy(icmpUI, false);
  icmpUI.status.textContent = t("icmp.needsPrivileges");
  toast(t("icmp.needsPrivileges"), true);
});

events()("discovery:done", () => {
  setBusy(icmpUI, false);
  icmpUI.export.disabled = icmpState.results.length === 0;
  icmpAppend(t("icmp.finished"));
});

/* ----------------------------- LOGS ----------------------------- */

const logsPanel = $("logsPanel");
const logsToggle = $("logsToggle");
const logsClose = $("logsClose");
const toolLogs = { tcp: $("tcpLog"), mtr: $("mtrLog"), icmp: $("icmpLog") };

function setLogsOpen(open, restoreFocus = true) {
  const wasOpen = !logsPanel.hidden;
  logsPanel.hidden = !open;
  logsToggle.setAttribute("aria-expanded", String(open));
  if (open) {
    const log = logsPanel.querySelector(".log:not([hidden])");
    if (log) log.scrollTop = log.scrollHeight;
    logsClose.focus();
  } else if (wasOpen && restoreFocus) {
    logsToggle.focus();
  }
}

function selectLog(tool) {
  const log = toolLogs[tool];
  logsToggle.hidden = !log;
  for (const item of Object.values(toolLogs)) item.hidden = item !== log;
  if (!log) setLogsOpen(false, false);
  else if (!logsPanel.hidden) log.scrollTop = log.scrollHeight;
}

logsToggle.addEventListener("click", () => setLogsOpen(logsPanel.hidden));
logsClose.addEventListener("click", () => setLogsOpen(false));
document.addEventListener("keydown", (event) => {
  if (event.key === "Escape" && !logsPanel.hidden) setLogsOpen(false);
});

/* ----------------------------- DIAGNOSTICS ----------------------------- */

const diagUI = {
  form: $("diagForm"),
  target: $("diagTarget"),
  ping: $("diagPing"),
  tcp: $("diagTcp"),
  ports: $("diagPorts"),
  timeout: $("diagTimeout"),
  start: $("diagStart"),
  cancel: $("diagCancel"),
  save: $("diagSave"),
  copy: $("diagCopy"),
  clear: $("diagClear"),
  barWrap: $("diagBarWrap"),
  status: $("diagStatus"),
  report: $("diagReport"),
};

let diagText = "";

function diagWrite(text, cls) {
  const span = document.createElement("span");
  span.className = cls;
  span.textContent = text;
  diagUI.report.appendChild(span);
  diagUI.report.scrollTop = diagUI.report.scrollHeight;
  diagText += text + "\n";
  diagUI.copy.disabled = false;
}

diagUI.form.addEventListener("submit", async (e) => {
  e.preventDefault();
  diagUI.report.textContent = "";
  diagText = "";
  diagUI.copy.disabled = true;
  diagUI.status.textContent = t("common.running");
  diagUI.barWrap.classList.remove("done");
  diagUI.barWrap.classList.add("running");

  const ok = await guard(
    () =>
      app().StartDiagnostic({
        target: diagUI.target.value,
        pingCount: Number(diagUI.ping.value) || 20,
        tcpCount: Number(diagUI.tcp.value) || 20,
        portChecks: Number(diagUI.ports.value) || 10,
        timeoutMs: Math.round((Number(diagUI.timeout.value) || 5) * 1000),
        lang: I18N.lang,
      }),
    "Diagnostics",
  );
  if (ok === FAILED) {
    diagUI.status.textContent = t("common.ready");
    diagUI.barWrap.classList.remove("running");
    return;
  }
  diagUI.start.disabled = true;
  diagUI.cancel.disabled = false;
  diagUI.save.disabled = true;
});

diagUI.cancel.addEventListener("click", () => app().Cancel());

diagUI.clear.addEventListener("click", () => {
  diagUI.report.textContent = "";
  diagText = "";
  diagUI.copy.disabled = true;
  diagUI.status.textContent = t("common.ready");
  diagUI.save.disabled = true;
  diagUI.barWrap.classList.remove("running", "done");
});

diagUI.copy.addEventListener("click", async () => {
  try {
    const copied = window.runtime.ClipboardSetText
      ? await window.runtime.ClipboardSetText(diagText)
      : await navigator.clipboard.writeText(diagText);
    if (copied === false) throw new Error();
    toast(t("diag.copied"));
  } catch {
    toast(t("diag.copyFailed"), true);
  }
});

diagUI.save.addEventListener("click", async () => {
  const stamp = new Date().toISOString().slice(0, 19).replace(/[:T]/g, "-");
  const path = await guard(
    () => app().SaveText(`diagnostic_${stamp}.txt`, diagText, I18N.lang),
    "Save",
  );
  if (path) toast(t("diag.saved", path));
});

events()("diag:section", (title) => diagWrite(title, "sec"));

events()("diag:line", (line) => {
  let cls = "line";
  if (line.startsWith("✓")) cls += " ok";
  else if (line.startsWith("❌")) cls += " fail";
  else if (line.startsWith("⚠")) cls += " warn";
  diagWrite(line, cls);
});

events()("diag:done", () => {
  diagUI.start.disabled = false;
  diagUI.cancel.disabled = true;
  diagUI.save.disabled = diagText.length === 0;
  diagUI.status.textContent = t("common.completed");
  diagUI.barWrap.classList.remove("running");
  diagUI.barWrap.classList.add("done");
});

/* -------------------------------- boot -------------------------------- */

applyLang(detectLang());

guard(async () => {
  const info = await app().Info();
  document.body.classList.toggle("mac", info.os === "macOS");
  versionUI.text.textContent = info.version || "dev";
}, "Info");

// Ask once for the update status; the backend keeps checking on its own and
// pushes "update:status" whenever the answer changes.
guard(() => app().VersionStatus(false).then(renderVersion), "Version");
