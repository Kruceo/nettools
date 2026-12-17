package i18n

// Diag holds every string the diagnostic report prints.
type Diag struct {
	// Section titles.
	SecReport     string
	SecNetwork    string
	SecDNS        string
	SecResolve    string
	SecPing       string
	SecTCPPort    string // %d = port
	SecTraceroute string
	SecStdPorts   string
	SecDone       string

	// Header.
	Target     string // %s = host
	CustomPort string // %d = port
	DateTime   string
	OS         string // %s = release, %s = arch, %s = go version

	// Network configuration.
	ErrNetworkConfig string
	WarnNoNetwork    string

	// DNS.
	DNSConfigured string
	WarnNoDNS     string

	// Resolution.
	ErrNoIP    string
	ResolvedOK string
	IPCount    string // %d
	IPWithName string // %s ip, %s kind, %s name
	IPNoName   string // %s ip, %s kind
	KindIPv4   string
	KindIPv6   string

	// Ping.
	PingFailed   string
	PingOK       string // %d packets
	TimeMin      string // %.0f
	TimeAvg      string // %.0f
	TimeMax      string // %.0f
	TimeStdDev   string // %.2f
	PacketLoss   string
	FullPingOut  string
	PingEnough   string
	PingNoOutput string

	// Privileges (builtin ICMP probes).
	ErrNeedPrivileges string

	// TCP ping on the custom port.
	TCPRunning      string // %s host, %d port, %d count
	AttemptProgress string // %d done, %d total, %s mark
	TCPStatsTitle   string // %s host, %d port
	TCPCounts       string // %d attempts, %d ok, %d failed
	TCPSuccessRate  string // %.1f
	PortAccessible  string // %d
	PortUnreachable string // %d
	TestingEachIP   string
	IPOK            string // %s ip, %d port, %d ok, %.0f avg
	IPFAIL          string // %s ip, %d port

	// Traceroute.
	TrNotAvailable string // %s tool (trying next)
	TrFailed       string // %s tool, %s output
	TrNoOutput     string // %s tool
	TrNoneFound    string
	TrDone         string

	// Default ports.
	PortTesting   string // %d port, %s proto, %d checks
	PortOpen      string // %d port, %s proto
	PortSucceeded string // %d ok, %d total, %.0f pct
	PortTimes     string // %.0f %.0f %.0f
	PortClosed    string // %d port, %s proto, %d checks
}

