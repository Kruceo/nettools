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
        Info: async () => ({ os: "macOS", cpu: "arm64", go: "go1.25.5" }),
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
        StartTCPPing: async () => {
          (async () => {
            const hosts = ["8.8.8.8"];
            let done = 0;
            for (const port of [443]) {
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
              emit("tcp:progress", ++done, 2);
            }
            emit("tcp:progress", 2, 2);
            emit("tcp:done");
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