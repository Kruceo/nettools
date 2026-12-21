// Injected only by the preview harness (scripts/preview.sh), never by the app.
// It fakes window.go and window.runtime.EventsOn with synthetic data.
(() => {
  const listeners = {};
  let mtrToken = 0;
  const emit = (name, ...args) => (listeners[name] || []).forEach((fn) => fn(...args));
  const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

  window.runtime = {
    EventsOn: (name, fn) => {
      (listeners[name] ||= []).push(fn);
    },
  };

  window.go = {
    main: {
      App: {
        Info: async () => ({ os: "macOS", version: "1.3.4", app: "Net Tools" }),
        VersionStatus: async () => ({
          current: "1.3.4",
          latest: "v1.3.5",
          update_available: true,
          url: "https://github.com/Kruceo/nettools/releases/tag/v1.3.5",
          checked_at: Math.floor(Date.now() / 1000),
        }),
        OpenRelease: async (u) => {
          // Record the call where tests and a curious developer can see it.
          document.body.dataset.openedUrl = u;
        },
        DiscoveryHostCount: async () => 4,
        StartDiagnostic: async () => {
          (async () => {
            emit("diag:section", "RELATÓRIO DE DIAGNÓSTICO DE REDE");
            emit("diag:line", "Alvo: exemplo.com:8080");
            emit("diag:line", "Data/Hora: 13/12/2026 11:30:09");
            emit("diag:section", "SERVIDORES DNS CONFIGURADOS");
            emit("diag:line", "  • 8.8.8.8 (IPv4)");
            emit("diag:section", "RESOLUÇÃO DNS");
            emit("diag:line", "✓ Domínio resolvido com sucesso");
            emit("diag:line", "  • 93.184.216.34 (IPv4) → example.com");
            emit("diag:section", "TESTE DE PING (ICMP)");
            emit("diag:line", "✓ Ping bem-sucedido (20 pacotes)");
            emit("diag:line", "Tempo médio: 12ms");
            emit("diag:line", "⚠ Teste com aviso");
            await sleep(400);
            emit("diag:done");
          })();
        },
        StartTCPPing: async (req) => {
          (async () => {
            const ports = String(req?.ports ?? "443")
              .split(/[,;\s]+/)
              .map(Number)
              .filter((p) => p >= 1 && p <= 65535);
            const list = ports.length ? ports : [443];
            let done = 0;
            for (const port of list) {
              for (let i = 0; i < 4; i++) {
                await sleep(120);
                emit("tcp:attempt", {
                  host: "8.8.8.8", port, ok: true, rtt_ms: 11.4 + i, error: "",
                });
                // Live rolling totals after each attempt, like the Go side.
                emit("tcp:update", {
                  host: "8.8.8.8", port, sent: i + 1, recv: i + 1, loss_pct: 0,
                  min_ms: 11.4, avg_ms: (11.4 + 11.4 + i) / 2, max_ms: 11.4 + i,
                  last_error: "",
                });
              }
              emit("tcp:summary", {
                host: "8.8.8.8", port, sent: 4, recv: 4, loss_pct: 0,
                min_ms: 11.4, avg_ms: 12.9, max_ms: 14.4, last_error: "",
              });
              emit("tcp:progress", ++done, list.length);
            }
            emit("tcp:progress", list.length, list.length);
            emit("tcp:done");
          })();
        },
        StartMTR: async (req) => {
          // Only the newest session may emit: a superseded one stops quietly,
          // mirroring how the Go side ignores stale runs.
          const token = ++mtrToken;
          (async () => {
            const base = [
              { index: 1, host: "192.168.1.1", rtt: 1.1 },
              { index: 2, host: "*", rtt: 0 },
              { index: 3, host: "10.0.0.1", rtt: 8.6 },
              { index: 4, host: "1.1.1.1", rtt: 10.4 },
            ];
            const acc = new Map();
            for (let round = 1; round <= 12; round++) {
              await sleep(700);
              if (token !== mtrToken) return;
              emit("mtr:line", `round ${round}: ${req?.target ?? "1.1.1.1"}`);
              const hops = base.map((h) => {
                const st = acc.get(h.index) || {
                  index: h.index, host: h.host, sent: 0, recv: 0,
                  last: 0, avg: 0, best: Infinity, worst: 0, stdev: 0,
                };
                st.sent++;
                if (h.rtt > 0) {
                  // Vary the RTT a little so the deviations look real.
                  const rtt = h.rtt + (Math.random() - 0.5) * 1.6;
                  st.recv++;
                  st.last = rtt;
                  st.avg = (st.avg * (st.recv - 1) + rtt) / st.recv;
                  st.best = Math.min(st.best, rtt);
                  st.worst = Math.max(st.worst, rtt);
                  st.stdev = Math.abs(st.worst - st.best) / 2;
                }
                st.loss = st.sent ? (100 * (st.sent - st.recv)) / st.sent : 0;
                if (!st.recv) { st.host = "*"; st.best = 0; }
                acc.set(h.index, st);
                return { ...st };
              });
              emit("mtr:stats", hops, round);
            }
            emit("mtr:done", 12);
          })();
        },
        StartDiscovery: async () => {
          (async () => {
            const rows = [
              { subnet: "192.168.0.0/24", found: true, found_ip: "192.168.0.1", attempts: 1, packet_loss: "0.0% packet loss" },
              { subnet: "192.168.1.0/24", found: true, found_ip: "192.168.1.20", attempts: 20, packet_loss: "" },
              { subnet: "192.168.2.0/24", found: false, found_ip: "", attempts: 254, packet_loss: "100% packet loss" },
              { subnet: "192.168.3.0/24", cancelled: true, found: false, found_ip: "", attempts: 12, packet_loss: "" },
            ];
            let i = 0;
            for (const r of rows) {
              await sleep(450);
              emit("discovery:result", r, ++i, rows.length);
            }
            emit("discovery:done");
          })();
        },
        Cancel: async () => {
          // A real cancel supersedes every run; the MTR loop stops and reports.
          mtrToken++;
          emit("mtr:cancelled");
        },
        SaveCSV: async (n) => "/tmp/" + n,
        SaveText: async (n) => "/tmp/" + n,
      },
    },
  };
})();