// DiagTexts returns the diagnostic report strings for lang.
func DiagTexts(lang Lang) Diag {
	if lang == PT {
		return Diag{
			SecReport:     "RELATÓRIO DE DIAGNÓSTICO DE REDE",
			SecNetwork:    "CONFIGURAÇÕES DE REDE DA MÁQUINA",
			SecDNS:        "SERVIDORES DNS CONFIGURADOS",
			SecResolve:    "RESOLUÇÃO DNS",
			SecPing:       "TESTE DE PING (ICMP)",
			SecTCPPort:    "TESTE DE CONECTIVIDADE TCP NA PORTA %d",
			SecTraceroute: "TRACEROUTE (MTR/TRACEPATH/TRACEROUTE)",
			SecStdPorts:   "TESTE DE CONECTIVIDADE (PORTAS PADRÃO)",
			SecDone:       "DIAGNÓSTICO CONCLUÍDO",

			Target:     "Alvo: %s",
			CustomPort: "Porta customizada: %d",
			DateTime:   "Data/Hora: ",
			OS:         "Sistema Operacional: %s (%s, %s)",

			ErrNetworkConfig: "❌ Erro ao obter configurações de rede: %s",
			WarnNoNetwork:    "⚠ Não foi possível obter as configurações de rede",

			DNSConfigured: "Servidores DNS configurados:",
			WarnNoDNS:     "⚠ Não foi possível detectar servidores DNS configurados",

			ErrNoIP:    "❌ Nenhum IP encontrado para o domínio",
			ResolvedOK: "✓ Domínio resolvido com sucesso",
			IPCount:    "IPs encontrados: %d",
			IPWithName: "  • %s (%s) → %s",
			IPNoName:   "  • %s (%s)",
			KindIPv4:   "IPv4",
			KindIPv6:   "IPv6",

			PingFailed:  "❌ Ping falhou - Host pode estar inacessível ou bloqueando ICMP",
			PingOK:      "✓ Ping bem-sucedido (%d pacotes)",
			TimeMin:     "Tempo mínimo: %.0fms",
			TimeAvg:     "Tempo médio: %.0fms",
			TimeMax:     "Tempo máximo: %.0fms",
			TimeStdDev:  "Desvio padrão: %.2fms",
			PacketLoss:  "Perda de pacotes: %s",
			FullPingOut: "Saída completa do ping:",

			ErrNeedPrivileges: "⚠ A sondagem ICMP exige permissão: no Linux execute " +
				`sysctl -w net.ipv4.ping_group_range="0 2147483647" ` +
				"ou dê acesso raw ao binário com setcap cap_net_raw=+ep",

			TCPRunning:      "Executando TCP ping em %s:%d (%d tentativas)...",
			AttemptProgress: "  Tentativa %d/%d: %s",
			TCPStatsTitle:   "--- Estatísticas de TCP Ping para %s:%d ---",
			TCPCounts:       "Tentativas: %d, Sucesso: %d, Falhas: %d",
			TCPSuccessRate:  "Taxa de sucesso: %.1f%%",
			PortAccessible:  "✓ Porta %d está ACESSÍVEL",
			PortUnreachable: "❌ Porta %d está INACESSÍVEL ou FILTRADA",
			TestingEachIP:   "Testando IPs resolvidos individualmente (3 tentativas cada):",
			IPOK:            "  ✓ %s:%d - %d/3 sucessos (média: %.0fms)",
			IPFAIL:          "  ✗ %s:%d - INACESSÍVEL",

			TrNotAvailable: "%s não disponível/sucesso — tentando próximo método...",
			TrFailed:       "%s falhou ou não retornou saída.",
			TrNoOutput:     "Nenhuma saída do %s",
			TrNoneFound:    "❌ Nenhuma ferramenta de traceroute encontrada (mtr/tracepath/traceroute).",
			TrDone:         "Traçado concluído.",

			PortTesting:   "Testando porta %d (%s) - %d tentativas:",
			PortOpen:      "✓ Porta %d (%s): ABERTA",
			PortSucceeded: "  Sucesso: %d/%d (%.0f%%)",
			PortTimes:     "  Tempo: mín=%.0fms, méd=%.0fms, máx=%.0fms",
			PortClosed:    "❌ Porta %d (%s): FECHADA ou FILTRADA (0/%d sucessos)",
		}
	}
	return Diag{
		SecReport:     "NETWORK DIAGNOSTIC REPORT",
		SecNetwork:    "LOCAL NETWORK CONFIGURATION",
		SecDNS:        "CONFIGURED DNS SERVERS",
		SecResolve:    "DNS RESOLUTION",
		SecPing:       "PING TEST (ICMP)",
		SecTCPPort:    "TCP CONNECTIVITY TEST ON PORT %d",
		SecTraceroute: "TRACEROUTE (MTR/TRACEPATH/TRACEROUTE)",
		SecStdPorts:   "CONNECTIVITY TEST (STANDARD PORTS)",
		SecDone:       "DIAGNOSTIC COMPLETE",

		Target:     "Target: %s",
		CustomPort: "Custom port: %d",
		DateTime:   "Date/Time: ",
		OS:         "Operating system: %s (%s, %s)",

		ErrNetworkConfig: "❌ Failed to read the network configuration: %s",
		WarnNoNetwork:    "⚠ Could not read the network configuration",

		DNSConfigured: "Configured DNS servers:",
		WarnNoDNS:     "⚠ Could not detect configured DNS servers",

		ErrNoIP:    "❌ No IP found for the domain",
		ResolvedOK: "✓ Domain resolved successfully",
		IPCount:    "IPs found: %d",
		IPWithName: "  • %s (%s) → %s",
		IPNoName:   "  • %s (%s)",
		KindIPv4:   "IPv4",
		KindIPv6:   "IPv6",

		PingFailed:  "❌ Ping failed - host may be unreachable or blocking ICMP",
		PingOK:      "✓ Ping succeeded (%d packets)",
		TimeMin:     "Minimum time: %.0fms",
		TimeAvg:     "Average time: %.0fms",
		TimeMax:     "Maximum time: %.0fms",
		TimeStdDev:  "Standard deviation: %.2fms",
		PacketLoss:  "Packet loss: %s",
		FullPingOut: "Full ping output:",

		ErrNeedPrivileges: "⚠ ICMP probing needs permission: on Linux run " +
			`sysctl -w net.ipv4.ping_group_range="0 2147483647" ` +
			"or grant the binary raw access with setcap cap_net_raw=+ep",

		TCPRunning:      "Running TCP ping on %s:%d (%d attempts)...",
		AttemptProgress: "  Attempt %d/%d: %s",
		TCPStatsTitle:   "--- TCP ping statistics for %s:%d ---",
		TCPCounts:       "Attempts: %d, success: %d, failed: %d",
		TCPSuccessRate:  "Success rate: %.1f%%",
		PortAccessible:  "✓ Port %d is REACHABLE",
		PortUnreachable: "❌ Port %d is UNREACHABLE or FILTERED",
		TestingEachIP:   "Testing each resolved IP individually (3 attempts each):",
		IPOK:            "  ✓ %s:%d - %d/3 succeeded (avg: %.0fms)",
		IPFAIL:          "  ✗ %s:%d - UNREACHABLE",

		TrNotAvailable: "%s unavailable/failed — trying the next method...",
		TrFailed:       "%s failed or produced no output.",
		TrNoOutput:     "No output from %s",
		TrNoneFound:    "❌ No traceroute tool found (mtr/tracepath/traceroute).",
		TrDone:         "Trace complete.",

		PortTesting:   "Testing port %d (%s) - %d attempts:",
		PortOpen:      "✓ Port %d (%s): OPEN",
		PortSucceeded: "  Success: %d/%d (%.0f%%)",
		PortTimes:     "  Time: min=%.0fms, avg=%.0fms, max=%.0fms",
		PortClosed:    "❌ Port %d (%s): CLOSED or FILTERED (0/%d successes)",
	}
}
