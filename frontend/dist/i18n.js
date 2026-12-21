// Translation catalog for the UI. The Go backend keeps its own copy for the
// diagnostic report, dialogs and errors (see internal/i18n).

const I18N = {
  supported: ["en-US", "pt-BR"],
  names: { "en-US": "English (US)", "pt-BR": "Português (Brasil)" },
  lang: "en-US",
  dict: {},
  strings: {
    "en-US": {
      "tabs.tcp": "TCP Ping",
      "tabs.mtr": "MTR",
      "tabs.icmp": "ICMP Discovery",
      "tabs.diag": "Diagnostics",

      "common.start": "Start",
      "common.stop": "Stop",
      "common.run": "Run",
      "common.cancel": "Cancel",
      "common.export": "Export CSV",
      "common.save": "Save report",
      "common.clear": "Clear",
      "common.ready": "Ready",
      "common.starting": "Starting…",
      "common.running": "Running…",
      "common.cancelling": "Stopping…",
      "common.completed": "Completed",

      "tcp.hosts": "Hosts <span class=\"hint\" tabindex=\"0\" role=\"note\" data-tip=\"Hostnames, IPs or CIDR networks, separated by commas, e.g. 1.1.1.1,192.168.1.0/30\">i</span>",
      "tcp.ports": "Ports <span class=\"hint\" tabindex=\"0\" role=\"note\" data-tip=\"Comma-separated ports or inclusive ranges, e.g. 443,80,1000-2000\">i</span>",
      "tcp.attempts": "Attempts",
      "tcp.interval": "Interval (s)",
      "tcp.timeout": "Timeout (s)",
      "tcp.workers": "Concurrency",
      "tcp.logTitle": "Attempt log",
      "tcp.summaryTitle": "Summary per host:port",
      "tcp.colHost": "Host",
      "tcp.colPort": "Port",
      "tcp.colSent": "Sent",
      "tcp.colRecv": "Recv",
      "tcp.colLoss": "Loss",
      "tcp.colMin": "Min",
      "tcp.colAvg": "Avg",
      "tcp.colMax": "Max",
      "tcp.colError": "Last error",
      "tcp.finished": "TCP ping finished.",

      "mtr.target": "Target <span class=\"hint\" tabindex=\"0\" role=\"note\" data-tip=\"Domain name or IP address to trace\">i</span>",
      "mtr.interval": "Interval (s)",
      "mtr.maxHop": "Max hops",
      "mtr.rawTitle": "Raw output",
      "mtr.hopsTitle": "Hops",
      "mtr.colHop": "Hop",
      "mtr.colHost": "Host",
      "mtr.colLoss": "Loss %",
      "mtr.colSent": "Sent",
      "mtr.colRecv": "Recv",
      "mtr.colLast": "Last",
      "mtr.colAvg": "Avg",
      "mtr.colBest": "Best",
      "mtr.colWorst": "Worst",
      "mtr.colStDev": "StDev",
      "mtr.finished": "Trace finished after %s round(s).",
      "mtr.noHops": "No hop could be resolved — check the raw output.",
      "mtr.running": "Tracing… round %s",
      "mtr.stopped": "Trace stopped.",
      "mtr.rounds": "%s rounds · %s hops",
      "mtr.needsPrivileges": "ICMP blocked: tracing needs permission (see log for the fix on your OS)",

      "icmp.network": "Network (CIDR) <span class=\"hint\" tabindex=\"0\" role=\"note\" data-tip=\"IPv4 network in CIDR form, e.g. 10.0.0.0/22\">i</span>",
      "icmp.workers": "Concurrency",
      "icmp.count": "Packets/IP",
      "icmp.timeout": "Timeout (ms)",
      "icmp.resultsTitle": "Responding hosts",
      "icmp.logTitle": "Log",
      "icmp.colSubnet": "Subnet",
      "icmp.colStatus": "Status",
      "icmp.colFound": "Found IP",
      "icmp.colTries": "Tries",
      "icmp.colLoss": "Loss",
      "icmp.finished": "Scan finished.",
      "icmp.scanning": "Scanning %s addresses in %s",
      "icmp.hostsFound": "%s hosts found",
      "icmp.needsPrivileges": "ICMP blocked: the scan needs permission (see log for the fix on your OS)",

      "diag.target": "Target <span class=\"hint\" tabindex=\"0\" role=\"note\" data-tip=\"Domain, IP or host:port, e.g. example.com:443\">i</span>",
      "diag.ping": "ICMP packets",
      "diag.tcp": "TCP attempts",
      "diag.ports": "Tests/port",
      "diag.timeout": "Timeout (s)",
      "diag.saved": "Report saved to %s",
      "diag.reportTitle": "Report",
      "diag.copy": "Copy report",
      "diag.copied": "Report copied",
      "diag.copyFailed": "Could not copy the report",
      "logs.title": "Logs",
      "logs.close": "Close",

      "msg.error": "Error: %s",
      "msg.errorPrefix": "ERROR",
      "msg.attempts": "%s attempts",
      "msg.subnets": "%s /24",
      "msg.csvSaved": "Summary saved to %s",
      "msg.csvSavedGeneric": "CSV saved to %s",
      "msg.tcpSum": "SUM %s:%d  sent:%d recv:%d loss:%s  rtt(min/avg/max): %s / %s / %s",
      "msg.lang": "Language",

      "version.title": "Version",
      "version.upToDate": "Version %s — up to date",
      "version.updateAvailable": "Version %s available — click to open",
      "version.current": "Version %s",
    },
    "pt-BR": {
      "tabs.tcp": "TCP Ping",
      "tabs.mtr": "MTR",
      "tabs.icmp": "Discovery ICMP",
      "tabs.diag": "Diagnóstico",

      "common.start": "Iniciar",
      "common.stop": "Parar",
      "common.run": "Executar",
      "common.cancel": "Cancelar",
      "common.export": "Exportar CSV",
      "common.save": "Salvar relatório",
      "common.clear": "Limpar",
      "common.ready": "Pronto",
      "common.starting": "Iniciando…",
      "common.running": "Executando…",
      "common.cancelling": "Parando…",
      "common.completed": "Concluído",

      "tcp.hosts": "Hosts <span class=\"hint\" tabindex=\"0\" role=\"note\" data-tip=\"Domínios, IPs ou redes CIDR separados por vírgula, ex.: 1.1.1.1,192.168.1.0/30\">i</span>",
      "tcp.ports": "Portas <span class=\"hint\" tabindex=\"0\" role=\"note\" data-tip=\"Portas ou intervalos inclusivos separados por vírgula, ex.: 443,80,1000-2000\">i</span>",
      "tcp.attempts": "Tentativas",
      "tcp.interval": "Intervalo (s)",
      "tcp.timeout": "Timeout (s)",
      "tcp.workers": "Concorrência",
      "tcp.logTitle": "Log de tentativas",
      "tcp.summaryTitle": "Resumo por host:porta",
      "tcp.colHost": "Host",
      "tcp.colPort": "Porta",
      "tcp.colSent": "Env",
      "tcp.colRecv": "Recv",
      "tcp.colLoss": "Perda",
      "tcp.colMin": "Mín",
      "tcp.colAvg": "Méd",
      "tcp.colMax": "Máx",
      "tcp.colError": "Último erro",
      "tcp.finished": "TCP ping finalizado.",

      "mtr.target": "Alvo <span class=\"hint\" tabindex=\"0\" role=\"note\" data-tip=\"Domínio ou IP a ser traçado\">i</span>",
      "mtr.interval": "Intervalo (s)",
      "mtr.maxHop": "Máx. hops",
      "mtr.rawTitle": "Saída bruta",
      "mtr.hopsTitle": "Hops",
      "mtr.colHop": "Hop",
      "mtr.colHost": "Host",
      "mtr.colLoss": "Perda %",
      "mtr.colSent": "Env",
      "mtr.colRecv": "Recv",
      "mtr.colLast": "Último",
      "mtr.colAvg": "Méd",
      "mtr.colBest": "Melhor",
      "mtr.colWorst": "Pior",
      "mtr.colStDev": "Desvio",
      "mtr.finished": "Traçado finalizado após %s rodada(s).",
      "mtr.noHops": "Nenhum hop resolvido — confira a saída bruta.",
      "mtr.running": "Traçando… rodada %s",
      "mtr.stopped": "Traçado interrompido.",
      "mtr.rounds": "%s rodadas · %s hops",
      "mtr.needsPrivileges": "ICMP bloqueado: o traçado precisa de permissão (veja o log com o comando no seu sistema)",

      "icmp.network": "Rede (CIDR) <span class=\"hint\" tabindex=\"0\" role=\"note\" data-tip=\"Rede IPv4 em CIDR, ex.: 10.0.0.0/22\">i</span>",
      "icmp.workers": "Concorrência",
      "icmp.count": "Pacotes/IP",
      "icmp.timeout": "Timeout (ms)",
      "icmp.resultsTitle": "Hosts que responderam",
      "icmp.logTitle": "Log",
      "icmp.colSubnet": "Sub-rede",
      "icmp.colStatus": "Status",
      "icmp.colFound": "IP encontrado",
      "icmp.colTries": "Tentativas",
      "icmp.colLoss": "Perda",
      "icmp.finished": "Varredura concluída.",
      "icmp.scanning": "Varrendo %s endereços em %s",
      "icmp.hostsFound": "%s hosts encontrados",
      "icmp.needsPrivileges": "ICMP bloqueado: a varredura precisa de permissão (veja o log com o comando no seu sistema)",

      "diag.target": "Alvo <span class=\"hint\" tabindex=\"0\" role=\"note\" data-tip=\"Domínio, IP ou host:porta, ex.: exemplo.com:443\">i</span>",
      "diag.ping": "Pacotes ICMP",
      "diag.tcp": "Tentativas TCP",
      "diag.ports": "Testes/porta",
      "diag.timeout": "Timeout (s)",
      "diag.saved": "Relatório salvo em %s",
      "diag.reportTitle": "Relatório",
      "diag.copy": "Copiar relatório",
      "diag.copied": "Relatório copiado",
      "diag.copyFailed": "Não foi possível copiar o relatório",
      "logs.title": "Logs",
      "logs.close": "Fechar",

      "msg.error": "Erro: %s",
      "msg.errorPrefix": "ERRO",
      "msg.attempts": "%s tentativas",
      "msg.subnets": "%s /24",
      "msg.csvSaved": "Resumo salvo em %s",
      "msg.csvSavedGeneric": "CSV salvo em %s",
      "msg.tcpSum": "SUM %s:%d  env:%d recv:%d perda:%s  rtt(min/med/max): %s / %s / %s",
      "msg.lang": "Idioma",

      "version.title": "Versão",
      "version.upToDate": "Versão %s — atualizada",
      "version.updateAvailable": "Versão %s disponível — clique para abrir",
      "version.current": "Versão %s",
    },
  },
};

