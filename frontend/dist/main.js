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

async function guard(fn, label) {
  try {
    return await fn();
  } catch (err) {
    toast(`${label}: ${err?.message ?? err}`, true);
    return undefined;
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
  });
});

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

tcpUI.form.addEventListener("submit", async (e) => {
  e.preventDefault();
  tcpState.attempts = [];
  tcpState.summaries = [];
  tcpState.total = 0;
  tcpState.done = 0;
  tcpUI.table.innerHTML = "";
  tcpUI.log.textContent = "";
  tcpUI.counter.textContent = "";
  tcpUI.bar.style.width = "0%";
  tcpUI.status.textContent = "Iniciando…";

  const ok = await guard(
    () =>
      app().StartTCPPing({
        hosts: tcpUI.hosts.value,
        ports: tcpUI.ports.value,
        count: Number(tcpUI.count.value) || 10,
        intervalMs: Math.round((Number(tcpUI.interval.value) || 0) * 1000),
        timeoutMs: Math.round((Number(tcpUI.timeout.value) || 3) * 1000),
        workers: Number(tcpUI.workers.value) || 200,
      }),
    "TCP ping",
  );
  if (ok === undefined) {
    tcpUI.status.textContent = "Pronto";
    return;
  }
  setBusy(tcpUI, true);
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
  const path = await guard(() => app().SaveCSV("tcp-ping.csv", csv), "Exportar");
  if (path) toast(`Resumo salvo em ${path}`);
});

events()("tcp:attempt", (a) => {
  tcpState.attempts.push(a);
  tcpAppend(
    a.ok
      ? `${a.host}:${a.port}  OK    ${fmt(a.rtt_ms)} ms`
      : `${a.host}:${a.port}  FAIL  ${a.error}`,
  );
});

events()("tcp:summary", (s) => {
  tcpState.summaries.push(s);
  const tr = document.createElement("tr");
  const lossClass = s.loss_pct === 0 ? "ok" : s.loss_pct < 100 ? "warn" : "fail";
  tr.innerHTML = `
    <td>${s.host}</td>
    <td>${s.port}</td>
    <td>${s.sent}</td>
    <td>${s.recv}</td>
    <td class="${lossClass}">${fmt(s.loss_pct, 1, "%")}</td>
    <td>${s.min_ms ? fmt(s.min_ms) : "—"}</td>
    <td>${s.avg_ms ? fmt(s.avg_ms) : "—"}</td>
    <td>${s.max_ms ? fmt(s.max_ms) : "—"}</td>
    <td class="muted">${s.last_error ?? ""}</td>`;
  tcpUI.table.appendChild(tr);
  tcpAppend(
    `SUM ${s.host}:${s.port}  env:${s.sent} recv:${s.recv} perda:${fmt(s.loss_pct, 1, "%")} ` +
      `rtt(min/med/max): ${fmt(s.min_ms)} / ${fmt(s.avg_ms)} / ${fmt(s.max_ms)}`,
  );
});

events()("tcp:progress", (done, total) => {
  tcpState.done = done;
  tcpState.total = total;
  const pct = total ? Math.round((done / total) * 100) : 0;
  tcpUI.bar.style.width = `${pct}%`;
  tcpUI.status.textContent = `${done}/${total} (${pct}%)`;
  tcpUI.counter.textContent = `${tcpState.attempts.length} tentativas`;
});

events()("tcp:error", (msg) => {
  tcpAppend(`ERRO: ${msg}`);
  toast(msg, true);
});

events()("tcp:done", () => {
  setBusy(tcpUI, false);
  tcpUI.export.disabled = tcpState.summaries.length === 0;
  tcpAppend("TCP ping finalizado.");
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
  icmpUI.status.textContent = "Iniciando…";

  const n = await guard(() => app().Subnets(icmpUI.network.value), "Rede");
  if (n === undefined) {
    icmpUI.status.textContent = "Pronto";
    return;
  }

  const ok = await guard(
    () =>
      app().StartDiscovery({
        network: icmpUI.network.value,
        workers: Number(icmpUI.workers.value) || 50,
        pingCount: Number(icmpUI.count.value) || 5,
        timeoutMs: Number(icmpUI.timeout.value) || 1000,
      }),
    "Discovery",
  );
  if (ok === undefined) {
    icmpUI.status.textContent = "Pronto";
    return;
  }
  setBusy(icmpUI, true);
  icmpAppend(`Varrendo ${n} sub-rede(s) /24 a partir de ${icmpUI.network.value}`);
});

icmpUI.cancel.addEventListener("click", () => app().Cancel());

icmpUI.export.addEventListener("click", async () => {
  const csv = toCSV(
    ["subnet", "found", "found_ip", "attempts", "packet_loss"],
    icmpState.results.map((r) => [r.subnet, r.found, r.found_ip, r.attempts, r.packet_loss]),
  );
  const path = await guard(() => app().SaveCSV("discovery.csv", csv), "Exportar");
  if (path) toast(`CSV salvo em ${path}`);
});

events()("discovery:result", (r, done, total) => {
  icmpState.results.push(r);
  const status = r.cancelled ? "CANCELADO" : r.found ? "FOUND" : "NONE";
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
  icmpUI.counter.textContent = `${icmpState.results.length} /24`;

  const pct = total ? Math.round((done / total) * 100) : 0;
  icmpUI.bar.style.width = `${pct}%`;
  icmpUI.status.textContent = `${done}/${total} (${pct}%)`;
});

events()("discovery:error", (msg) => {
  icmpAppend(`ERRO: ${msg}`);
  toast(msg, true);
});

events()("discovery:done", () => {
  setBusy(icmpUI, false);
  icmpUI.export.disabled = icmpState.results.length === 0;
  icmpAppend("Varredura concluída.");
});

/* ----------------------------- DIAGNÓSTICO ----------------------------- */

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
}

diagUI.form.addEventListener("submit", async (e) => {
  e.preventDefault();
  diagUI.report.textContent = "";
  diagText = "";
  diagUI.status.textContent = "Executando…";
  diagUI.barWrap.classList.remove("done");

  const ok = await guard(
    () =>
      app().StartDiagnostic({
        target: diagUI.target.value,
        pingCount: Number(diagUI.ping.value) || 20,
        tcpCount: Number(diagUI.tcp.value) || 20,
        portChecks: Number(diagUI.ports.value) || 10,
        timeoutMs: Math.round((Number(diagUI.timeout.value) || 5) * 1000),
      }),
    "Diagnóstico",
  );
  if (ok === undefined) {
    diagUI.status.textContent = "Pronto";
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
  diagUI.status.textContent = "Pronto";
  diagUI.save.disabled = true;
});

diagUI.save.addEventListener("click", async () => {
  const stamp = new Date().toISOString().slice(0, 19).replace(/[:T]/g, "-");
  const path = await guard(
    () => app().SaveText(`diagnostico_${stamp}.txt`, diagText),
    "Salvar",
  );
  if (path) toast(`Relatório salvo em ${path}`);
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
  diagUI.status.textContent = "Concluído";
  diagUI.barWrap.classList.add("done");
});

/* -------------------------------- boot -------------------------------- */

guard(async () => {
  const info = await app().Info();
  $("hostInfo").textContent = `${info.os} · ${info.cpu} · ${info.go}`;
  document.body.classList.toggle("mac", info.os === "macOS");
}, "Info");