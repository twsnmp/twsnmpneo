# TWSNMP NEO

[日本語版はこちら (Japanese)](README_ja.md)

[![Go Report Card](https://goreportcard.com/badge/github.com/twsnmp/twsnmpneo)](https://goreportcard.com/report/github.com/twsnmp/twsnmpneo)
![GitHub Go version](https://img.shields.io/github/go-mod/go-version/twsnmp/twsnmpneo)
![GitHub release (latest by date)](https://img.shields.io/github/v/release/twsnmp/twsnmpneo)
![GitHub License](https://img.shields.io/github/license/twsnmp/twsnmpneo)
![GitHub Repo stars](https://img.shields.io/github/stars/twsnmp/twsnmpneo?style=social)

【Built with】
![Go](https://img.shields.io/badge/go-%2300ADD8.svg?style=for-the-badge&logo=go&logoColor=white)
![Svelte](https://img.shields.io/badge/svelte-%23f1413d.svg?style=for-the-badge&logo=svelte&logoColor=white)
![TypeScript](https://img.shields.io/badge/typescript-%23007ACC.svg?style=for-the-badge&logo=typescript&logoColor=white)
![Docker](https://img.shields.io/badge/docker-%230db7ed.svg?style=for-the-badge&logo=docker&logoColor=white)

**TWSNMP NEO** is a next-generation container-native network management system (NMS). Combining the strengths of **TWSNMP FC** (Container/Web edition) and **TWSNMP FK** (Desktop edition), it provides high performance, modern web UI, advanced AI/MCP integrations, and columnar log storage with Apache Parquet.

![TWSNMP NEO Hero](docs/images/en/readme_hero_banner.png)

---

## Documentation

* **[English Manual (GitHub Pages)](https://twsnmp.github.io/twsnmpneo/)**
* **[High Availability (Active-Standby HA) Guide](https://twsnmp.github.io/twsnmpneo/ha.html)**
* **[Built-in WAF (Coraza WAF) Guide](https://twsnmp.github.io/twsnmpneo/waf.html)**
* **[日本語マニュアル (GitHub Pages)](https://twsnmp.github.io/twsnmpneo/index_ja.html)**
* **[MCP Server Specification & Guide](https://twsnmp.github.io/twsnmpneo/mcp.html)**
* **[AI Prompts & Diagnostics](https://twsnmp.github.io/twsnmpneo/prompt.html)**

---

## Key Features

### 1. Modern Web & 3D Visualization
- **p5.js Topology Canvas & Real-Device Front Panels**: Node icons (MDI font/custom images), switching hub network port panels with LED indicators (including **Real-Device Panel display mode** with 35+ built-in vendor models across 12 vendors, SNMP `sysObjectID` auto-matching, and custom chassis/port calibration), bandwidth flow animation, crossing-minimized & VLAN-cluster auto-layout, and 11 distinct draw item types (KPI cards, sparklines, gauges, shapes, images).
- **Network Architecture Diagram (`nwdiag`) & PlantUML Export**: Dedicated `nwdiag`-style network diagram report (interactive SVG with pan/zoom, subnet bus bars, VLAN grouping, multi-homed gateway bridges, leaf range collapsing, customizable subnet labels/colors, SVG/PNG export) and PlantUML `nwdiag` source export.
- **MapLibre GIS Geographic Map**: Plot and monitor nodes across geographical layers (OpenStreetMap, GSI, OpenFreeMap) with real-time status coloring, topology link overlays, marker drag-and-drop repositioning, unplaced node placement, and default view persistence.
- **Network Report & 3D Virtual Hardware Panel (`vpanel`)**: Double-click any switching hub network to open the tabbed Network Report (Overview, 3D VPanel with live port metrics, and FDB topology graph/table with AI explanation), or launch standalone WebGL 3D switch rendering with RJ45 port textures, Link UP/DOWN & 1Gbps+ speed LEDs, power LEDs, and interactive orbit controls.
- **Apache ECharts Analytics**: High-performance multi-axis time-series charts, IPAM utilization heatmaps, response time distribution, and traffic rate graphs.
- **Polling Detail & Time-Series Analytics**: 9-tab landscape `PollingDetailModal` featuring downtime/SLA metrics, `dataZoom`-filtered polling log history, Raw/Hourly time-series with linear regression forecasting, descriptive statistics & histogram, QQ plot, LOESS STL decomposition, `gonum` FFT frequency spectrum, and AI diagnosis.
- **Polling Correlation & `tensai` ML**: Auto-discovery ($N:N$ / $1:N$ force-directed correlation network & ranked pairs) and pair comparison with 5 statistical algorithms (Pearson, Spearman, Kendall, Cross-Correlation, Distance Correlation) plus 3 `tensai` ML algorithms (MLP with Permutation Feature Importance, sequential LSTM, kNN regime classification) and AI explanation.
- **Public Dashboard & Embed System**: Token-authenticated public view (`/dashboard/:key`) featuring multiple item rotations (topology map, polling metrics), balanced 5-level severity breakdown KPI pills, instant JA/EN locale switcher (i18n), TV drama alert overlay with audio hazard alarm, and iframe embedding (`?embed=true`).

### 2. Columnar Big Data Storage (Apache Parquet)
- High-speed compressed storage for **Syslog, SNMP TRAP, NetFlow v5/v9/IPFIX, sFlow v5, ARP Watch, WAF, OpenTelemetry, MQTT**, and polling logs.
- **Per-Category Log Reports & Syslog ML/Sigma Analytics**: Dedicated analytics report modals tailored for Syslog, SNMP TRAP, NetFlow, sFlow (Flow/Counter), ARP Watch, and WAF (featuring 3D charts, FFT periodicity, GeoIP maps, and integrated AI diagnosis). Syslog reports also include **ML anomaly scoring (`tensai` Isolation Forest / LOF / kNN / Z-Score with TF-IDF or word-count vectorization)** and **built-in Sigma rule pack threat & compliance detection** (Linux, Windows, Network, Web, and Wazuh-compatible packs with correlation evaluation).
- Lightning-fast multi-criteria filtering, pagination, and automated retention/rotation policies.
- **Independent Log Retention**: Configurable separate retention durations for bbolt event logs and Parquet streaming logs with automated background purging.
- **High-Speed Search & Parquet Compaction**: In-memory caching and deferred batch flushing for bbolt, timestamp-based fast filtering, parallel count scanning with row cache, and automated background file compaction for Parquet storage.
- **Probe Tag Parsing & Cached Reverse DNS**: Automatically extracts and normalizes tags for probe logs (`twpcap`, `twWifiScan`, `twBlueScan`, `twwinlog`, `twagentneo`) and resolves hostnames dynamically for unregistered IP nodes via cached reverse DNS lookup.

### 3. Native AI & Built-in MCP Server
- **Streamable HTTP MCP Server (`/api/mcp`)**: Native Model Context Protocol server (disabled by default, defaulting to JWT `auth` mode for security) exposing 48 diagnostic/management tools (node/line/polling CRUD, NetJSON topology, snapshot diff, multi-layer candidate discovery & link approval, immediate polling check, NetFlow search, AI anomaly scores, polling correlation analysis, OTel metrics/traces, report summaries, sensor filters) and 32 prompt templates to AI agents (Cursor, Claude Desktop, Antigravity, etc.).
- **Multi-LLM Engine (`tensai` v0.0.37+)**: Seamlessly connects to Gemini (default `gemini-3.5-flash-lite` with automatic 429/5xx exponential backoff retry and thinking-part filtering), OpenAI, Claude, local Ollama, and custom OpenAI-compatible providers (with configurable Base URL) with support for thinking models, extended timeouts (15 minutes), WebGPU offline inference, and Pure-Go ModernBERT text embedding (`Ruri v3` etc.). Periodic AI report summaries also automatically retry transient LLM failures.
- **In-App AI Diagnosis**: One-click AI diagnosis across all report views (Syslog, TRAP, NetFlow, IP, ARP, Sensor, MQTT, OTel) with rich Markdown output, smooth loading animations, and automated root cause analysis.
- **OTel APM & AI/LLM Polling**: OTel metric evaluation, trace error-rate/P95 latency, and telemetry heartbeat polling with one-click polling generation from OTelView. HTTP polling monitoring OpenAI-compatible and Ollama endpoints (availability, RTT, model counts).

### 4. TWAgent & AI Security Telemetry (`twagentneo`)
- **Automated Multi-Protocol Ingestion**: Zero-config ingestion of cross-platform `twagentneo` telemetry, alerts, and audit logs across MQTT, Syslog (RFC 5424), and SNMP TRAP without prior manual setup.
- **Agent Inventory & Telemetry**: Live heartbeat status, host OS information, real-time CPU/memory/disk/network rates, and one-click topology node registration and polling provisioning.
- **AI Security & Compliance Alerts**: Cross-protocol Sigma rule matches and local LLM judge (`tensai`) alerts with threat verification (`IsThreat: YES/NO`), Japanese explanations, and actionable remediation advice.
- **File Integrity Monitoring (FIM)**: Tracks file creation, modification, deletion, and permission changes with SHA256 hashes.
- **Security Configuration Assessment (SCA)**: CIS Benchmark-aligned system and configuration audits with masked proofs, remediation advice, and AI triage.
- **Process TCP Connections**: Outbound and inbound TCP connection destinations per process with GeoIP mapping and threat deviation scoring.

### 5. Comprehensive Protocol Receivers & Built-in Services
- **Syslog**: UDP, TCP, TLS (RFC 3164 / RFC 5424)
- **SNMP TRAP**: v1, v2c, v3 with MIB name resolution and SNMPv3 Trap decoding
- **Dynamic Receiver Management**: Live reload and restart of receiver daemons upon configuration updates without restarting the application.
- **Flow Monitoring**: NetFlow v5/v9/IPFIX, sFlow v5 (Flow & Counter samples), Fumble anomaly detection
- **ARP Watch**: Continuous IP-to-MAC change and conflict detection
- **OpenTelemetry**: OTel OTLP gRPC/HTTP log, trace & metrics collector (disabled by default; enable in Receivers & Daemons settings) with dedicated analytics
- **MQTT Broker & Client**: Embedded broker for IoT sensors, topic statistics, and metric polling
- **Global Environmental, Disaster & Space Weather Polling (`env`)**: Open API monitoring for earthquakes, lightning, solar flares/Kp index, and Open-Meteo weather with unified `earthEnv` reporting
- **Optimized Analytics Suite**: Category-based lazy loading and query-time Parquet file pruning for responsive large-scale analytics.
- **Built-in PKI & TLS Management**: Root CA management, web-based CSR creation, certificate issuance, CRL / OCSP / SCEP / ACME servers, and automated TLS certificate renewal via ACME client (lego)
- **Diagnostic Tools**: Interactive Ping (ICMP/UDP), Smokeping, MTR (1:1 chart/table layout), 3D latency analysis with AI diagnostics, MIB Browser / Tree, gNMI (with column width adjustment, search, pagination, and shortcuts), Wake-on-LAN (WOL), and bulk polling edit (level, log mode, and parameters)
- **Database Backup & Disaster Recovery**: Transaction-safe live snapshots via `bbolt.Tx.CopyFile` (full and lightweight config-only modes), automated recurring schedule (daily/once/once_daily) with generation rotation (1–30 generations). Dedicated Backup Manager modal in the Web UI, along with offline CLI options (`-backup`, `-restore`, `-compact`).
- **URL Parameter Auto-Login & History Sanitization**: One-click deep-linking with auto-authentication via `token` or credentials and direct view selection (`view`), automatically purging sensitive URL parameters from browser history for secure integration with portals like `twsnmpmw`.
- **Log Storage & Deduplicated Events in Periodic Reports**: Daily operational reports sent via email or webhook include aggregated storage consumption for both bbolt and Parquet, alongside grouped warning event summaries (`count=N`).
- **Standardized UI Badges & Severity Colors**: Unified uppercase English status indicators (`HIGH`, `LOW`, `WARN`, `INFO`, `NORMAL`, `REPAIR`) across all tables and modals, strict Amber theme coloring for warnings, and integrated line connection health status.
- **System Administration**: Reorganized two-tab management view (System Status & Resource Monitor) with live update notifications, receiver bind error reporting, backup management modal, and one-click in-place upgrades

### 6. Active-Standby High Availability & Built-in Coraza WAF
- **Active-Standby High Availability (HA)**: Cross-platform built-in HA cluster redundancy with HMAC-SHA256 peer heartbeat & replication (`bbolt` snapshots, Parquet logs, `images/`, `extmibs/`), Witness reachability guard against split-brain, non-preemptive recovery, zero-auth LB health check (`GET /api/health?ha=active`), planned switchover, and detailed peer authentication/heartbeat error diagnostics. See the **[High Availability Guide](https://twsnmp.github.io/twsnmpneo/ha.html)**.
- **Built-in Coraza WAF & Analytics**: Pure-Go **OWASP Coraza v3** + **CRS v4** embedded WAF (`off` / `detection` / `on` modes) with `TWSNMP Preset` false-positive mitigation, `TrustedProxies` anti-spoofing, GeoIP source location tracking (`src_loc`), Apache Parquet log persistence, unified Log Viewer WAF tab & dedicated WAF Report modal (charts, top blocked rules/IPs with one-click rule disabling, Country Summary & GeoIP Map tabs, AI diagnosis), and built-in `waf` polling (`stats` / `log`) with AI anomaly detection. See the **[Built-in WAF Guide](https://twsnmp.github.io/twsnmpneo/waf.html)**.

### 7. NetJSON Topology, Managed IPAM, SSH Ops & Enterprise Monitoring
- **Multi-Layer Topology Engine, Seed BFS Discovery & NetJSON**: Multi-protocol neighbor discovery combining SNMP (LLDP/CDP/STP/Q-BRIDGE-MIB/LAG/IPv6 NDP/L3 routing), gNMI OpenConfig, read-only SSH CLI, and passive Flow/`twagentneo`/`twpcap`/OTel/Wi-Fi inference with real-time SSE progress, per-protocol diagnostics, entity resolution, fused confidence scoring, and pending link approval; seed-based streaming BFS auto-discovery with CIDR validation; unified node/network editors with separated SNMP/SSH/gNMI credentials; standard **NetJSON (`NetworkGraph`)** export/import (`GET /api/topology`, `POST /api/topology/receive`), snapshot diffing (`GET /api/topology/diff`), and OpenWISP/OpenWrt **NetJSON `DeviceMonitoring`** ingestion (`POST /api/monitoring/netjson`).
- **Managed Hierarchical IPAM**: Persistent hierarchical IPv4/IPv6 subnet management (VLAN ID, Gateway, alert thresholds), next-available IP auto-allocation, rogue/conflict IP detection against live ARP/Node tables, and CSV import/export.
- **SSH Batch Operations, Config Backups & PKI SSH Deploy**: Auto-generated backend Ed25519 SSH client keypair, shared credential profiles, SSH host public key verification (TOFU / fixed key), strict read-only command allowlist (`BuiltinAllowedCommands` + `<datadir>/ssh_allowed_commands.txt` with shell metacharacter filtering, read-only in Web UI, enforced across SSH batch ops, backups, PKI reload commands, and `ssh` pollings), `admin`-only RBAC with audit logging, bounded batch concurrency (max 50), upload path/mode validation, concurrent multi-node SSH command execution, configuration backups with line-by-line drift detection, and one-click PKI certificate/CA deployment via SSH with expiry alert banners.
- **Active RADIUS Poller, Node Groups, Maintenance Windows & Tolerance**: Active `radius` polling (Access-Request / Status-Server) and 802.1X accounting session monitoring, node group/tag assignment, scheduled maintenance windows to suppress alerts/actions, and polling fail/repair tolerance thresholds to prevent flapping.
- **PQC Readiness & Cisco Wi-Fi/Mobile MIBs**: Post-Quantum Cryptography (PQC) key-exchange/signature readiness monitoring in TLS certificate polling and reports, plus built-in Cisco Wi-Fi and 4G/5G cellular MIB polling templates.

---

## Quick Start

### Installation

#### Homebrew (macOS / Linux)
```bash
brew install twsnmp/tap/twsnmpneo
```
> **Note (macOS):** On macOS Sequoia and later, Local Network Privacy restricts non-bundled CLI binaries from reading the ARP table. Run with `sudo` (`sudo twsnmpneo ...`) when using **ARP Watch** or privileged ports (Syslog `514`, SNMP TRAP `162`).

#### Shell Script (curl installer for CI & standalone)
```bash
curl -sS https://raw.githubusercontent.com/twsnmp/twsnmpneo/main/install/install.sh | sh
```
For CI or non-interactive installations:
```bash
curl -sS https://raw.githubusercontent.com/twsnmp/twsnmpneo/main/install/install.sh | sh -s -- -y
```

### Running with Docker

```bash
docker run -d \
  --name twsnmpneo \
  --restart always \
  -p 8080:8080 \
  -p 514:514/udp \
  -p 162:162/udp \
  -p 2055:2055/udp \
  -p 6343:6343/udp \
  -v $(pwd)/data:/data \
  ghcr.io/twsnmp/twsnmpneo:latest
```

Open your browser and navigate to `http://localhost:8080`.

### Running with Docker Compose

Create a `docker-compose.yml` file:

```yaml
services:
  twsnmpneo:
    image: ghcr.io/twsnmp/twsnmpneo:latest
    container_name: twsnmpneo
    restart: always
    ports:
      - "8080:8080"
      - "514:514/udp"
      - "162:162/udp"
      - "2055:2055/udp"
      - "6343:6343/udp"
    volumes:
      - ./data:/data
```

Start the container:

```bash
docker compose up -d
```

### Running as a Standalone Binary or Background Service

Download the executable for your platform from [GitHub Releases](https://github.com/twsnmp/twsnmpneo/releases).

#### Windows Service:
```powershell
# Register as a Windows service (Automatic startup)
.\twsnmpneo.exe service install -service-auto -datastore C:\twsnmpneo\data -port 8080
.\twsnmpneo.exe service start
```

#### Linux (Capabilities & systemd Service):
In Linux, privileged operations (raw socket ICMP ping, privileged ports 514/162) require Capabilities:
```bash
sudo setcap 'cap_net_bind_service,cap_net_raw+ep' /usr/local/bin/twsnmpneo

# Run directly
twsnmpneo -datastore ./data -port 8080

# Or register as a systemd service (Automatic startup on boot)
sudo twsnmpneo service install -auto -datastore /var/lib/twsnmpneo -port 8080
sudo twsnmpneo service start
```

### Smart Self-Updater

```bash
# Check for latest release
twsnmpneo update -check

# Apply update and automatically restart
twsnmpneo update -y
```

---

### Database Backup, Restore & Maintenance (CLI)

TWSNMP NEO provides transaction-safe live snapshots, offline disaster recovery, and database compaction:

```bash
# Safely snapshot running database to a target backup directory
twsnmpneo -datastore ./data -backup ./backups

# Safely restore from an offline backup archive (automatically moves previous DB to a timestamped backup)
twsnmpneo -datastore ./data -restore ./backups/twsnmpneo_backup_20261031_030000.db

# Offline database compaction to reclaim disk space and reduce fragmentation
twsnmpneo -datastore ./data -compact ./data/twsnmpneo_compacted.db
```

---

## Build from Source & Development

### Prerequisites
* **Go 1.27+**
* **Node.js 22+ & pnpm**
* **mise** (development tool & task manager)
* **air** (for backend live reload, managed automatically by mise)

### Building with mise

TWSNMP NEO uses [mise](https://mise.jdx.dev/) for streamlined builds and tasks:

```bash
# Install configured tool versions
mise install

# Build release binary (builds frontend assets & bundles into Go binary)
mise run build
# Output binary: bin/twsnmpneo
```

---

## Development & Debug Mode

### 1. Build Debug Binary
```bash
mise run build-debug
```

### 2. Run Backend with Live Reload (air)
Automatically watches Go files and restarts on changes:
```bash
mise run run-debug
```

### 3. Run Debug Binary Directly
```bash
mise run run-direct
# (Executes ./bin/twsnmpneo --datadir ./data --debug)
```

### 4. Frontend Development Server (Vite HMR)
Run the Vite development server with Hot Module Replacement:
```bash
mise run dev-frontend
# Starts at http://localhost:5173
```

### 5. End-to-End Tests (Playwright)
Run the automated Playwright E2E suite (builds the binary, spawns an isolated test server with seeded data, and verifies all views):
```bash
mise run e2e-install   # First-time Chromium & dependency setup
mise run e2e           # Full build + E2E test suite
```

---

## License

TWSNMP NEO is licensed under the [Apache License 2.0](LICENSE).