// t returns the string for key, filling %s/%d placeholders in order.
function t(key, ...args) {
  const raw = I18N.dict[key] ?? key;
  let i = 0;
  return raw.replace(/%[sd]/g, () => (args[i++] ?? ""));
}

// detectLang picks a stored preference, else the browser language.
function detectLang() {
  const saved = localStorage.getItem("nettools.lang");
  if (saved && I18N.supported.includes(saved)) return saved;
  const nav = (navigator.language || "en").toLowerCase();
  return nav.startsWith("pt") ? "pt-BR" : "en-US";
}

// applyLang swaps every [data-i18n] text and [data-i18n-html] markup, then
// refreshes the document language and the select itself.
function applyLang(lang) {
  if (!I18N.supported.includes(lang)) lang = "en-US";
  I18N.lang = lang;
  I18N.dict = I18N.strings[lang];
  document.documentElement.lang = lang;

  document.querySelectorAll("[data-i18n]").forEach((el) => {
    el.textContent = t(el.dataset.i18n);
  });
  document.querySelectorAll("[data-i18n-html]").forEach((el) => {
    el.innerHTML = t(el.dataset.i18nHtml);
  });
  document.querySelectorAll("[data-i18n-ph]").forEach((el) => {
    el.placeholder = t(el.dataset.i18nPh);
  });
  document.querySelectorAll("[data-i18n-title]").forEach((el) => {
    // An element may manage its own title dynamically (the version label does);
    // only fall back to the static translation when it has none.
    if (!el.title) el.title = t(el.dataset.i18nTitle);
  });

  const select = document.getElementById("langSelect");
  if (select) select.value = lang;
  localStorage.setItem("nettools.lang", lang);
}
