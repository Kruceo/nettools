// Injected only by the preview harness (scripts/preview.sh), never by the app.
// It fakes window.go and window.runtime.EventsOn with synthetic data.
(() => {
  const listeners = {};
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
        Info: async () => ({ os: "macOS" }),
        Subnets: async () => 4,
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
          (async () => {
            const lines = [
              `Start: traceroute -n -q 3 -m ${req?.maxHop ?? 30} ${req?.target ?? "1.1.1.1"}`,
              " 1  192.168.1.1  1.234 ms  1.111 ms  1.000 ms",
              " 2  * * *",
              " 3  10.0.0.1  8.500 ms  9.100 ms  22.400 ms",
              " 4  1.1.1.1  10.200 ms  10.500 ms  11.000 ms",
            ];
            for (const line of lines) {
              await sleep(220);
              emit("mtr:line", line);
            }
            emit("mtr:tool", "traceroute");
            emit("mtr:done", [
              { index: 1, host: "192.168.1.1", loss: 0, sent: 3, last: 1.0, avg: 1.115, best: 1.0, worst: 1.234 },
              { index: 2, host: "*", loss: 100, sent: 0, last: 0, avg: 0, best: 0, worst: 0 },
              { index: 3, host: "10.0.0.1", loss: 0, sent: 3, last: 22.4, avg: 13.33, best: 8.5, worst: 22.4 },
              { index: 4, host: "1.1.1.1", loss: 0, sent: 3, last: 11.0, avg: 10.57, best: 10.2, worst: 11.0 },
            ], "traceroute");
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
        Cancel: async () => {},
        SaveCSV: async (n) => "/tmp/" + n,
        SaveText: async (n) => "/tmp/" + n,
      },
    },
  };
})();