# TWSNMP NEO (twsnmpneo) Development Specification (SPEC.md)

This specification defines the architectural design, implementation requirements, and operational workflows for **TWSNMP NEO**, the unified modern successor to both the containerized network manager **TWSNMP FC** and the desktop edition **TWSNMP FK**.
Google Antigravity 2.0 must treat this document as the Single Source of Truth (SSOT) to autonomously drive implementation, testing, and deployment configurations.

---

## 1. Project Overview & Objectives

* **Project Name**: TWSNMP NEO
* **Container / Repository Name**: `twsnmpneo`
* **Successor Lineage**: Direct successor consolidating **TWSNMP FC** (Container/Web edition) and **TWSNMP FK** (Desktop/Rich-feature edition).
* **Core Objectives**:
  1. **Complete Tech Stack Modernization**: Overhaul legacy dependencies with a clean, high-performance Go 1.23+ backend and a Svelte 5 (Runes) + Vite + TypeScript frontend.
  2. **100% Visual & Operational Compatibility with `twsnmpfk` Map (`map.ts`)**:
     - Port the p5.js canvas rendering engine from `twsnmpfk/frontend/src/lib/map.ts` directly into TWSNMP NEO.
     - Preserve identical rendering and operational mechanics for:
       - **Nodes**: Standard icon fonts, custom uploaded image icons, alert blinking, state-colored glows, label positioning.
       - **Networks (ネットワーク / Network Port Panel)**: Graphical container representing a network (switching hub, router, subnet, managed or unmanaged network) on the map. Renders each port box with port image (`port.png`), Link UP/DOWN green/grey LED circles, port numbers/names, configurable horizontal wrap layout (`HPorts`), and serves as exact port-level connection endpoints (`getLinePos`) for connecting lines.
       - **Lines**: Node-to-node and node-to-network port connections, state colors, bandwidth utilization thickness, and packet-flow directional animations.
       - **Draw Items (All 11 Types)**: Text, Rectangles, Ellipses, Images, Polling Gauges, Classic Gauges, Bar Charts, Line Charts, and KPI Cards with real-time value binding.
       - **Interactions**: Drag & drop placement, multi-selection, zoom/pan navigation, background images, context menus (node edit, polling, MIB browser, Ping, etc.).
       - **Audio**: Sound alerts (warning beeps, Ping response sounds).
  3. **Direct Port of 3D Virtual Hardware Panel (`vpanel.ts`)**:
     - Port `twsnmpfk/frontend/src/lib/vpanel.ts` with p5.js WEBGL 3D canvas rendering for rack/chassis hardware panels.
     - Replicate 3D switch boxes, front RJ45 port textures, Link UP/Down green LEDs, Port Speed amber LEDs, rear LEDs, POWER blue LED, 3D orbit controls, auto-rotation, and configurable port wrapping.
  4. **Direct Port of Map Element Editors & Operational Dialogs**:
     - **Node Editor (`Node.svelte`)**: Edit name, IP, MAC, SNMP (v1/v2c/v3), icon, image icon, credentials, auto-detect (`NodeAutoDetectDialog`).
     - **Network Editor (`Network.svelte`)**: Edit CIDR, description, port configurations, LLDP, ARP watch, port definition import/export.
     - **Draw Item Editor (`DrawItem.svelte`)**: Configure text, shapes, images, real-time polling metric gauges, KPI cards, formatters, and dark/light previews.
     - **Line Editor (`Line.svelte`)**: Select connected nodes/networks, bind traffic polling metrics, line style, color, and width.
  5. **Complete Port of Analytics & Reporting Views**:
     - Replicate all reporting suites from TWSNMP FC & FK:
       - **Device Analytics**: LAN devices (MAC/Vendor/IP), Bluetooth devices, Wi-Fi Access Points, Switch FDB tables, Port tables.
       - **IPAM & IP Analytics**: Subnet utilization grids, IPv4 host inventory, IPv6 host inventory, host-to-host address relationship graphs, GeoIP.
       - **Flow & Traffic Analytics**: Top server ports, NetFlow/IPFIX flow statistics, Fumble flows (rejected/anomalous connections), packet type (Ethernet) distributions, DNS query analytics, RADIUS and TLS analytics.
       - **Host & Windows Analytics**: Windows Event IDs, Logon audits, Account alterations, Kerberos tickets, Privilege escalations, Process activity, Scheduled Tasks.
       - **IoT & Sensor Monitoring**: Environmental sensors (temperature/humidity/barometric pressure), Earth/Disaster/Space Weather open API monitors (`earthEnv`: earthquake, lightning, solar flare/Kp, Open-Meteo weather), Power consumption meters, Motion detection sensors, SDR radio frequency signal levels, MQTT topics and clients.
       - **Security & Certificate Monitoring**: TLS/SSL server certificate expiration tracker, PKI certificate authority manager.
       - **AI Anomaly Detection**: AI anomaly scores across nodes, pollings, and log streams (`AIList`).
  6. **Diagnostic & Operational Tooling**:
     - **MIB Browser & Tree Explorer**: Real-time SNMP Get, GetNext, Walk, and Table retrieval; paginated table results with selectable page sizes; recent-query history and one-click common MIB objects; MIB hierarchy tree navigator.
     - **Real-time Ping Tool**: Continuous ICMP/UDP ping, response time graphs, packet size controls, and audio playback.
     - **gNMI Tool & Wake-on-LAN (WOL)**.
     - **Network Discovery Engine**: IP range scanning, concurrent ping/SNMP/ARP sweep, and bulk node registration.
  7. **Comprehensive Log Viewers & Storage**:
     - Full dedicated viewers for EventLog, Syslog, SNMP TRAP, NetFlow/IPFIX, sFlow, ARP Watch, and OpenTelemetry.
     - Powered by Apache Parquet columnar storage for lightning-fast queries, filtering, and automated disk rotation.
  8. **Native AI & MCP (Model Context Protocol) Integration**:
     - Multi-LLM orchestration via `tensai` (Gemini, OpenAI, Claude, Ollama, Custom OpenAI-compatible endpoints such as LiteLLM).
     - Native built-in MCP server over Streamable HTTP (`/api/mcp`) exposing 48 diagnostic/management tools and 32 prompt templates to external autonomous agents.
     - Inline AI assistance dialogs (Log diagnosis, polling assistance, node health diagnosis).
  9. **Full Single-Binary Packaging**:
     - Embed the complete Svelte 5 frontend into the Go executable via `embed.FS`.

---

## 2. Tech Stack & Environment

### 2.1 Backend (Go)
* **Language Version**: Go 1.23+
* **Data Storage**:
  * **bbolt**: System configuration, network maps, node/network/line/draw-item topologies, polling configurations, credentials, PKI, and event logs.
  * **Apache Parquet**: Syslog, SNMP TRAP, NetFlow/IPFIX, sFlow, and polling metric time-series logs (columnar compression, fast filtering, safe disk rotation).
* **AI & Agent Integrations**:
  * `tensai`: Multi-LLM client (Gemini, OpenAI, Claude, Ollama, Custom OpenAI-compatible).
  * Built-in **MCP Server** (`github.com/modelcontextprotocol/go-sdk`): 48 tools and 32 prompt templates for system health, topology CRUD, pollings, alerts, logs, NetFlow, correlation analytics, and diagnostics over Streamable HTTP (`/api/mcp`).
* **Built-in Protocol Receivers & Servers**:
  * Syslog (UDP, TCP, TLS)
  * SNMP TRAP (v1, v2c, v3)
  * NetFlow v5 / v9 / IPFIX
  * sFlow v5 (Flow and Counter samples)
  * ARP Watch (Local subnet ARP monitoring, IP-MAC conflict detection)
  * OpenTelemetry (OTel OTLP receiver for traces and metrics)
  * Embedded MQTT Broker & Client
  * Private PKI (Certificate Authority, SCEP, ACME, EST RFC 7030, OCSP)
  * Web & API Server TLS / ACME Client: `github.com/go-acme/lego/v4` for automated server certificate issuance and zero-downtime hot-reload.
  * Built-in Web Application Firewall (WAF): `github.com/corazawaf/coraza/v3` + embedded OWASP Core Rule Set v4 (`github.com/corazawaf/coraza-coreruleset/crs/v4`).
* **Notifications**:
  * Email (SMTP / OAuth2), Slack, LINE, Microsoft Teams, Discord, Mattermost, Chatwork, and Webhooks.
* **Internationalization (i18n)**:
  * Backend localization package (`backend/internal/i18n`) powered by `github.com/jeandeaual/go-locale` for event logs, system resource alerts, and daemon lifecycle notifications.

### 2.2 Frontend (SPA)
* **Language / Framework**: Svelte 5 (Runes-based: `$state`, `$derived`, `$props`) + Vite + TypeScript
* **Map & 3D Panel Rendering**: **p5.js** (direct 1:1 port of `map.ts` and `vpanel.ts` from TWSNMP FK)
* **Charts & Telemetry**: **Apache ECharts** (multi-axis metric charts, traffic rates, response times, log histograms)
* **Styling & Components**: Tailwind CSS + `shadcn-svelte` / Bits UI + Lucide Icons + MDI Icons
* **Internationalization**: `svelte-i18n` (Japanese and English support)
* **Distribution**: Bundled into the final Go executable using `embed.FS`.

---

## 3. Directory Layout

```text
twsnmpneo/
├── .github/
│   └── workflows/
│       ├── test.yml              # CI: Backend tests (-race, coverage), Frontend typecheck/build
│       └── release.yml           # CD: Cross-compilation multi-arch binaries & GHCR container push
├── backend/
│   ├── cmd/
│   │   └── twsnmpneo/
│   │       └── main.go           # Application entrypoint & CLI flag parser
│   ├── internal/
│   │   ├── ai/                   # tensai multi-LLM client & built-in MCP server
│   │   ├── api/                  # REST API, WebSocket, and SSE endpoints
│   │   ├── datastore/
│   │   │   ├── bbolt/            # Document database (Nodes, Lines, Networks, DrawItems, Polling, etc.)
│   │   │   └── parquet/          # Columnar log store (Syslog, Trap, NetFlow, sFlow, Metrics)
│   │   ├── discover/             # Network discovery engine (Ping/SNMP/ARP sweep)
│   │   ├── ha/                   # Active-Standby High Availability (Heartbeat, Sync, Witness, HMAC Auth)
│   │   ├── importer/             # Legacy TWSNMP FC / FK database migration
│   │   ├── mib/                  # MIB module parser, OID tree resolver, SNMP Walk engine
│   │   ├── notify/               # Notification dispatchers (SMTP, Slack, Teams, LINE, Webhook)
│   │   ├── pki/                  # Private Root CA, TLS cert issuance, SCEP, ACME
│   │   ├── polling/              # Monitoring pollers (Ping, SNMP, HTTP, TCP, DNS, NTP, TLS, Script, gNMI, Env)
│   │   ├── receiver/             # Ingestion servers (Syslog, TRAP, NetFlow, sFlow, OTel, MQTT, ARPWatch)
│   │   ├── report/               # Aggregation engine (IPAM, Devices, Flows, Windows, Sensors, Certs)
│   │   └── waf/                  # Built-in Coraza WAF (v3 + OWASP CRS v4) Echo middleware & audit
│   └── web/                      # Embedded frontend static assets (web.go)
├── frontend/
│   ├── src/
│   │   ├── lib/
│   │   │   ├── components/       # Modals & UI controls
│   │   │   │   ├── NodeDialog.svelte         # Node editor (ports Node.svelte)
│   │   │   │   ├── NetworkDialog.svelte      # Network editor (ports Network.svelte)
│   │   │   │   ├── DrawItemDialog.svelte     # DrawItem editor (ports DrawItem.svelte)
│   │   │   │   ├── LineDialog.svelte         # Line editor (ports Line.svelte)
│   │   │   │   ├── PollingDialog.svelte      # Polling editor (ports AddPolling.svelte)
│   │   │   │   ├── NodeDetailModal.svelte    # Node detail (tabs: vpanel, ports, RMON, host, logs)
│   │   │   │   ├── ConfigModal.svelte        # System config (Map, Notify, AI, Icons, MIB, Store, BackImage)
│   │   │   │   ├── GridDialog.svelte         # Grid alignment dialog with live preview
│   │   │   │   ├── ImportMapModal.svelte     # Universal map importer (JSON & TWSNMP v4 .spm)
│   │   │   │   ├── FindNeighborDialog.svelte # Neighbor search and discovery dialog
│   │   │   │   └── HelpDialog.svelte         # Contextual markdown help dialog
│   │   │   ├── views/            # Main navigation page views
│   │   │   │   ├── MapView.svelte            # Topology map view + bottom log drawer
│   │   │   │   ├── LocationView.svelte       # Geographic GIS map view (MapLibre)
│   │   │   │   ├── ListView.svelte           # Integrated inventory management (Node, Polling, Network, Line, DrawItem)
│   │   │   │   ├── DiscoverView.svelte       # Network discovery sweep
│   │   │   │   ├── LogView.svelte            # Comprehensive logs (Event, Syslog, Trap, Flow, sFlow, ARP)
│   │   │   │   ├── OTelView.svelte           # Dedicated OpenTelemetry metrics, traces, and DAG viewer
│   │   │   │   ├── MQTTView.svelte           # Dedicated MQTT topic statistics, reports, and log viewer
│   │   │   │   ├── ReportView.svelte         # Analytics reports (Device, IPAM, Flow, Windows, Sensor, Cert, AI)
│   │   │   │   ├── PKIView.svelte            # PKI Certificate Authority & SCEP server view
│   │   │   │   └── SystemView.svelte         # System status & metrics
│   │   │   ├── map/
│   │   │   │   ├── map.ts                    # Complete p5.js map engine (ported from twsnmpfk)
│   │   │   │   ├── vpanel.ts                 # Complete p5.js 3D WEBGL panel engine (ported from twsnmpfk)
│   │   │   │   └── chart/drawitem.ts         # Gauge, Bar, Line, and KPI card canvas renderers
│   │   │   └── stores/           # Svelte 5 stores ($state) & API clients
│   │   ├── static/               # Device icons & sound files
│   │   ├── App.svelte            # Top navigation & active view router
│   │   └── main.ts
│   ├── package.json
│   └── vite.config.ts
├── Dockerfile                    # Multi-stage build (Node build -> Go build -> Minimal image)
├── docker-compose.yml
├── mise.toml                     # Local tooling & task definitions
├── SPEC.md                       # This specification file (SSOT)
└── README.md
```

---

## 4. Detailed Functional Requirements

### 4.1 UI Navigation & Layout Hierarchy
The application provides a top navbar (or collapsible sidebar) allowing users to switch between the following dedicated views:

1. **Map View (`MapView.svelte`)**:
   - Primary interactive topology canvas powered by `map.ts`.
   - Bottom real-time event log bar with expandable log drawer.
   - Quick node selection dropdown, zoom controls, full-screen map toggle, and refresh trigger.
   - Comprehensive blank area right-click context menu: Add node, Add draw item, New Network, Add Line, Check all pollings, Discover neighbors, Auto Layout submenu (Hierarchical, Cluster, Categorized, Grid alignment, Undo), Edit mode toggle (with locked interactions when disabled), and Node Info toggle.
   - Background image configuration via `ConfigModal.svelte` featuring natural dimension detection, aspect ratio locking, scaled miniature canvas placement preview, and immediate live reload without manual browser refresh.
   - Map import capability via `ImportMapModal.svelte` supporting JSON, NetJSON (`NetworkGraph`), and legacy TWSNMP v4 `.spm` formats with automatic encoding detection (Shift-JIS & UTF-8).
   - **Bulk Map Clear (`POST /api/map/clear`, Admin-Only)**: Testing/reset utility tucked inside a collapsed danger-zone accordion at the bottom of Map Settings (`ConfigTabMap.svelte`, visible only to `admin` users). Requires both an explicit acknowledgment checkbox and exact confirmation phrase (`CLEAR MAP`, also validated server-side) to atomically delete all nodes, draw items, network nodes, lines, associated pollings, AI anomaly results, and optionally polling Parquet logs, while preserving map settings, background image, users, notification/PKI configs, and other logs, and recording a `warn` audit `EventLog`.
   - **Topology HTTP API & Snapshots**: `GET /api/topology` (supports `?format=netjson|nwdiag|plantuml`, `?include_metrics=true`, `?state=...`), `POST /api/nwdiag` (builds subnet-based `nwdiag` model & PlantUML source), `POST /api/nwdiag/render` (re-renders PlantUML from customized `NwdiagModel`), `POST /api/topology/receive` (NetJSON `NetworkGraph` push ingestion), `GET/POST /api/topology/snapshots`, `GET/DELETE /api/topology/snapshots/:id`, and `GET /api/topology/diff` (structural/state diffing between snapshots or current topology).
2. **Location View (`LocationView.svelte`)**:
   - Geographic GIS map powered by MapLibre displaying nodes plotted by coordinates (`Loc` property) with state-colored icons and labels.
   - Comprehensive GIS map configuration via `ConfigModal.svelte` and quick-access `LocConfModal.svelte`: custom style JSON/URL with built-in presets (GSI Pale/Standard/Photo, OpenFreeMap Dark/Positron, OSM Bright, MIERUNE Mono, OSM Standard), default center coordinates, initial zoom, and selectable icon sizes (16-64px).
   - "Save Default View" (`SaveDef`) persists the current map center and zoom level as the default startup viewpoint.
   - Interactive placement: dropdown placement, blank-area right-click context menu modal, marker drag-and-drop repositioning with instant coordinate persistence, and selection actions (Edit node detail, Clear GIS coordinates / remove from map).
   - Lock/Unlock interaction toggle to prevent accidental dragging.
   - **Topology Link Overlay**: Renders `LineEnt` connections between geocoded nodes as GeoJSON `LineString` layers colored by line state (`showLinks` toggle).
3. **List View (`ListView.svelte`)**:
   - Integrated inventory management view featuring a left sidebar category switcher matching `ReportView.svelte`.
   - Supports 5 resource categories: **Nodes**, **Pollings**, **Networks**, **Lines**, and **Draw Items**.
   - Every category table supports sorting and pagination with selectable page sizes.
   - Includes real-time detection and safe deletion of orphaned lines (missing endpoints) and off-screen / non-interactable map items.
   - Integrates `NodeDialog`, `NodeDetailModal`, `PollingDialog`, `NetworkDialog`, `LineDialog`, and `DrawItemDialog`.
4. **Discovery View (`DiscoverView.svelte`)**:
   - IP range sweep input (CIDR/ranges), concurrent Ping/SNMP scan progress bar, discovered node table, and one-click node/polling generation.
5. **Log View (`LogView.svelte`)**:
   - Dedicated tabs for **EventLog**, **Syslog**, **SNMP TRAP**, **NetFlow / IPFIX**, **sFlow / sFlow Counter**, and **ARP Watch**.
   - Features columnar filters, regex search, time range pickers, histogram visualization, CSV export, and inline AI troubleshooting (`LogAIDialog`).
6. **OpenTelemetry View (`OTelView.svelte`)**:
   - Dedicated telemetry viewer featuring a left sidebar (`w-60`) for switching between **Metrics**, **Traces**, and **Logs** with real-time badge counts.
   - Top overview dashboard (`h-64`) featuring 4 vertical KPIs, metric type donut chart, service metric horizontal bar chart, and trace duration scatter plot.
   - Interactive service DAG topology graph, span hierarchy timeline tree, and fully sortable tables.
   - Top header action bar (Reload, Service DAG, Delete All) and per-row Actions column in Metric, Trace, and Log tables (Metric Info, Report, one-click Polling creation with automatic node association and prepopulated polling dialog, Metric Delete, and Log Detail).
   - **AI Anomaly & Root-Cause Diagnosis**: Integrated `ReportAIExplainModal` across OTel telemetry:
     - **Metric Anomaly Diagnosis (`otel_metric`)**: AI analysis of Gauge/Sum/Histogram distributions, spikes, and P95/P99 latency regressions.
     - **Trace Latency & Bottleneck Diagnosis (`otel_trace`)**: AI analysis of span hierarchy critical path, slow database queries, external API dependencies, and error spans.
7. **MQTT View (`MQTTView.svelte`)**:
   - Dedicated MQTT topic monitor featuring a left sidebar (`w-60`) for switching between **統計 (Stats)** and **ログ (Logs)** with real-time badge counts.
   - Top overview dashboard (`h-64`) with 4 vertical KPIs, State breakdown donut chart, and Top 10 topics horizontal bar chart.
   - Top header action bar (Reload, Create Polling / AI Assist, Report, Delete All, Delete) and per-row topic copy button.
   - Full column sorting, standardized state badges (colored dot + badge tag), and pretty-printed payload code block.
   - Fully theme-adaptive 7-tab MQTT analytics report modal (`MQTTReportModal.svelte`) and independent Parquet logs (`type: mqtt`) with date filtering and automatic rotation.
   - **AI Topic & Statistical Trend Diagnosis (`mqtt`)**: Integrated `ReportAIExplainModal` analyzing client message concentration, topic tree design, and anomalous states (Warn/Low).
8. **Report View (`ReportView.svelte`)**:
   - Analytics suites (powered by backend real-time aggregation engine `logreport.Engine` / `Reporter` pipeline, aligned with TWSNMP FC):
     - **Device Analytics**: LAN devices, Bluetooth, Wi-Fi APs, Switch FDB tables, Port tables.
     - **IPAM & IP Analytics**: Multi-subnet address heatmap (ECharts aggregated blocks with drilldown), IPv4 inventory, IPv6 inventory, host communication graphs.
     - **Polling Availability (SLA)**: Polling SLA stats, response times, and failure rates.
     - **Event Log Analytics**: Aggregated event logs categorized by event type, severity level, and associated nodes, including breakdown and trend analytics.
     - **Syslog Analytics**: Aggregated Syslog messages categorized by source host, application tag, facility, and severity level via real-time `SyslogStatsSummary`.
     - **SNMP TRAP Analytics**: Aggregated SNMP TRAP messages categorized by source, trap type, enterprise, and severity level via real-time `TrapStatsSummary`.
     - **NetFlow Analytics**: Top server ports, Conversations, Servers, Fumble flows, Protocols, with deviation scores (mean 50, sd 10) and penalty badges.
     - **sFlow Analytics**: Sampled flow and counter aggregation with Conversations, Servers, Fumble flows, and deviation scores.
     - **ARP Watch Analytics**: Aggregated ARP monitoring events categorized by IP/node, vendor, state (new device/MAC change), and severity level.
     - **MQTT Analytics (`MqttReport.svelte`)**: High-level MQTT KPI overview (topics, messages, clients, anomalies), topic statistics table, CSV export, AI statistical trend analysis, and one-click jump to `MQTTView`.
     - **OpenTelemetry Analytics (`OTelReport.svelte`)**: High-level telemetry KPI overview (series, services, hosts, slow traces), metric catalog, CSV export, AI full-stack observability analysis, and one-click jump to `OTelView`.
     - **TWAgent & AI Security Audit (`AgentReport.svelte`)**: Dedicated analytics suite for `twagentneo` cross-platform monitoring and AI security agents (ingested automatically on receive via MQTT, Syslog RFC 5424, and SNMP TRAP without requiring prior node/polling setup):
       - **Agents Inventory & Telemetry (`twAgentInfo`)**: Agent ID, hostname, IP, OS (`linux`/`windows`/`darwin`), version, online/offline status (LWT / heartbeat), CPU/memory/disk utilization, network throughput, and one-click registration of unregistered nodes and recommended `twagentneo` pollings onto the topology map.
       - **AI Security & Compliance Alerts (`twAgentAlert`)**: Cross-protocol Sigma rule and `tensai` local LLM judge alerts with threat verification filters (`IsThreat: YES/NO`), compliance violation tags, confidence scores, Japanese summaries (`SummaryJa`), and remediation advisories (`ActionJa`).
       - **File Integrity Monitoring (`twAgentFIM`)**: File creation, modification, deletion, and permission change events (`Op`, `Path`, `SHA256 Hash`).
       - **Security Configuration Assessment (`twAgentSCA`)**: CIS benchmark-aligned security audits (file permissions CIS-3.14, leftover files CIS-4.7, plaintext credentials/secrets CIS-3.12, system/service configurations CIS-4.1/CIS-4.8) with masked proof, remediation advice, and `tensai` local AI triage.
       - **Agent Process TCP Connections (`twAgentTCP`)**: Per-process active outbound/inbound TCP connection destinations (`Process`, `RemoteIP`, `Services`, `Count`, GeoIP country, and deviation `Score`/`Penalty`).
     - **Environmental Sensors (環境センサー)**: Tabbed analytics suite (`SensorReport.svelte`) for IoT & environmental sensors parsed from `twBlueScan` syslog:
       - **環境センサー (`envMonitor`)**: OMRON, SwitchBot, Inkbird (temperature, humidity, illuminance, barometric pressure, sound, eTVOC, eCO2, battery).
       - **電力センサー (`powerMonitor`)**: SwitchBot Plug Mini (power load W, switch ON/OFF, overload alert).
       - **人感センサー (`motionSensor`)**: SwitchBot Motion Sensor (motion detection, ambient light, battery, last move time).
       - Includes real-time signal strength (RSSI), interactive ECharts historical trend charts, multi-sensor comparison charts, sensor renaming, individual deletion, and CSV export. Radio power (twSdrPower) is unsupported.
     - **Security & Certs**: Server certificate expiration tracker, PKI CA inventory.
     - **AI Anomaly**: AI anomaly score reporting strictly aligned with TWSNMP FK (`AIList`). Displays pollings configured with log mode "異常検知あり" (`LogMode == LogModeAI`). Polling editor supports algorithm selection (`iforest`, `zscore`, `lof`, `knn`, `mahalanobis`, `hotelling`, `autoencoder`, `lstm`) and vector feature columns (`VectorCols`). Table presents Anomaly score with severity emoticon icon, Node Name, Polling, Count, and Last time. Supports row selection, Heatmap/Pie/Time analytics report modal (`AIReportModal`), feature DataFrame CSV export (`/api/ai/export/:id`), and result clearing.
     - **Polling Correlation Analysis**: Dedicated independent report category in the left sidebar (`CorrelationReport.svelte`) plus quick-launch modal (`CorrelationModal.svelte`) from `PollingDetailModal`, `PollingList`, and `PollingReport`. Supports **Auto Discovery** ($N:N$ or $1:N$ base polling, cross-node filter, state change inclusion, cancellable via `AbortController`, force-directed correlation network graph, sortable/paginated pair table) and **Pair Comparison** (node/polling filters, variable chip selectors, 5 statistical algorithms: `pearson`, `spearman`, `kendall`, `crosscorr` with time-lag profile, and multivariate/nonlinear `dcor`, plus 3 `tensai` ML algorithms: `mlp` with Permutation Feature Importance, `lstm` sequential RNN for pair analysis, and `knn` regime classification with confusion matrix, as well as dual-axis/normalized overlay, scatter+regression, lag bar chart, and variable heatmap matrix). Powered by `parquet.Store.GetPollingLogsBatch` (single-pass parallel Parquet scan + un-flushed in-memory buffer merge), REST APIs (`GET /api/correlation/candidates`, `POST /api/correlation/analyze`, `POST /api/correlation/discover`, permitted for `readonly` users), and `ReportAIExplainModal` (`report_type: "correlation"`).
     - **Network Diagram (`NwdiagReport.svelte`)**: Interactive `nwdiag`-style horizontal subnet bus architecture diagram ported from TWSNMP FK (`backend/internal/topology/nwdiag.go`, `nwdiagLayout.ts`). Groups IPv4 nodes, managed networks, and optional ARP hosts by `/24` or `/16` prefix and optional VLAN, infers cross-subnet bridges from L2/L3 lines, collapses leaf client/ARP ranges, supports live subnet customization (rename, color presets, reorder, show/hide) with instant PlantUML synchronization, and exports to PlantUML (`.puml`), SVG, and 2x PNG (also accessible via `POST /api/nwdiag`, `POST /api/nwdiag/render`, `GET /api/topology?format=plantuml`, and `ConfigTabMap.svelte`). Permitted for `readonly` users and HA Standby nodes.
     - **Anomaly Detection & Alert Integration**: Periodic evaluation of entity scores and Fumble counts; triggers `EventLogEnt` (Level: "warn", Type: "report") with 1-hour duplicate suppression when deviation score drops below `ScoreThreshold` or fumble count exceeds `FumbleThreshold`.
     - **Log Report Ingestion & DNS Reverse Lookup (`logreport`)**:
       - Flexible probe tag parsing: Extracts tags automatically for probe logs (`twWifiScan`, `twBlueScan`, `twpcap`, `twwinlog`, `twsdrpower`, `twagentneo`) even when intermediate Syslog relays alter headers or embed tags in hostnames, normalizing `type=` key-value pairs.
       - Reverse DNS Lookup with Caching: Resolves hostnames dynamically for unregistered IP nodes across packet and flow reports (`reverseLookup`) using a 1-hour cached TTL map (`sync.Map`) for zero-lag analytics.
9. **PKI & Certificate View (`PKIView.svelte`)**:
   - Left-sidebar navigation (Certificates List, CSR Creation, Certificate Issuance, Server Control, CA Setup).
   - Certificate Authority (CA) status, certificate inventory (sorting, pagination, search, CSV export), manual issuance, and SCEP/ACME/CRL/OCSP protocol servers control.
   - **Expiry Alerts & SSH Deployment**: Displays expiring/expired certificate warnings (`GET /api/pki/expiring`) and supports one-click SSH certificate/CA deployment with optional reload command (`POST /api/pki/deploy-ssh`).
   - **Shared Credentials & SSH Configuration Management (`SSHBatchModal.svelte`, `ConfigTabSsh.svelte`)**: Reusable SSH/SNMP credential profiles (`CredentialEnt`, `/api/credentials`), auto-generated backend Ed25519 SSH client keypair with public-key-only export/rotation (`GET /api/ssh/public-key`, `POST /api/ssh/public-key/regenerate`), SSH server host public key verification (`NodeEnt.PublicKey` via `FixedHostKey` / TOFU auto-registration), strict read-only command allowlist (`BuiltinAllowedCommands` + `<datadir>/ssh_allowed_commands.txt` with metacharacter filtering on load, exposed read-only at `GET /api/ssh/allowed-commands`, enforced across `/api/ssh/exec`, `/api/ssh/backup`, `/api/pki/deploy-ssh`, and `SSHPoller`), `admin`-only RBAC for SSH ops/credentials/PKI deploy with detailed user/IP audit logs, multi-node concurrent SSH command execution (`/api/ssh/exec`), and configuration backup with line-by-line drift detection (`/api/ssh/backup`, `/api/ssh/backups`).
   - Diagnostic tools (Ping, MIB Browser, gNMI, WOL) are launched as modals from Map context menu & NodeDetailModal.
10. **System View (`SystemView.svelte`)**:
   - Fully compatible with TWSNMP FK resource monitor.
   - Top status summary cards: CPU utilization, Memory usage, Goroutines, Disk usage, Process Uptime, and Build/Git version.
   - **Self-Update & Environment Adaptation**: Live badge indicator when a new release is published on GitHub, one-click update trigger modal (`SystemUpdateModal.svelte`), release changelog inspection, and environment-aware update pathways: displays 'brew upgrade twsnmp/tap/twsnmpneo' for Homebrew installations, indicates debug mode when running in debug/dev builds, directs container users to 'docker compose pull', and executes in-place self-update with backup and automatic reconnect/reload for curl/standalone binary installations. Also supports CLI `twsnmpneo update` (and `twsnmpneo -update`) with identical environment adaptation.
   - ECharts multi-metric time-series telemetry charts (CPU, Memory, Goroutines, Disk I/O & Capacity).
   - Internal daemon services health (including receiver bind error detection with `status: "error"` and diagnostic error details propagated to overall system status), receiver packet/message counters, and runtime version details.
11. **Header Utility Bar & System Config (`ConfigModal.svelte`)**:
   - System settings button is located as an icon-only button on the top-right header utility bar.
   - The sidebar separates Map Settings, Polling Settings, and Database settings, alongside receivers, notifications, AI / LLM, and MIB management. Map options (name, size, icons, background image, and import), polling/SNMP parameters, and GeoIP, event-log retention, and datastore settings each have dedicated panels.
   - **Log Retention Policy**: Independent retention settings for bbolt (`EventLogDays`, default: 30 days) and Parquet columnar logs (`ParquetLogDays`, default: 14 days, with legacy `LogDays` fallback). Automated rotation background cleaner enforces both bbolt EventLog cleanup (`CleanOldEventLogs`) and Parquet file rotation (`LogStore.Rotate`).
   - **Report Settings**: Configures Report Retention Days (`ReportDays`, default: 30), Max Report Entries (`ReportLimit`, default: 10000), Low Score Alert Threshold (`ScoreThreshold`, default: 35.0), and Fumble Alert Threshold (`FumbleThreshold`, default: 10) directly within the Database configuration tab.
   - **Database Scheduled Backup & Management**: Automated backup schedule for `twsnmpneo.db` (bbolt) supporting multiple modes (`daily`, `once`, `once_daily`, or disabled), customizable schedule time (HH:MM, default: `03:00`), retained generations (1 to 30 generations with automatic rotation), and a lightweight `ConfigOnly` option (extracts topology and settings while excluding high-volume event logs and OTel traces). Utilizes transaction-safe `bbolt.Tx.CopyFile` to eliminate database corruption risks. Provides a dedicated Backup Manager modal (`BackupManagerModal.svelte`) in `SystemView.svelte` for on-demand backups, archive inspection, downloading, and removal. Supports offline CLI flags `-backup <dir>`, `-restore <backup_file>` (with automatic pre-restore backup), and `-compact <target_file>`.
   - OAuth2 mail-provider redirect URIs use `https://<public-host>/api/notify/oauth2/callback` (HTTP is allowed only for localhost) and must be registered with the provider. SMTP and webhook tests may connect to local/private servers; link-local and metadata service addresses are rejected.
   - **Log Storage in Daily Reports**: Daily operational reports sent via email and webhook include total storage utilization and disk footprints for both bbolt and Parquet log repositories.

---

### 4.2 Topology Map & Graphics Engine (`map.ts` Port)

* **Engine Core**: Direct port of `twsnmpfk/frontend/src/lib/map.ts` into TypeScript/Svelte 5.
* **Canvas Sizing**: Auto-responsive (e.g. 2500x5000 / 4093x2894) with dynamic scaling (`scale` from 0.05 to 3.0).
* **Node Rendering**:
  - State rendering: Normal (no glow), Low (amber glow/blink), High (red glow/blink), Unknown (grey).
  - Icons: Support Material Design Icons (MDI font code) and uploaded PNG/SVG custom icons from datastore.
  - Labels: Formatted node name, IP address, font scaling.
* **Network Node (ネットワーク / Network Port Panel)**:
  - Container box rendered with border and background representing managed/unmanaged networks (switches, routers, subnets).
  - Supports two switchable display modes (`DisplayMode`: `grid` / `device`):
    - **Port Grid (`grid`)**: Displays header with Network Name, error message or status, and renders a grid of ports with `port.png` texture, LED circle (green for UP, grey for DOWN), and port number/name labels.
    - **Real Device Panel (`device`)**: Ported from `twsnmpfk` (`devicePanel.ts` & embedded catalog of 12 vendors / 35+ popular models). Renders either a user-uploaded faceplate image (PNG/JPEG/WebP/sanitized SVG) or a parametric chassis with rack ears, RJ45/SFP port shapes, live Link UP/DOWN LEDs, LAG groups, interactive port hover tooltips, and configurable panel width (`ImageWidth`, 240–1200px). Includes SNMP/ENTITY-MIB/sysDescr auto-detection (`POST /api/networks/:id/detect-device`) and custom model/port calibration management (`ConfigTabDevicePanel.svelte` & `DeviceCalibrationModal.svelte`, `/api/devices/catalog*`).
  - Line termination calculations (`getLinePos`) use specific port coordinates (`NET:<networkID>`) rather than center of container in both grid and real device panel modes.
* **Lines (Connections)**:
  - Source-to-Destination drawing between nodes or between a node and a specific network port.
  - State color inheritance: Red for high, orange for low, blue/green for normal.
  - Dynamic line thickness and animated dash flow representing traffic bandwidth utilization.
* **Draw Items (All 11 Types)**:
  - `Type 0/1`: Basic Geometric Shapes (Rectangles, Ellipses).
  - `Type 2`: Text Box with font size, color, background opacity.
  - `Type 3`: Static Image / Diagram overlay.
  - `Type 4`: Container Box / Grouping border.
  - `Type 5`: Classic Polling Metric Gauge.
  - `Type 6`: Modern Radial Gauge (`gauge()` canvas renderer).
  - `Type 7`: Horizontal Bar Chart (`bar()` renderer).
  - `Type 8`: Sparkline Trend Chart (`line()` renderer).
  - `Type 11`: Modern KPI Card (`kpi()` renderer) with formatted numbers, subtitle, and sparkline.
* **Map Operations**:
  - Left-click drag to select and move nodes/items.
  - Mouse wheel zoom in/out, strict boundary clamping, and top-right pinned reload control.
  - Node right-click operations: info (情報), 再確認, PING, MIBブラウザー, gNMIツール, Wake On Lan (MACアドレスがあるノードのみ表示), 編集, 接続先を探す, コピー, 削除, and configured URL open.
  - Dedicated full-featured dialogs ported from `twsnmpfk`: `PingDialog` (Normal, Smoke, Trace, and MTR modes with realtime response charts, hop flow diagrams, and statistics), `MIBBrowserDialog` (hierarchical MIB tree selector, SNMP Get/GetNext/Walk/Table queries, and polling generation), and `GNMIToolDialog` (gNMI capabilities, path Get queries, and polling generation).
  - SW-HUB right-click menu: info (情報), immediate recheck (再確認), PING, SNMP MIB Browser, neighbor discovery (接続先を探す), 編集, port-line editing (ライン編集), and 削除.
  - SW-HUB reports summarize configured ports and connected lines; managed networks recheck port state via SNMP, while unmanaged networks inherit each port's state from its connected peer (bound polling or node state, `up` for unmanaged-to-unmanaged links, `unknown` when unconnected, matching TWSNMP FC/FK; optional IP PING check when an IP is configured).
  - Shift-click on two endpoints (node/network in any combination) always opens `LineDialog` to add a new line (supports multiple parallel lines between nodes and multiple ports between a network and a node; clicking a network port pre-selects that port). Line editing and disconnection are performed via the line right-click context menu, double-clicking a line, `NetworkLinesDialog`, or `LineList`.
  - Network (SW-HUB) context menu action for batch port line management (`NetworkLinesDialog`).
  - Network and Node context menu action for topology discovery to detect and auto-connect neighbors (`FindNeighborDialog`, `/api/topology/neighbors/:id`, `/api/topology/connect-lines`).
  - Automatic deletion cascading: deleting a node automatically removes associated pollings, connected lines, and cleans up orphaned entries across datastore.
  - Background image loading with positioning and scaling.
  - Audio alert integration (`BeepHigh`, `BeepLow`).

---

### 4.3 3D Virtual Hardware Panel Engine (`vpanel.ts` Port)

* **Engine Core**: Direct port of `twsnmpfk/frontend/src/lib/vpanel.ts` using p5.js in WEBGL mode.
* **Chassis Rendering**: 3D extruded metal/dark box with dimensions calculated dynamically from total port count and `portWrap`.
* **Port Visuals**:
  - Front RJ45 port texture planes (`port.png`).
  - Link status LED: 3D sphere colored green (`#11ee00`) for UP, grey (`#999999`) for DOWN.
  - Port speed LED: 3D sphere colored amber (`#eeaa00`) for 1Gbps+, grey for 100Mbps/down.
  - Port sequence numbers embossed on front panel.
  - Rear LED duplicates and blue POWER status LED.
* **Interactive Camera**: Orbit controls (mouse rotation, pan, zoom), toggleable continuous rotation, zoom slider.

---

### 4.4 Map Element Editors

* **Node Editor (`NodeDialog.svelte`)**:
  - Input fields: Name, IP Address, MAC Address, Address Mode (`ip`=固定IP / `mac`=固定MAC / `host`=ホスト名), Icon selector, Custom Image icon selector, SNMP Version (v1/v2c/v3), Community, v3 User/Auth/Priv, SSH User/Key, URL, Location coordinate (lat,lng), AutoAck toggle.
  - **Address Mode Handling (`twsnmpfk` parity)**:
    - `ip` (Fixed IP): Static IP address, MAC is populated or monitored from ARP table.
    - `mac` (Fixed MAC): Tracks and updates node IP address when device changes IP in local ARP table.
    - `host` (Host Name): Node Name is treated as hostname. Resolves IP via DNS lookup upon save and periodic ARP/Host checks. IP input field is optional in this mode.
  - **No Automatic Polling on Creation**: Nodes are added without implicitly generating default ping pollings. Pollings are managed explicitly by user or auto-detection.
  - **Node State Aggregation**: Node state is aggregated across all active pollings (`Level != "off"`) with severity priority `high` > `low` > `warn` > `repair` > `normal` > `unknown`. Pollings with `Level = "off"` (停止) are excluded from node state calculations and do not trigger node severity alarms.
  - Integration with `NodeAutoDetectDialog`: Automatic SNMP detection of sysName, sysDescr, interfaces, and suggested pollings.
* **Network Editor (`NetworkDialog.svelte`)**:
  - Input fields: Network Name, IP Address, Description, SNMP settings (v1/v2c/v3, Community, User, Password), URL, Unmanaged toggle.
  - Port layout configurations: Total Ports (e.g. 8, 16, 24, 48), Horizontal Port Wrap (`HPorts`), LLDP auto-detection toggle, ARP watch toggle.
  - Interactive Port Definitions Table: List of ports with ID, Name, State (up/down), bound Polling, X/Y offsets, and port definition import/export capabilities.
* **Draw Item Editor (`DrawItemDialog.svelte`)**:
  - Item Type selector (Text, Box, Shape, Image, Gauge, Bar, Line, KPI Card).
  - Data binding: Link item to specific Node and Polling Metric.
  - Formatting controls: Scale, decimal format, prefix/suffix units, color picker, dark/light mode preview.
* **Line Editor (`LineDialog.svelte`)**:
  - Selection of Node 1 and Node 2 (or Network).
  - Polling bindings: Associate polling metrics from both endpoints for bidirectional traffic line width and animation speed.
  - Custom color, width, and style (solid, dashed).

* **Polling Definition & Multi-Protocol Parity (23 Polling Types)**:
  - Persist the shared `PollingEnt` configuration used by TWSNMP FK: `Mode`, `Params`, `Filter`, `Extractor`, `Script`, `Level`, `PollInt`, `Timeout`, `Retry`, `FailTolerance`, `RepairTolerance`, `LogMode`, `FailAction`, `RepairAction`, `AIMode`, `VectorCols`, `MqttURL`, `MqttTopic`, and `MqttCols`.
  - **Tolerance Thresholds (`FailTolerance` / `RepairTolerance`)**: Configurable grace periods (in seconds; `0` = immediate) requiring sustained failure or recovery before transitioning polling state, emitting event logs, or triggering actions, preventing alert flapping from transient spikes.
  - **Active RADIUS Polling (`radius`) & 802.1X Session Tracking**: Supports RFC 5997 `status-server` and PAP `auth` synthetic checks (`RADIUSPoller`), RADIUS Accounting ingestion (`POST /api/radius/accounting`), active/stale session management (`/api/radius/sessions`, `/api/radius/sessions/cleanup`), and scheduled Maintenance Windows (`MaintenanceWindowEnt`, `/api/maintenance`) suppressing alert actions for `all`/`node`/`group` targets (`NodeEnt.Groups`).
  - The polling editor exposes these shared fields and retains FK field names in the API/data model. Polling scheduling, execution orchestration, and the `Poller` interface remain NEO-owned.
  - Complete support for all 23 polling types from TWSNMP FK:
    1. **PING (`ping`)**: ICMP/UDP echo polling. Uses the selected node's IP and supports FK's default mode, `line`, and `smoke` modes. `Params` supports legacy numeric payload size and `size`, `ttl`, and (for `smoke`) `count` options. Nanosecond RTT values, failure level selection, smoke statistics, and smoke-mode JavaScript boolean state evaluation are compatible with FK.
    2. **SNMP (`snmp`)**: Full parity with TWSNMP FK across all 9 modes and SNMPv3 security parameters (`v1`, `v2c`, `v3auth`, `v3authpriv`, `v3authprivex`, `v3sha256aes128`, `v3sha512aes256`):
       - `get` / `(default)`: Multi-OID GET queries with `delta` and `ps` (per-second rate) computation, string filter matching, and Otto JavaScript scripting.
       - `sysUpTime`: System uptime polling with wrap/reboot detection and `deltaSysUpTime` calculation.
       - `ifOperStatus`: Interface operational status check (`ifOperStatus.<idx>` / `ifAdminStatus.<idx>`).
       - `traffic`: Ingress/egress bandwidth calculation (`bps`, `obps`, `pps`, `opps`, `bytes`, `outBytes`, `errors`) using 32-bit and 64-bit HC counters from `ifXTable`.
       - `count`: Table Walk with regex filter count and Otto boolean evaluation.
       - `process`: Host resource process polling (`hrSWRunName`) with PID summation to detect process restarts/changes.
       - `stats`: Numeric MIB table Walk computing `count`, `sum`, and `avg`.
       - `hrSystemDate`: RFC 2579 DateAndTime parsing with clock drift calculation (`diff` in seconds) and Otto scripting.
       - `script`: Free-form Otto JavaScript polling injecting a callable `snmpGet(oidName)` function.
    3. **gNMI (`gnmi`)**: OpenConfig gNMI telemetry polling via `github.com/openconfig/gnmic/pkg/api` (`get` and `subscribe` streaming modes) with target authentication and JSON path/XPath data extraction.
    4. **TCP (`tcp`)**: Plain TCP socket connectivity check with optional banner capture and regex pattern matching.
    5. **HTTP / HTTPS (`http`)**: Web service and API polling with support for `hash` mode (SHA256 response body change detection), `metrics` mode (Apache, Nginx, Fiber JSON metrics parsing), `metrics/json` mode (dynamic JSON object metric extraction), and **AI/LLM endpoint monitoring** (`llm/openai`, `llm/ollama`, and `llm/*` prefix) querying API model lists (`/v1/models` or `/api/tags`) to monitor availability, response latency (`rtt_ms`), and available model count (`models`) with automatic authentication token extraction (`Bearer ...`, `sk-...`, `Key: Val`) from `Filter`, and Otto JavaScript scripting with full HTTP context (`status`, `code`, `rtt`, `interval`).
    6. **TLS (`tls`)**: TLS certificate check supporting modes `verify` (valid certificate chain), `version` (TLS protocol version restriction), `expire` (remaining days threshold verification), `cert` (dedicated server certificate monitoring report with full attributes: issuer, subject, serialNumber, start/end dates, remaining days, key strength, PQC readiness, and state evaluated against configured polling Level), and `pqc` (Post-Quantum Cryptography readiness check verifying hybrid/PQC key exchange such as `X25519MLKEM768` / `SecP256r1MLKEM768` / `SecP384r1MLKEM1024` / `MLKEM1024` or `full` KEX+`MLDSA` certificate via `Script`). Populates FK-compatible fields (`rtt`, `version`, `cipherSuite`, `valid`, `issuer`, `subject`, `notAfter`, `notBefore`, `serialNumber`, `days`, `key`) plus PQC fields (`keyExchange`, `pqcKex`, `signatureAlgorithm`, `pqcCert`, `pqcStatus`).
    7. **DNS (`dns`)**: Supports record resolution types (`ipaddr`, `addr`, `host`, `mx`, `ns`, `txt`, `cname`). In `ipaddr` mode, automatically detects IP address changes across polling runs. Evaluates JavaScript boolean expressions via Otto VM in other modes.
    8. **NTP (`ntp`)**: Uses `beevik/ntp` to query target servers and populates `rtt`, `stratum`, `refid`, and clock `offset` in nanoseconds, matching FK fields.
    9. **Syslog (`syslog`)**: Log monitoring over indexed log stores. Modes: `count` (matching message frequency), `pri` (facility/severity filtering), `stats` (message volume aggregation), `sigma` (automated Sigma rule threat detection evaluating critical/high security matches), and `twagent` (RFC 5424 `[twsnmpneo@17862 ...]` structured data extraction for `twagentneo` security, FIM, SCA, and resource alerts: `threatCount`, `compCount`, `fimCount`, `scaCount`, `resourceCount`, `lastRule`, `lastOp`, `lastPath`, `lastResource`, `lastSCARule`, `lastSCAPath`).
    10. **SNMP TRAP (`trap`)**: Trap log reception monitoring over indexed trap stores (`count`, `stats`, and `twagent` modes, automatically extracting `TWAGENT-NEO-MIB` varbinds such as `severity`, `category`, `ruleTitle`, `aiJudge`, `aiSummary`, `aiAction`, `threatCount`, `compCount`, `fimCount`, `scaCount`, `resourceCount`, and `heartbeatCount`).
    11. **ARP Log (`arplog`)**: ARP inspection log monitoring for new/changed IP-MAC associations (`count` and `stats` modes).
    12. **NetFlow (`netflow`)**: Flow record monitoring over indexed NetFlow stores. Modes: `traffic` (bytes/packets per second), `count` (flow count), and `stats` with source, destination, port, and protocol filters.
    13. **Command (`cmd`)**: Executes local OS shell commands with `$IP` and `$NODE` template variable substitution, timeout bounds, and Otto evaluation of `exitCode`, `lastTime`, and extracted variables.
    14. **SSH (`ssh`)**: Remote execution over SSH with user/password or public key authentication, host key handling, timeout enforcement, and Otto script evaluation.
    15. **Report (`report`)**: Polling based on traffic and anomaly report metrics.
    16. **TWSNMP (`twsnmp`)**: Queries remote TWSNMP instances via `/mobile/api/mapstatus`, handles Basic Auth, and maps overall status and counts (`high`, `warn`, `low`, `normal`, `repair`, `dbsize`).
    17. **TwLogEye (`twlogeye`)**: Integration with TwLogEye log analysis daemon for log query counts and statistical thresholding.
    18. **Pi-Hole (`pihole`)**: Queries Pi-Hole DNS ad-blocker API, monitoring blocked queries, domain lists, and ad blocking percentage.
    19. **LXI (`lxi`)**: Scientific and industrial test instrumentation polling over SCPI raw TCP socket (port 5025). Exposes `lxiCommand(cmd)` and `lxiQuery(cmd)` built-in functions inside Otto VM scripts.
    20. **Monitor (`monitor`)**: Gathers local host resource telemetry (CPU, Memory, Disk, Load, Network, Goroutines, Heap) via `monitor.Monitor` and supports Otto JavaScript threshold scripting.
    21. **MQTT (`mqtt`)**: Connects to external MQTT brokers (plain TCP or TLS) or inspects topics received by the embedded MQTT broker (`ListMqttStats` and Parquet `mqtt` logs), supporting `twagentneo` topic telemetry extraction (`metrics`, `interface`, `status`, `alert`, `fim`, `sca`) and JavaScript evaluation.
    22. **OpenTelemetry APM (`otel`)**: Ingested OpenTelemetry telemetry evaluation without external agents:
        - `metric`: Evaluates OTel metrics (Gauge, Sum) matching metric name and optional host/service filters; computes `gauge`, `sum`, `min`, `max`, `count`, and `elapsed` (seconds since last received metric).
        - `trace`: Evaluates distributed trace spans across selectable lookback windows (`5m`, `15m`, etc.) with optional service/operation filters; computes `totalSpans`, `errorSpans`, `errorRate` (percentage), `avgDur`, and `p95Dur` (P95 duration in milliseconds), detecting HTTP 4xx/5xx status codes, gRPC errors, and span error attributes.
        - `heartbeat` / `last`: Verifies heartbeat activity by measuring seconds since the most recent telemetry was ingested against configured threshold (`pe.Timeout`).
        - Supports Otto JavaScript scripting and custom severity thresholding.
    23. **STUN (`stun`)**: Discovers mapped public IP, external port, and local socket via `internal/stun` (UDP4/UDP6). Tracks external IP changes and supports Otto VM evaluation.
    24. **Built-in WAF (`waf`)**: Monitors the embedded Coraza WAF (`internal/waf`) via two modes: `stats` (runtime counter deltas `checked_delta`, `detected_delta`, `blocked_delta`, `rate_limited_drops_delta`, per-second rates, and `active`/`mode` status with Otto JS and AI anomaly detection support) and `log` (Parquet `waf` log window aggregation with `action`, `ip`, `rule`, `uri` parameter filters and regex `Filter`, computing `count`, `detected`, `blocked`, `unique_ips`, `unique_rules`, `unique_uris`).

* **Otto JavaScript VM Script Engine & Built-in Functions**:
  - Full compatibility with TWSNMP FK script execution engine:
    - `setResult(name, value)`: Dynamically writes or updates metric values into `pe.Result` and makes them available to both the Otto VM and subsequent polling evaluations.
    - `getResult(name)`: Retrieves the current value or previously stored value of a metric.
    - `setLevel(level)`: Dynamically overrides the polling status level (`"normal"`, `"repair"`, `"warn"`, `"low"`, `"high"`, `"info"`, `"off"`).
    - Historical Metrics (`<key>_last`): All metrics from the previous polling run are automatically bound with the `_last` suffix (e.g. `load_last`, `rtt_last`, `bytes_last`) for rate and delta computations.
    - Interval variables: `interval` and `iterval` (legacy FK compatibility) set to `pe.PollInt` in seconds.
    - Extractor Pattern & Body Helpers: `internal/extractor` provides `getBody()` (raw body string), `jsonpath(path)` (JSONPath queries), and `goquery(selector)` (HTML CSS selector queries), alongside Grok named capture patterns.
    - Protocol Helpers: Injected functions for specialized pollers such as `snmpGet(oidName)`, `lxiCommand(cmd)`, and `lxiQuery(cmd)`.

* **Polling Template System & Auto-Deployment**:
  - **Embedded Bilingual Templates**: Built-in template repository loaded from embedded JSON files (`polling_ja.json` and `polling_en.json`).
  - **Template Endpoints**:
    - `GET /api/polling/templates?lang=ja`: Lists all available monitoring templates.
    - `GET /api/polling/template/:id?lang=ja`: Fetches detailed configuration of a single template.
    - `POST /api/polling/auto`: Batch-generates polling instances from a template for a given node.
    - `POST /api/polling/autogrok`: Automatically infers Grok extraction patterns from sample log text.
  - **AutoParam Interface Expansion**:
    - When a template defines `AutoParam == "ifIndex"`, the backend performs an SNMP walk on the target node (`ifType`, `ifName`, `ifDescr`) to discover active physical interfaces and generates dedicated polling instances for each interface (e.g. traffic or status per port), substituting `$i` in parameters with the interface index.
  - **Frontend Template Selector (`PollingTemplateDialog.svelte`)**:
    - Accessible directly from `ListView.svelte` and `MapView.svelte` ("テンプレートから追加" button).
    - Features keyword search, protocol type filtering, side-by-side template detail preview, single-template application, and batch auto-deployment across interfaces.
    - Includes pre-packaged templates for OTel Metric monitoring, OTel Trace error rate/P95 latency, OTel Telemetry heartbeat, and OpenAI-compatible/Ollama LLM API health and model monitoring.

---

### 4.5 Node Detail & Telemetry Modal (`NodeDetailModal.svelte`)

* **Window Sizing & Layout**:
  - Horizontal landscape modal layout (`w-full max-w-6xl h-[88vh]` or `max-w-7xl`) tailored for wide multi-column data visualization and side-by-side inspection, matching `twsnmpfk` layout aesthetics.
* **Tabs & Specifications**:
  1. **Basic Info Tab (`基本情報 / Basic Info`)**:
     - Key-value item list (Node Name, State badge, IP Address, MAC Address with one-click copy button and feedback indicator, Vendor name, Description, Coordinates, Auto-Ack).
  2. **Virtual Panel Tab (`パネル / Panel`)**:
     - Embedded 3D `vpanel` canvas for live port inspection with auto-rotation toggle and zoom in/out controls.
     - **SNMP-Not-Supported Detection**: If SNMP is not configured on the node (`snmp_mode` is none/empty), the modal must explicitly display an informative amber alert card (`nodeDetail.snmpNotSupportedTitle` / `nodeDetail.snmpNotSupportedDesc`) rather than an empty, black, or hanging canvas.
  3. **Ports Tab (`ポート / Ports`)**:
     - SNMP interface port table (Port name, Link Status badge, Link Speed, Ingress Rx bytes, Egress Tx bytes).
     - Full column sorting (ascending/descending) and table pagination controls.
     - If SNMP is not configured, displays the SNMP-not-supported alert card.
  4. **Polling Tab (`ポーリング / Polling`)**:
     - Full tabular list displaying all pollings configured for this node (State, Name, Type, Target, Last Value, Last Time).
     - Standardized column sorting, pagination controls, and compact vertical row spacing matching `ListView.svelte`.
  5. **Event Log Tab (`イベントログ / Event Log`)**:
     - Tabular list of historical event logs filtered for this node (Time, Level, Type, Event Message).
     - Column sorting, pagination controls, compact row spacing, and non-breaking single-line timestamps (`whitespace-nowrap font-mono`) to prevent unwanted multiline wrapping.
  6. **Host Resource Tab (`ホストリソース / Host Resource`)**:
     - Sub-tab navigation for **System**, **Storage**, **Device**, **File System**, and **Process**.
     - Full column sorting, pagination controls, compact row spacing, and SNMP-not-supported handling.
  7. **RMON Tab**: RMON Ethernet statistics (drop events, packets, broadcast, multicast, CRC align errors, collision counters).
  8. **Diagnose Tab**: One-click health check (Ping test, SNMP connectivity check, Web port test).

* **Polling Detail & Log Analysis Modal (`PollingDetailModal.svelte`)**:
  - Accessible landscape multi-tab report (`max-w-6xl h-[88vh]`, maximize toggle to `96vw x 95vh`), opened from `PollingList.svelte`, `NodeDetailModal.svelte`, and `PollingReport.svelte`.
  - **Tabs**:
    1. **Basic Info**: Configuration parameters, target, filter/extractor, script, schedule (`PollInt`, `Timeout`, `Retry`, `LogMode`), and latest result key/value table with JSON copy.
    2. **Downtime & SLA**: SLA %, total downtime, outage count, MTBF, MTTR, monitored span, downtime duration timeline chart, and sortable downtime event log.
    3. **Polling Logs**: Stacked state histogram with interactive ECharts `dataZoom` filtering tied to a searchable, sortable, paginated polling log table.
    4. **Time Series**: Metric selector (e.g., `rtt` and `offset` displayed in `ms`), `Raw` vs `Hourly Stats` (mean/max/min/median/variance without zero-padding empty buckets) toggle, and optional linear regression forecast trend.
    5. **Histogram & Descriptive Stats**: Sample count, mean, median, min, max, sample stddev, sample variance, and adaptive frequency distribution bar chart.
    6. **QQ Plot**: Normal probability quantile-quantile scatter plot with reference line against standard normal quantiles (`probit`).
    7. **STL Decomposition**: 4-panel synchronized ECharts breakdown (`Observed`, `Trend`, `Seasonal`, `Residual`) at hourly (`H`) or sub-hourly adaptive (`PX2`) resolution computed by `/api/pollings/:id/time-analyze`.
    8. **FFT Analysis**: Single-sided Hann-windowed FFT amplitude spectrum (with period tooltip in `s/min/h/d`) at `H` and `PX2` resolutions.
    9. **AI Anomaly**: Shared AI anomaly heatmap, distribution pie chart, and score timeline (`AIResultEnt`).
  - **Time Range, Export & Actions**:
    - Default range on open is **All Time** (`start=0, end=0, limit=10000` most recent entries), with presets (`1h`, `6h`, `24h`, `7d`, `30d`, `Custom`).
    - Supports `CSV` (raw logs) and `CSV (Data)` (numeric metrics in display units such as `ms`), manual-trigger AI diagnosis (`POST /api/ai/explain/report` with `report_type: "polling_detail"`), and non-`readonly` log clearing (`DELETE /api/pollings/:id/logs`).
  - **Backend Polling Log & Time-Analysis APIs**:
    - `GET /api/pollings/:id`: Fetch single polling entry.
    - `GET /api/pollings/:id/logs?start=&end=&limit=`: Non-flushing merge query across Parquet in-memory buffer, in-flight flush buffer, and disk files (preventing transient missing or duplicate logs during concurrent flushes; returns `{ logs, truncated }`).
    - `DELETE /api/pollings/:id/logs`: Clears matching polling logs from memory buffer and Parquet files plus `AIResultEnt` (admin/user only; `403 Forbidden` for `readonly`). Deleting a polling (`DELETE /api/pollings/:id`) also cleans up its polling logs and AI results.
    - `GET /api/pollings/:id/time-analyze?start=&end=&limit=`: Server-side time-series resampling, pure-Go LOESS STL decomposition, and `gonum` FFT computation (`TimeAnalyzeResult`).

---

### 4.6 Analytics & Reporting Engine (`report` package)

* **LAN & Device Report**:
  - Inventory of all detected MAC addresses resolved with IEEE OUI vendor database, associated IP, first seen timestamp, last seen timestamp.
* **IPAM Report**:
  - Multi-subnet address inventory supporting user-defined CIDR blocks and IP ranges.
  - Large-scale IP heatmap powered by Apache ECharts using hierarchical block aggregation and click-to-drilldown inspection.
  - Comprehensive status resolution: Used, Free, Duplicate, Polled, ARP-detected, and DHCP-assigned addresses.
  - **Managed IPAM Subnets & Allocation (`ipamSubnets` / `ipamAddresses`)**: Persistent hierarchical IPv4/IPv6 subnets (`ParentID`, `VLANID`, `Gateway`, `AlertThreshold`), rogue/conflict IP detection against live ARP/Node tables, next-available IP auto-allocation (`POST /api/ipam/subnets/:id/request-ip`), and CSV import/export (`/api/ipam/import`, `/api/ipam/export`).
* **NetJSON `DeviceMonitoring` Receiver (`POST /api/monitoring/netjson`)**:
  - Ingests OpenWISP/OpenWrt NetJSON `DeviceMonitoring` payloads (`resources`, `wireless` client counts, `mobile` RSRP/SINR/technology) into `SensorEnt` and emits low-signal alerts.
* **Flow & Server Report (NetFlow / sFlow / IPFIX)**:
  - Real-time aggregation via `logreport.Reporter` pipeline: Ingest NetFlow / IPFIX and sFlow records on packet arrival into aggregated `FlowEnt`, `ServerEnt`, and `FumbleEnt` datasets stored in bbolt, alongside persistent raw storage in Parquet.
  - Client / Server / Service direction resolution algorithm based on port, protocol, private/public IP range, and known service definitions.
  - Anomaly & Deviation Scoring (`calcFlowScore`, `calcServerScore`): Normal distribution (mean 50, sd 10) scoring with penalty calculations for high-risk countries (GeoIP), suspicious ports, and unresolvable DNS names.
  - Fumble Flow detection: Identifies unanswered TCP SYN packets/aborted connections (small packets) and ICMP error replies.
  - Dedicated APIs: `GET /api/report/flow`, `GET /api/report/server`, `GET /api/report/fumble`, and `DELETE /api/report/flow` (resets flow/server/fumble report data).
* **Syslog & SNMP Trap Analytics**:
  - Receive-time statistics aggregation via `logreport.Reporter`: Automatically updates `SyslogStatsSummary` and `TrapStatsSummary` in bbolt, capturing host-by-host distributions, tag/OID breakdowns, facility/enterprise counters, and severity error/warn/normal counters.
  - Dedicated APIs: `GET /api/report/syslog/stats`, `DELETE /api/report/syslog/stats`, `GET /api/report/trap/stats`, and `DELETE /api/report/trap/stats`.
* **Windows Analytics**:
  - Ingest Windows Event Logs via Syslog or WinRM.
  - Classify events: Logon successes/failures (Event 4624/4625), user creation/modification (4720/4726), privilege use (4672), scheduled tasks (4698), Kerberos ticket requests (4768/4769).
* **IoT & Environmental Monitoring**:
  - Temperature/humidity sensor time-series trends, threshold violation alarms.
  - Power consumption watt-hour tracking.
  - MQTT broker subscriber tracking and topic message inspection.
* **Log-derived Reports (Wi-Fi / Bluetooth / Packet Capture / Windows Event / Flow / Server / Stats / TWAgent)**:
  - Processing model: Real-time receive-time processing (matching TWSNMP FC behavior) via the extensible `logreport.Reporter` pipeline. When protocol receivers (Syslog, NetFlow, sFlow, SNMP Trap, MQTT, and OTel) receive records, they are ingested asynchronously into the report engine and persisted to bbolt in batches. No polling is required.
  - Syslog content is `key=value,key=value` with a `type` key (same format as TWSNMP FC), plus RFC 5424 structured data `[twsnmpneo@17862 ...]` from `twagentneo` (`twagentneo`, `twagentneo-fim`, `twagentneo-resource`, `twagentneo-sca`). Handled types: twWifiScan `APInfo`; twBlueScan `Device`, `OMRONEnv`, `SwitchBotEnv`, `InkbirdEnv`, `SwitchBotPlugMini`, `SwitchBotMotionSensor`; twpcap `EtherType`, `DNS`, `RADIUS`, `TLSFlow`; twwinlog `EventID`, `Logon`/`Logoff`/`LogonFailed`, `Account`, `Kerberos`, `Privilege`, `Process`, `Task`.
  - `twagentneo` multi-protocol ingestion:
    - **MQTT (`twsnmpneo/agent/{agent_id}/...`)**: Automatically updates `twAgentInfo` (`metrics`, `interface`, `status`, `heartbeat`), `twAgentAlert` (`alert`), `twAgentFIM` (`fim` / `alert`), `twAgentSCA` (`sca` / `alert`), and `twAgentTCP` (`tcp`). Furthermore, `metrics` automatically feeds `DataStore.CheckSensorMonitor` (`type: "twagentneo"`) for historical CPU/Memory/Network sensor charts, and `arp` feeds `ArpWatchServer.IngestRemoteArp` to populate remote subnet ARP/Device/IPAM tables.
    - **Syslog (`twagentneo*`) & SNMP TRAP (`TWAGENT-NEO-MIB` `.1.3.6.1.4.1.17862.3`)**: Automatically updates `twAgentInfo`, `twAgentAlert`, `twAgentFIM`, `twAgentSCA`, and `DataStore.UpdateSensor`.
  - Report kinds (`internal/logreport`): `wifiAP`, `blueDevice`, `envMonitor`, `powerMonitor`, `motionSensor`, `etherType`, `dnsq`, `radiusFlow`, `tlsFlow`, `winEventID`, `winLogon`, `winAccount`, `winKerberos`, `winPrivilege`, `winProcess`, `winTask`, `flow`, `server`, `fumble`, `syslogStats`, `trapStats`, `twAgentInfo`, `twAgentAlert`, `twAgentFIM`, `twAgentSCA`, `twAgentTCP`. Entities are stored as JSON in the bbolt nested bucket `logReport/<kind>` through `DataStore.GetLogReportData / ListLogReportData / SaveLogReportData / DeleteLogReportData / ResetLogReportData`. Field names follow TWSNMP FC.
  - Time series (RSSI, environment, power, motion) use the syslog record time and are limited to 12*24*7 samples per entity (motion: twice that). Logon, Kerberos, RADIUS, TLS flows, Flow, Server, and `twAgentTCP` entities carry `Penalty`/`Score`/`ValidScore` (mean 50, sd 10 over the kind; penalties evaluated with GeoIP country and safe services). Node names/IDs are resolved from the node IP.
  - Retention & Score Recalculation: Scheduled periodically (hourly) by the report engine in the background; entities not seen for 30 days are deleted; `wifiAP`, `blueDevice`, `dnsq`, `radiusFlow`, `tlsFlow`, `flow`, `server`, `fumble` are limited to 10000 entries (oldest first, `tlsFlow`/`flow`/`server` safest first); Bluetooth devices with a random address are deleted after one day.
  - API: `GET /api/report/log/:kind` returns all entities of a kind (JSON array), `DELETE /api/report/log/:kind` clears it. Unknown kinds return 404.
* **Server Certificate Report (サーバー証明書)**:
  - Aggregates TLS server certificates monitored via node pollings (`type: tls`, `mode: cert`).
  - Replicates TWSNMP FK tabular layout and expandable accordion view: State, Target, Port, Subject, Issuer, PQC readiness badge, Start, End, and Last time.
  - Expandable detail view displays Serial Number, validation status, error diagnostics, term, days remaining, key strength, key exchange (`CurveID`), signature algorithm, and PQC readiness status, with AI diagnosis support.

---

### 4.7 Operational Diagnostic Tools

* **MIB Browser**:
  - Embedded tree viewer for standard MIBs (RFC1213-MIB, HOST-RESOURCES-MIB, IF-MIB, RMON-MIB) and user-uploaded custom enterprise MIB files.
  - SNMP Get, GetNext, Walk, and Table operations with formatted OID output, ASN.1 syntax translation, raw hexadecimal decoding, and paginated table results.
* **Ping Tool**:
  - Interactive continuous ping generator with customizable packet payload sizes, timeout intervals, response time histogram chart, and audible chime on packet loss/recovery.
* **gNMI Tool**:
  - Query gNMI capabilities and execute gNMI Get / Subscribe requests against modern network equipment.

---

### 4.8 Built-in Servers & Protocol Receivers

* **Syslog Receiver**: High-throughput UDP, TCP, and TLS ingestion with RFC3164 and RFC5424 parsing.
* **SNMP TRAP Receiver**: UDP receiver supporting SNMPv1, SNMPv2c, and SNMPv3 traps with MIB OID name resolution.
* **NetFlow / IPFIX Receiver**: UDP receiver parsing NetFlow v5, v9, and IPFIX packets, writing to Parquet logs.
* **sFlow Receiver**: UDP receiver parsing sFlow v5 Flow Samples and Counter Samples.
* **ARP Watch Engine**: Promiscuous ARP packet snooper detecting newly connected devices, IP address changes, and ARP spoofing / conflicts.
* **OpenTelemetry Receiver**: Ingest OTel metrics and traces via OTLP.
* **MQTT Broker & Client**: Embedded MQTT message broker for IoT sensor ingestion and rule evaluation.
* **Web & API Server TLS & ACME Auto-Renewal (`certmgr`)**:
  - **3-Tier Automatic Certificate Resolution**:
    1. **ACME Mode (Highest Priority)**: Triggered when `-acme-domain` (or `-acme-url`) is configured. Requests and updates certificates via `github.com/go-acme/lego/v4`. Automatically monitors certificate expiration in the background (default: 30 days before expiry) and hot-reloads the active TLS certificate in memory (`tls.Config.GetCertificate`) without server restarts.
    2. **File Certificate Mode**: Triggered when `-cert`/`-key` or `<datadir>/cert.pem` & `<datadir>/key.pem` exist. Seamlessly loads and utilizes custom or migrated certificates.
    3. **Self-Signed Fallback Mode**: Triggered when `-tls` is specified without external certificates or ACME configuration. Automatically generates an ECDSA P-256 self-signed certificate, persists it to `<datadir>/cert.pem` & `key.pem`, and launches HTTPS.
    4. **Plain HTTP Mode**: Default operation when TLS is not enabled.
  - **Embedded HTTP-01 Challenge & Automatic HTTPS Redirection**:
    - When TLS is active and `-http-port` (default: 80) is configured, runs an embedded HTTP server that intercepts `/.well-known/acme-challenge/*` for seamless ACME validation while redirecting all standard web traffic to HTTPS (301 Moved Permanently).
  - **CLI Flags & Environment Variable Parity**: Supports `-tls`, `-cert`, `-key`, `-acme-domain`, `-acme-cert-url`, `-acme-email`, `-acme-insecure`, `-acme-renew-days`, `-http-port`, `-host`, and `-ip`. Automatically loads corresponding `TWSNMP_<NAME>` variables with backward compatibility for legacy `TWSNMPFC_<NAME>` variables (`TWSNMPFC_AUTOCERTURL`, `TWSNMPFC_AUTOCERTEMAIL`, `TWSNMPFC_AUTOCERTSANS`, `TWSNMPFC_AUTOCERTINSECURE`).
  - **API Status Endpoint**: Exposes active certificate metadata (subject, issuer, expiry, days remaining, SANs, mode) via `GET /api/cert/status`.

---

### 4.9 AI & MCP (Model Context Protocol) Integration

* **Multi-LLM Orchestration & Embedded Local LLM (`tensai`)**:
  - Unified multi-provider support: Google Gemini, OpenAI, Anthropic Claude, Ollama, Custom OpenAI-compatible endpoints (e.g., LiteLLM, vLLM) with configurable Base URL, and fully offline embedded local LLM (`tensai`).
  - **Local LLM Model & GPU Acceleration Management (`ModelManagerDialog.svelte`)**:
    - Models and native libraries (`wgpu-native`) are stored strictly within the datastore directory (`<datadir>/models` and `<datadir>/lib`) selected at startup, isolating instances without shared directories.
    - One-click preset model download (Qwen 2.5 / 2.5-Coder / 3, LLM-jp 3, Gemma 2 / 3 / 4, SmolLM2 / 3, Phi 3.5, Llama 3.2, DeepSeek R1, TinyLlama, Ruri v3 text embedding) and custom Hugging Face GGUF repository/URL downloads.
    - Pure Go ModernBERT text embedding support (`tensai.LoadEmbedder` / `Embedder`) for `modern-bert` GGUF models (e.g. Ruri v3 310M).
    - Full local model inventory with file sizes, modification dates, and interactive deletion (including tokenizer `.cache` cleanup) from the GUI.
    - WebGPU native dynamic library installer and active backend detector (GPU Metal/Vulkan/D3D12, SIMD AVX2 / arm64 NEON, or Pure Go CPU fallback).
    - Dedicated REST APIs: `GET /api/ai/hardware`, `GET /api/ai/models`, `GET /api/ai/models/presets`, `POST /api/ai/models/download`, `POST /api/ai/models/cancel`, `DELETE /api/ai/models/:name`, `POST /api/ai/hardware/download-gpu`, `POST /api/ai/hardware/cancel-gpu`, and `GET /api/ai/download/status`.
* **MCP Server Implementation**:
  - Standard JSON-RPC 2.0 tools and prompts over modern **Streamable HTTP** (`/api/mcp`) with MCP disabled by default (`EnableMCP: false`), IP/CIDR whitelist (`-mcpFrom` / `TWSNMP_MCPFROM` / Web UI; permits only loopback addresses when empty, or only the configured IPs/CIDRs when specified, rejecting empty remote addresses), and JWT authentication defaulting to `auth` mode (`-mcpMode auth|noauth` / `TWSNMP_MCPMODE` / Web UI; explicit CLI/env settings override initial stored config).
  - **Comprehensive Tools (48 tools)**:
    - **Map & Topology**: `get_node_list`, `get_node`, `add_node` (registers only the node without auto-creating a PING polling), `update_node`, `delete_node` (requires ID or unique name; cascades attached pollings and connected lines), `get_network_list`, `get_line_list`, `add_line`, `delete_line`, `get_topology_netjson`, `get_topology_diff`, `get_topology_candidates`, `approve_topology_links`, `get_system_status` (includes configured receiver statuses and uptime), `diagnose_node`.
    - **Polling & Diagnostics**: `get_polling_list`, `get_polling`, `add_polling`, `update_polling` (triggers immediate recheck), `delete_polling` (cleans up bound lines), `check_polling` (`polling_id`, `node_id`, or `all`), `get_polling_log`, `get_polling_log_data` (CSV time-series metrics), `do_ping`, `get_mib_tree`, `snmpwalk`, `snmpset`.
    - **Reports & Analytics**: `get_sensor_list` (with `type_filter` and `state_filter`), `get_mac_address_list`, `get_ip_address_list`, `get_wifi_ap_list`, `get_bluetooth_device_list` (with `public_address_only`), `get_server_certificate_list`, `get_resource_monitor_list`, `get_report_summary`, `get_ai_anomaly_list`, `analyze_polling_correlation`, `discover_polling_correlations`.
    - **OpenTelemetry APM**: `get_otel_metrics`, `get_otel_traces`.
    - **Logs & Flows**: `search_event_log`, `add_event_log`, `search_syslog`, `get_syslog_summary`, `search_snmp_trap_log`, `search_netflow`, `get_ip_address_info`, `get_mac_address_info`.
  - **MCP Prompts**: Full suite of 32 interactive prompt templates covering node/topology CRUD, polling management & recheck, ping, SNMP, NetFlow/Syslog/Trap/Event log search, AI anomaly scores, polling correlation analysis, and IP/MAC info retrieval.
* **UI AI Assist Dialogs & Common Interaction Standards**:
  - **Component Coverage**: Applies universally across all AI-driven diagnosis and generation interfaces:
    - `LogAIDialog`: Inline log row AI analysis, root cause hypotheses, and remediation suggestions.
    - `LogReportModal`: AI Comprehensive Analytics Summary tab for SLA, downtime, and log trends.
    - `ReportAIExplainModal`: Universal AI diagnosis and remediation advisor across all analytics report suites (LAN Devices, IPAM, ARP Watch, Flow/sFlow, SNMP Trap, Polling SLA, System Events, Windows Logs, Sensors, Wi-Fi/Bluetooth, Packet Capture, Anomaly Scores, Certificate Audits).
    - `AIPollingAssistDialog`: Automatic poller parameter suggestion from MIB definitions.
    - `NodeDiagnoseDialog`: Node connectivity, reachability, and failure history diagnosis.
  - **Universal Markdown Parsing & Sanitization (`AIMarkdown.svelte` & `markdown.ts`)**:
    - Centralized markdown parsing pipeline using `marked` configured with GitHub Flavored Markdown (GFM tables, strikethrough, autolinks) and `breaks: true` for soft line break / `<br>` tag support.
    - Strict XSS sanitization via `DOMPurify` allowing safe structural elements (`table`, `thead`, `tbody`, `tr`, `th`, `td`, `code`, `pre`, `p`, `h1`-`h4`, `ul`, `ol`, `li`, `blockquote`, `strong`, `em`, `hr`, `a`) while automatically attaching `target="_blank"` and `rel="noopener noreferrer"` to external links.
    - Rich light/dark typography styling:
      - **Tables**: Collapsed borders, padded headers with light/dark contrast (`bg-slate-100 dark:bg-slate-800`), zebra-striped rows (`even:bg-slate-50 dark:even:bg-slate-800/40`), cell borders, and horizontal scrolling wrapper (`overflow-x-auto`).
      - **Code**: Inline code badges (`code`) with border and subtle background, preformatted code blocks (`pre`) with dark theme container.
      - **Typography**: Headings, lists, bold text, blockquotes, and horizontal separators.
  - **Manual Trigger Workflow (No Auto-Query on Open)**:
    - AI dialogs and tabs must NOT auto-query LLMs upon being opened or tab switched.
    - Opens in an inspection and condition-setting state showing target data (log message, event, or aggregated metrics) and query options.
    - LLM query is executed only after the user explicitly clicks the trigger button (e.g. "AIログ診断を実行" / "Run AI Diagnosis" or "AIレポート生成を実行").
    - After completion, the trigger button updates to a re-execution button ("再診断を実行" / "Re-analyze"), allowing the user to re-query with modified conditions (e.g. switching language).
  - **Animated Cat Character WAIT Screen (`AnimatedCatLogo mode="loading"`)**:
    - During LLM reasoning (`aiLoading` / `isDiagnosing`), the content area displays the signature TWSNMP animated cat character logo (`AnimatedCatLogo mode="loading" size="lg"`).
    - Features animated radar pulse waves, orbiting particle rings, sweeping light beam, bounce rhythm, and pulsing reasoning status text (`$_('log.aiReasoning')` / "マルチLLM推論中...").
  - **Bilingual Query Language Selection (日本語 / English)**:
    - When the UI locale is Japanese (`$locale` starting with `ja`), AI interaction dialogs provide a prominent language toggle:
      - `日本語` (Japanese) [Default]
      - `英語 (English)`
    - When the UI is in English, language defaults to English.
    - Selected language determines prompt and system instructions passed to the LLM (mandating structured markdown output, tables, and Japanese or English responses).
    - Backend endpoint `/api/ai/diagnose` supports the optional `lang` parameter (`ja` or `en`) to deliver language-tailored alert diagnostic prompts.
  - **Modal Geometry, Scrollability & Clipboard Utilities**:
    - Dialog dimensions expand to `max-w-4xl` / `max-w-5xl` with `h-[90vh]` or `max-h-[90vh]` constraints to ensure wide comparative tables render comfortably without horizontal truncation.
    - Smooth vertical scroll applied via flexbox `min-h-0 overflow-y-auto` to the response container so extensive explanations scroll cleanly without expanding the modal past viewport boundaries.
    - Integrated clipboard copy button with visual confirmation feedback (`copied: 2s timeout`).

---

### 4.10 UI/UX Design Standards & Frontend Implementation Guidelines

To maintain consistent user experience, visual hierarchy, and cross-theme readability across all TWSNMP NEO views and components, the following architectural and visual standards must be strictly enforced.

#### 4.10.1 Dark Mode & Light Mode Parity Standards
* **Symmetrical Text & Background Pairing**:
  - Never write isolated `text-white` or `text-black` on standard UI elements (causes invisible text when themes toggle).
  - Always provide dual light/dark utility classes:
    - View background: `bg-slate-50 dark:bg-slate-950`
    - Card/Panel background: `bg-white dark:bg-slate-900`
    - Primary text: `text-slate-900 dark:text-white` or `text-slate-800 dark:text-slate-100`
    - Muted/Label text: `text-slate-500 dark:text-slate-400`
    - Border lines: `border-slate-200 dark:border-slate-800`
* **Native Browser Control Styling**:
  - Prevent native `<input type="checkbox">` and `<select>` controls from being rendered with dark styling in light mode under OS dark theme. Follow `frontend/src/app.css` conventions (`:root { color-scheme: light; }` and `:root.dark { color-scheme: dark; }`).
* **Apache ECharts Theme Adaptivity**:
  - Always initialize ECharts instances with `echarts.init(dom, isDarkMode() ? "dark" : undefined)`.
  - Chart options (text colors, axis lines, split lines, tooltip backgrounds) must dynamically evaluate `isDarkMode()` (`#1e293b`/`#334155`/`#64748b` in light mode, `#f8fafc`/`#cbd5e1`/`#94a3b8` in dark mode).

#### 4.10.2 Button Placement & Semantic Palette
* **Top Header / Action Bar Consolidation**:
  - All primary view/table action buttons (Reload, Add / Create Polling, Report, Batch Delete, Delete) must be placed on the **top right action bar** (header area).
  - Do NOT place redundant action buttons (e.g. reload, select all) in the table footer. Table footers are strictly reserved for pagination and item count summaries.
* **Row-Level (Contextual) Actions**:
  - Record-specific actions (e.g. clipboard copy, view details) must be embedded directly inside the table row cells as compact icon buttons (e.g. copy button next to topic or IP).
* **Semantic Subtle Tint Palette**:
  - Avoid high-saturation solid fills. Buttons use a unified subtle-tint design featuring a soft background, colored border, and high-contrast text:
    - **Neutral / Reload**: `bg-white dark:bg-slate-800 border-slate-300 dark:border-slate-700 text-slate-700 dark:text-slate-200 hover:bg-slate-100 dark:hover:bg-slate-700`
    - **Create / Primary**: `bg-blue-50 dark:bg-blue-950/40 border-blue-300 dark:border-blue-800/60 text-blue-800 dark:text-blue-300 hover:bg-blue-100 dark:hover:bg-blue-900/40`
    - **Report / Analytics**: `bg-emerald-50 dark:bg-emerald-950/40 border-emerald-300 dark:border-emerald-800/60 text-emerald-800 dark:text-emerald-300 hover:bg-emerald-100 dark:hover:bg-emerald-900/40`
    - **Tools / DAG**: `bg-indigo-50 dark:bg-indigo-950/40 border-indigo-300 dark:border-indigo-800/60 text-indigo-800 dark:text-indigo-300 hover:bg-indigo-100 dark:hover:bg-indigo-900/40`
    - **Delete / Danger**: `bg-rose-50 dark:bg-rose-950/40 border-rose-300 dark:border-rose-800/60 text-rose-800 dark:text-rose-300 hover:bg-rose-100 dark:hover:bg-rose-900/40`
    - **Disabled**: `opacity-40 cursor-not-allowed`

#### 4.10.3 Table Standards & Visual Cleanliness
* **Universal Column Sorting**:
  - All tabular views must support clicking any column header to sort ascending or descending.
  - Active sort column displays Lucide `ArrowUp` or `ArrowDown`; unsorted headers display semi-transparent `ArrowUpDown`.
* **Border Refinement & Selection Highlighting**:
  - Eliminate heavy, dark row divider borders. Use soft subtle dividers (`divide-y divide-slate-200/80 dark:divide-slate-800/40`) or borderless padding layouts.
  - Selected row highlight must adapt to themes: `bg-cyan-50 dark:bg-cyan-950/40 text-cyan-900 dark:text-cyan-100`.
* **Standardized Status & Level Badges**:
  - State and severity levels (Node state, Polling status/level, Event logs, Reports, etc.) across ALL screens must be standardized to uppercase English representation (`HIGH`, `LOW`, `WARN`, `INFO`, `NORMAL`, `REPAIR`, `OFF`, `UNKNOWN`) even in Japanese mode. Do NOT translate them to Japanese in status badges or level selection options.
  - State and severity levels must be rendered with a colored circle dot (`h-1.5 w-1.5 rounded-full shrink-0`) and an uppercase micro-badge (`rounded px-1.5 py-0.5 text-[9px] font-bold uppercase border leading-none`):
    - **Normal / Info**: Green dot (`bg-emerald-500` / `bg-sky-500`) + soft badge (`bg-emerald-50 text-emerald-700 border-emerald-200 dark:bg-emerald-950/40 dark:text-emerald-300 dark:border-emerald-800/60` or `sky`)
    - **Warn / Low**: Amber dot (`bg-amber-500`) + soft amber badge (`bg-amber-50 text-amber-700 border-amber-200 dark:bg-amber-950/40 dark:text-amber-300 dark:border-amber-800/60` / `bg-amber-100 text-amber-800 border-amber-300 dark:bg-amber-500/10 dark:text-amber-400 dark:border-amber-500/30`). WARN color must strictly use Amber (`#f59e0b`), never Orange or olive yellow.
    - **High / Error**: Rose dot (`bg-rose-500`) + soft rose badge (`bg-rose-50 text-rose-700 border-rose-200 dark:bg-rose-950/40 dark:text-rose-300 dark:border-rose-800/60` / `bg-rose-100 text-rose-800 border-rose-300 dark:bg-rose-500/10 dark:text-rose-400 dark:border-rose-500/30`)
    - **Repair**: Cyan/Blue dot (`bg-cyan-500` / `bg-sky-500`) + soft cyan badge (`bg-cyan-50 text-cyan-700 border-cyan-200 dark:bg-cyan-950/40 dark:text-cyan-300 dark:border-cyan-800/60`)
    - **Debug / Unknown / Off**: Slate dot (`bg-slate-500`) + soft slate badge (`bg-slate-100 text-slate-600 border-slate-200 dark:bg-slate-800 dark:text-slate-400 dark:border-slate-700`)
* **Metric Color Coding Policy**:
  - Do NOT apply arbitrary color coding to arbitrary numeric columns (e.g. packet counts).
  - Color coding is reserved strictly for threshold-based metrics (e.g. duration, latency, CPU/memory usage percentages) where higher values indicate warning or danger.

#### 4.10.4 Navigation & Dashboard Structure
* **Left Sidebar Navigation (`w-60`)**:
  - Multi-category or multi-protocol views (LogView, ReportView, ListView, OTelView, MQTTView) must use a fixed left sidebar (`w-60`) rather than top horizontal tabs.
  - Sidebar items must display real-time count badges that load concurrently on mount so badges do not default to 0 before interaction.
* **Top Summary Dashboard (`h-64`)**:
  - Tabular views should feature an upper dashboard (`h-64`) above the main table.
  - Layout: 4 compact vertical KPI cards on the left edge, and broad breakdown charts (status donut charts, top N horizontal bar charts, scatter plots) on the right.

#### 4.10.5 Multi-Language & Internationalization (i18n) Standards
* **Backend Internationalization Architecture (`backend/internal/i18n`)**:
  - **CLI Configuration & Detection**:
    - Supported via `-lang` command-line flag (`en` or `ja`).
    - Uses `github.com/jeandeaual/go-locale` in `init()` for automated OS locale detection with an `en` fallback.
  - **Translation Engine & Key Management**:
    - Master keys are maintained in English (`Trans(key)`), returning localized Japanese text when active language is `ja` and falling back to the English key when unregistered or unsupported.
    - Thread-safe runtime configuration via `sync.RWMutex` (`SetLang(l)`, `GetLang()`).
  - **Localized Event Logs & Notifications**:
    - All backend-generated event logs (topology mutations, node/polling/line/network/draw-item CRUD, ARP watch events, storage/memory/CPU resource alerts, receiver lifecycles) are dynamically localized through `i18n.Trans()`.
* **Frontend Framework & Storage (`svelte-i18n`)**:
  - Internationalization is managed via `svelte-i18n`. Supported locales are Japanese (`ja`, default) and English (`en`).
  - Active locale preference is stored in `localStorage` under `twsnmp_locale` and toggled directly via the top navbar language switch button.
* **100% Translation Key Parity**:
  - `frontend/src/locales/ja.json` and `frontend/src/locales/en.json` must maintain strict 1:1 key parity. All translation keys present in one locale file must exist in the other.
  - Zero tolerance for hardcoded non-English/non-Japanese text in Svelte views. All user-facing strings must use `$_('...')` or dynamic locale guards (`(get(locale) || 'ja').startsWith('ja') ? ... : ...`).
* **Common Utilities & Formatting (`common.ts`)**:
  - **State Names (`getStateName(state, t)`)**: Returns localized state names dynamically based on locale (e.g. `重度障害` / `High Severity`, `軽度障害` / `Low Severity`, `注意` / `Warning`, `正常` / `Normal`, `復旧` / `Repaired`, `不明` / `Unknown`).
  - **Duration Formatting (`renderDuration(sec)`)**: Dynamically outputs `X日 Y時間 Z分 W秒` in Japanese mode, and `Xd Yh Zm Ws` in English mode.
  - **Metadata Collections (`stateList`, `iconList`, `addrModeList`)**: Must include English metadata fields (`textEn`, `nameEn`) and accessor functions (`getIconName(val)`, `getAddrModeName(val)`).
* **Canvas & Telemetry Chart i18n (`map.ts`, `vpanel.ts`, `echarts`)**:
  - Canvas graphics engines and ECharts tooltips/axes must reactively determine locale via `(get(locale) || 'ja').startsWith('ja')` to ensure all chart legends, axis names, and canvas labels render in the active language.

#### 4.10.6 GeoIP Database Management Standards
* **Database Format**: MaxMind GeoLite2 / GeoIP2 City & ASN binary databases (`.mmdb`).
* **Theme-Adaptive Upload UI**:
  - The GeoIP upload and management card in `ConfigModal.svelte` must fully adapt to dark and light modes (`bg-slate-50 dark:bg-slate-950/60`, `border-slate-200 dark:border-slate-800`).
* **Lifecycle & Operations**:
  - Upload via `/api/conf/geoip` with automatic database version extraction.
  - One-click deletion via `/api/conf/geoip` with confirmation prompt and live status reflection.

#### 4.10.7 MIB Module & Definition Management Standards
* **Configuration Modal Integration (`ConfigModal.svelte`)**:
  - Dedicated **MIB管理 / MIB Management** sidebar tab aligned with `twsnmpfk` settings.
  - Comprehensive tabular overview of loaded standard built-in MIBs (`int`) and user-extended MIBs (`ext` from `extmibs`).
  - The modal is wide enough to keep MIB table columns on one line; narrow viewports may scroll the table horizontally.
  - Search and filter bar for instant module name, file path, type, and error filtering.
  - Visual status indicators: Green OK badge for valid MIB modules, soft rose warning badge with tooltip for syntax or parent-resolution errors.
* **Lifecycle & Operations**:
  - **Upload Extended MIB**: Upload SMIv1/SMIv2 MIB definitions (`.txt`, `.mib`, `.asn1`, `.my`) via `POST /api/mib/upload` into `./data/extmibs`, automatically re-parsing and rebuilding the MIB tree.
  - **Delete Extended MIB**: Delete user-added MIB files via `DELETE /api/mib/modules` with path traversal protection restricted to `extmibs`.
  - **Reload**: Force re-parsing and cache invalidation via `POST /api/mib/reload`.
  - **Hierarchical MIB Tree Inspection**: Embedded tree browser modal (`showMIBTreeModal`) allowing search and navigation of all loaded OID nodes and their metadata.

---

### 4.11 Authentication & Multi-User Management

* **Authentication Architecture**:
  - **Token & Session Management**: Modern JWT (HMAC-SHA256) session tokens issued upon successful credentials verification. Persisted securely in `HttpOnly`, `SameSite=Lax` cookie (`twsnmp_session`) with 24-hour default validity, while also supporting `Authorization: Bearer <token>` headers for automated API clients and scripts.
  - **Cryptographic Signing Key**: Auth secret key is automatically generated and securely stored in bbolt (`authSecret` key in `users` bucket) across server restarts.
  - **Password Security**: Stored using industry-standard `bcrypt` hashing (`golang.org/x/crypto/bcrypt`). Password hashes are stripped before serialization in user list and profile APIs via `ToPublic()` model mapping.
  - **API Protection & Middleware**: All `/api/*` endpoints require valid JWT authentication, with explicit exemptions for `/api/login`, `/api/logout`, `/api/health`, and `/api/notify/oauth2/callback`.
* **Multi-User Account Lifecycle & RBAC (Role-Based Access Control)**:
  - **Initial Seeding**: Automatically seeds the default administrator account (`twsnmp:twsnmp`, role `admin`) on first initialization if the user bucket is empty or missing admin.
  - **Role Definitions & Enforcement**:
    1. **`admin` (Administrator / 管理者)**: Full administrative authority across all subsystems. Can add, edit, and delete user accounts, assign roles, modify system daemon/receiver configurations, manage CA/PKI certificates, and perform destructive resets on logs/reports.
    2. **`user` (Operator / 一般運用者)**: Daily operational authority. Can discover devices, create/modify/delete nodes, lines, networks, pollings, and draw items, execute diagnostic tools (Ping, MIB browser, gNMI, WOL, AI assist), and update their own display name / password. Cannot manage other users or alter user roles (`403 Forbidden`).
    3. **`readonly` (Read-Only / 閲覧者)**: Monitoring & auditing authority. Has full read access to topology maps, device details, real-time logs, telemetry charts, and analytics reports. All state-mutating requests (`POST`, `PUT`, `DELETE`, `PATCH` on nodes, pollings, configs, logs, etc.) are strictly rejected at the middleware level with `403 Forbidden` (non-mutating diagnostic queries such as ping/AI ask remain accessible).
  - **Deletion & Demotion Protection**: Built-in safeguards prevent deleting the sole remaining user or deleting/demoting the last active administrator account.
  - **Endpoints**:
    - `POST /api/login`: Authenticate with username and password, setting session cookie and returning JWT + user profile.
    - `POST /api/logout`: Invalidate session by clearing the session cookie.
    - `GET /api/me`: Retrieve current authenticated user profile.
    - `GET /api/users`: List registered user accounts (admin receives all users, non-admin receives only own profile).
    - `POST /api/users`: Create a new user account (admin only, `403 Forbidden` otherwise).
    - `PUT /api/users/:user`: Update display name, role, or reset password (admin or self for name/password; role modification requires admin).
    - `DELETE /api/users/:user`: Delete a user account (admin only, `403 Forbidden` otherwise).
* **Login View & Animated Welcome Screen (`LoginView.svelte`)**:
  - Unauthenticated visitors are immediately presented with the full-page welcome login view.
  - **Animated Mascot**: Features the iconic TWSNMP mascot cat (`logo.png`) rendered with keyframe entrance bounce/float animation and subtle glowing aura, faithfully evolving the welcome experience from TWSNMP FC / FK.
  - **Credentials Form**: Sleek glassmorphic card with username and password inputs, password visibility toggle, animated loading spinner, and clear error alerts.
  - **Theme & Language Accessibility**: Instant access to theme switcher (Dark/Light) and language toggle (JA/EN) on the login screen.
* **User Management UI (`ConfigModal.svelte`)**:
  - Integrated **ユーザー管理 / User Management** tab in the System Configuration modal.
  - Searchable user table with username, display name, role badges, creation dates, and action controls.
  - Modal dialog for adding new accounts and editing existing profiles / resetting passwords.
* **URL Parameter Auto-Login & Security Cleanup (`twsnmpmw` Integration)**:
  - Supports automatic login via URL query parameters: token-based authentication (`token=<JWT>`) or credentials (`user=<UserID>&password=<Password>`).
  - Supports initial target view selection via `view` parameter (`map`, `location`, `list`, `logs`, `otel`, `mqtt`, `reports`, `system`, `pki`).
  - Automatically strips and sanitizes authentication parameters (`UserID`, `Password`, `user`, `password`, `token`) from browser history using `window.history.replaceState` upon evaluation to protect credentials from leaking or residing in browser history.
  - Seamlessly integrates with multi-window managers and portals such as `twsnmpmw`.

---

### 4.12 Legacy DataStore Migration (TWSNMP FC -> TWSNMP NEO)

* **CLI Migration Engine (`-import-fc`)**:
  - Automatically migrates, transforms, and compacts legacy TWSNMP FC data stores into clean TWSNMP NEO data stores.
  - **Flags**:
    - `-import-fc <path>`: Source path pointing to legacy TWSNMP FC data directory or `twsnmpfc.db`.
    - `-datadir <path>`: Target destination path for TWSNMP NEO data directory (default: `./data`).
    - `-import-events`: Import historical event logs (default: `true`).
    - `-force`: Force overwrite if destination `twsnmpneo.db` already exists.
    - `-run-after-import`: Automatically launch TWSNMP NEO server upon migration completion.
* **Database Compaction & Extraction**:
  - Rather than copying swollen bbolt files, extracts only valid entities (`config`, `nodes`, `lines`, `networks`, `items`, `pollings`, `users`, `eventlog`) and constructs a fresh, optimized `twsnmpneo.db`.
  - Automatically converts `LogFormat` to `"parquet"` in map configuration.
  - Computes and displays DB size reduction statistics upon completion.
* **Asset Copying**:
  - Automatically copies custom node/map images (`icons/` / `images/` -> `images/`).
  - Automatically copies GeoIP databases (`geoip.mmdb`).
  - Automatically copies user-defined MIBs (`mib.txt`, `extmibs/`).
  - Automatically copies custom scripts (`cmd/`) preserving executable permissions (`0755`).
  - Automatically copies TLS certificates and private keys (`cert.pem`, `key.pem`) preserving secure permissions (`0600` for key).
  - Omits built-in / deprecated files (`yasumi.txt`, `services.txt`, `mac-vendors-export.csv`, `tlsparams.csv`, `polling.json`, `mail_*.html`).

---

### 4.13 Self-Update & CLI Rollback Mechanism

* **Architecture & Downtime Minimization**:
  - Automatically checks GitHub Releases API (`https://api.github.com/repos/twsnmp/twsnmpneo/releases/latest`) using semver version comparisons.
  - **Rate Limit Protection & Conditional Requests (ETag)**:
    - Maintains in-memory cache with 1-hour TTL to prevent redundant requests across multiple users.
    - Sends HTTP `If-None-Match` header with previously cached `ETag`. When unchanged, GitHub responds with `304 Not Modified`, which **does not consume any GitHub API hourly rate-limit quota**.
    - If `403 Rate Limit Exceeded` is encountered, automatically falls back to cached release metadata with friendly log warnings and user notification rather than breaking system operations.
    - Supports optional `GITHUB_TOKEN` environment variable to expand limits from 60 to 5,000 req/hr.
  - Background asset download (`.tar.gz` for Linux/macOS, `.zip` for Windows) and executable extraction while the server continues serving network traffic and Web users (zero downtime during download).
  - Seamless in-place replacement:
    - **Unix / macOS**: Stages new binary into identical filesystem directory and executes atomic file replacement (`os.Rename`), preserving current binary as `.bak`.
    - **Windows**: Renames running `.exe` to `.old` / `.bak` to bypass Windows in-use file lock, staging and copying the new binary into place.
  - **Sub-Second Restart Flow (No Socket Passing Required)**:
    - **Standalone / Console**: Spawns the updated binary as a detached child process with inherited `os.Args` flags, environment variables, and working directory, followed by immediate process termination (`os.Exit(0)`).
    - **Windows Service Integration**: When running under Windows Service Control Manager (`svc.IsWindowsService()`), does not spawn direct orphaned child processes. Instead, schedules an independent delayed SCM restart helper command (`timeout /t 3 & sc start twsnmpneo`) detached in the background, and exits gracefully (`svc.Stopped`), allowing SCM to restart the updated binary as a legitimate Windows service without port/DB contention.
    - Minimizes operational port rebinding downtime to ~1-3 seconds without introducing high-complexity socket descriptor inheritance.
* **Docker / Container Environment Awareness**:
  - Automatically inspects container marker files (`/.dockerenv`, `/run/.containerenv`) and cgroup descriptors.
  - Disables in-place file replacement inside containerized environments to prevent image drift.
  - Displays a dedicated container upgrade panel in the UI with one-click copyable Docker commands (`docker compose pull && docker compose up -d`).
* **Web UI & Role Permissions**:
  - **Navigation Badge**: Displays real-time pulsing notification dot on the `System` navigation icon when a newer release is published.
  - **System View Integration**: Summary card badge indicating the new version number, with a dedicated "アップデートを確認 / Check for Updates" action button.
  - **Update Modal (`SystemUpdateModal.svelte`)**: Interactive dialog presenting version diffs, release dates, Markdown release notes / changelogs, live multi-stage progress bar (Downloading -> Extracting -> Restarting), and automatic health-check polling with page reload upon server return.
  - **Authorization**: Update triggering (`POST /api/system/update/apply`) is strictly restricted to `admin` users; operators with `user` or `readonly` roles are rejected with `403 Forbidden`.
* **CLI Rollback Functionality (`-rollback`)**:
  - Provides a safe CLI mechanism to revert the executable when the server is stopped.
  - **Previous Backup Restoration**: Running `./twsnmpneo -rollback` (or `-rollback previous`) instantly restores the pre-update backup (`twsnmpneo.bak` or `twsnmpneo.exe.bak`) offline.
  - **Specific Version Rollback**: Running `./twsnmpneo -rollback <version>` (e.g. `./twsnmpneo -rollback v0.1.0`) downloads, extracts, and swaps the binary for the requested GitHub release tag.
  - Container guard: Informs users to change image tags directly when executed within Docker/Podman containers.

---

### 4.14 Service Integration & CLI Operations (Windows & Linux)

* **Windows Service Control Manager (SCM) Integration**:
  - Implements native Windows Service interface via `golang.org/x/sys/windows/svc` and `golang.org/x/sys/windows/svc/mgr`.
  - Service metadata:
    - Service Name: `twsnmpneo`
    - Display Name: `TWSNMP NEO Service`
    - Description: `TWSNMP NEO Network Management Service`
  - Automatic environment detection via `svc.IsWindowsService()`. When started by SCM, execution directory automatically switches to binary path to prevent `System32` working directory path resolution issues.
  - Full support for SCM state transitions (`StartPending`, `Running`, `StopPending`, `Stopped`) and graceful resource termination (`bbolt`, `parquet`, and active listeners).
* **Linux systemd Integration**:
  - Automatically generates, configures, and manages systemd service units (`/etc/systemd/system/twsnmpneo.service`).
  - Unit configuration:
    - `Type=simple` (processes `SIGTERM` gracefully via existing signal handlers)
    - `Restart=always` with `RestartSec=5s`
    - High-concurrency resource limits (`LimitNOFILE=65536`)
    - Automatically resolves relative paths (e.g. `-datadir`) and sets `WorkingDirectory`
  - Lifecycle management: Executes `systemctl` commands (`daemon-reload`, `enable`, `disable`, `start`, `stop`, `is-active`, `is-enabled`).
  - Permission and environment enforcement: Validates root/sudo privileges (`os.Geteuid() == 0`) and systemd availability before performing privileged operations.
* **CLI Management Commands (Cross-Platform Unified)**:
  - `twsnmpneo service install [options]`: Registers binary as Windows service (SCM) or Linux service (systemd). Forwarded server configuration arguments (e.g. `-datadir`, `-port`, `-tls`) are persisted into service configuration with relative paths automatically expanded to absolute paths.
  - `twsnmpneo service install -auto`: Sets startup type to `Automatic` (SCM) or enables autostart via `systemctl enable` (systemd).
  - `twsnmpneo service install -delayed`: Sets startup type to `Automatic (Delayed Start)` (SCM) or enables autostart (systemd).
  - `twsnmpneo service remove` / `uninstall`: Safely stops service if running, disables autostart, and unregisters/deletes unit.
  - `twsnmpneo service start`: Starts registered service via SCM / systemctl.
  - `twsnmpneo service stop`: Stops running service via SCM / systemctl.
  - `twsnmpneo service status`: Queries and reports live service status (`Running (Automatic)`, `Stopped (Manual)`, `Not Installed`, etc.).
  - Flag compatibility: Supports `-service <install|remove|start|stop|status>`, `-service-auto`, and `-service-delayed`.
* **Platform Separation**:
  - Partitioned using `//go:build windows`, `//go:build linux`, and `//go:build !windows && !linux` build tags. Platforms without native background service support (macOS / containers) return explanatory error messages without impacting builds or tests.

### 4.15 Public Dashboard & Embed System

Consolidating and extending the public dashboard capabilities ported from **TWSNMP FC**:
* **Secure Token-Based Public Access**:
  - Serves read-only dashboard directly at `/dashboard/:key` without requiring authentication.
  - Automatically sanitizes sensitive data (node IP addresses, MAC addresses, SNMP credentials, LLM API keys) before sending responses.
  - Public REST APIs:
    - `GET /public/api/dashboard/:key`: Returns full dashboard data including items, summary KPIs, sanitized map topologies, telemetry results, and historical time-series logs.
    - `GET /public/api/dashboard/:key/image/:name`: Delivers background images and custom icons safely.
    - `GET /public/api/map/:key`: Full backward-compatibility endpoint with TWSNMP FC.
* **Multiple Item Registration (Map & Pollings)**:
  - Users can register multiple public items (Topology Map or specific Node Pollings) with custom display titles.
  - Tabbed switcher allows smooth switching between map canvas and individual polling analytics.
* **twFathom-Style Dashboard Design**:
  - **Top KPI Cards**: Balanced 5-level severity breakdown pills (high, low, warn, repair, normal) in equal-width grids for enhanced readability. Real-time overview of node status, polling status, 24-hour log volume, and AI anomaly detection.
  - **Bilingual Internationalization (i18n)**: Instant JA/EN locale toggle button in the header with persistent preferences, localizing all metrics, status labels, chart tooltips, and alert overlays.
  - **Time-Series Charting**: Area gradient line charts powered by ECharts with data zoom and hover tooltips for selected pollings.
  - **Drama Alert Overlay (Per-Item Configurable)**:
    - Fullscreen TV-drama-style hazard alert overlay with top/bottom hazard stripes, pulsing red gradient background, detailed incident telemetry (node, polling, value, timestamp, count), and DISMISS acknowledgment button.
    - Each registered item independently configures its alert trigger:
      - Topology Map: triggers when nodes reach or exceed specified severity level (`warn` or `high`).
      - Polling: triggers when the specific polling detects failure (`warn`/`high`).
    - Web Audio API synthesizer for audible emergency beeps (default OFF, configurable per item, automatic timeout).
* **External Embedding (iframe)**:
  - Strips `X-Frame-Options` and enforces `Content-Security-Policy: frame-ancestors *` on public routes to allow embedding across external wikis, portals, and intranets.
  - Compact mode via `?embed=true` query parameter for seamless embedding without redundant headers.
  - One-click copy for iframe HTML tags in System Configuration.

---

### 4.16 High Availability (Active-Standby Redundancy)

Cross-platform, autonomous Active-Standby High Availability (`backend/internal/ha`) supporting Windows, macOS, Linux, Docker, and cloud deployments, with seamless external Load Balancer and Keepalived (VRRP) integration:

* **Autonomous Failover & External Health-Check Integration**:
  - **OS-Independent Peer Coordination**: Active and Standby `twsnmpneo` instances directly exchange signed heartbeats and replicate state without requiring OS-specific cluster managers.
  - **Zero-Auth LB / VIP Health Check (`GET /api/health?ha=active`)**: Returns `200 OK` when operating as `active` (or when HA is disabled in `standalone` mode) and `503 Service Unavailable` when operating as `standby` (`GET /api/health` without `ha=active` continues to return `200 OK` with `"role"` metadata for liveness monitoring). Cloud Load Balancers (ALB/NLB), HAProxy, Nginx, and Keepalived switch traffic or Virtual IPs automatically by polling this read-only endpoint without storing or transmitting promotion credentials.
* **Local Node Configuration & Cryptographic Peer Security**:
  - **Isolated Local Config (`<datadir>/ha.json`, `0600`)**: Node-specific HA settings (`enable`, `node_id`, `priority` [`primary` / `secondary`], `peer_url`, `secret`, `witness_ips`, `heartbeat_sec`, `fail_threshold`, `sync_interval_sec`, `sync_parquet`, `standby_receiver`, `insecure_skip_verify`) are stored outside `twsnmpneo.db` so database replication never overwrites local node identity or peer URLs.
  - **Dual Configuration Pathways**: Configurable via Web UI (`ConfigModal.svelte`, `admin` role, including one-click 256-bit secret generation and clipboard copy) and CLI flags / environment variables (`-ha-enable` / `TWSNMP_HA_ENABLE`, `-ha-priority`, `-ha-peer`, `-ha-secret`, `-ha-witness`, `-ha-sync-interval`, `-ha-sync-parquet`, `-ha-standby-receiver`).
  - **Replay-Resistant HMAC-SHA256 Peer Authentication & IP Restriction**: All peer endpoints (`/api/ha/peer/*`) authenticate requests using `X-HA-Timestamp` (±60s clock-skew check), `X-HA-Nonce` (replay cache rejection), and `X-HA-Signature` (`HMAC-SHA256(secret, method + path + timestamp + nonce + bodySHA256)`), combined with peer IP/host source verification. Raw shared secrets are never transmitted over the wire.
* **Split-Brain Prevention, Non-Preemptive Recovery & Planned Switchover**:
  - **Witness Reachability Guard**: Upon consecutive peer heartbeat failures (`fail_threshold`, default: 3 × 5s = 15s), Standby verifies reachability (ICMP/TCP) to at least one configured `witness_ips` target (or up to 3 registered monitored nodes if `witness_ips` is empty) before promoting to `active`, preventing self-promotion when the Standby host itself is network-isolated.
  - **Deterministic Dual-Active Resolution**: If both nodes ever report `active` after a network partition heals, the loser automatically demotes to `standby` using monotonic `epoch` comparison (`higher epoch` > `priority: primary > secondary` > `lexicographical node_id`).
  - **Non-Preemptive Failback (`nopreempt`)**: A recovering former Active node detects an already-running Active peer at startup and joins automatically as `standby`, syncing the latest data before resuming standby duty.
  - **Planned Switchover (`POST /api/ha/switchover`)**: Admin-triggered zero-data-loss role swap that flushes Active's `bbolt` and Parquet buffers, triggers a final Standby pull sync, demotes the current Active, and promotes Standby with an incremented `epoch`.
* **Data Synchronization, Duplicate-Alert Prevention & Standby Subsystem Control**:
  - **Replication Scope**: Standby periodically pulls transaction-safe `twsnmpneo.db` snapshots (`tx.CopyFile`), auxiliary assets (`images/`, `extmibs/`, `geoip.mmdb`), and incremental flushed `logs/*.parquet` chunks (`sync_parquet: true` by default; toggleable for low-bandwidth WAN links). Multi-GB/OS-specific local LLM files (`models/`, `lib/`) are excluded.
  - **Notification Deduplication (`lastNotifyTime`)**: Persists the last notified event-log timestamp in `bbolt` (`config` bucket) so restarts and Standby-to-Active failovers never re-dispatch historical alerts from the preceding hour.
  - **Standby Subsystem & Receiver Gating**: While in `standby`, active polling (`polling.Manager`), alert/report dispatch (`notify`), background network port polling (`topology`), AI anomaly jobs, and mutating Web/REST API requests (`409 Conflict`, except admin HA config/switchover and auth endpoints) are paused. Protocol receivers pause persistence to prevent duplicate logs in Dual-Send topologies, supporting either `silent_drop` (default: sockets remain open and drop packets silently to avoid ICMP Port Unreachable) or `close` (listeners stopped for TCP-port-probing load balancers).
  - **Mutual HA Health Monitoring & Alerts**: Active continuously monitors Standby heartbeat and sync freshness, recording `EventLog` (`Type: "ha"`, `Level: "warn"` on Standby timeout/lag and `Level: "repair"` on recovery) as well as failover/switchover events so existing notification channels immediately alert operators of redundancy degradation.
* **UI Indicators & Deployment Templates**:
  - Top header displays a prominent `STANDBY (Read-Only)` status badge with sync age when viewing a Standby node, and `SystemView.svelte` renders an HA status & switchover card when HA is enabled.
  - Reference deployment templates under `deploy/ha/` provide turnkey Docker Compose + HAProxy failover, Nginx LB, and Linux Keepalived (VRRP) configurations.


---

### 4.17 Built-in Web Application Firewall (Coraza WAF)

Pure-Go embedded WAF (`backend/internal/waf`) protecting the main Echo Web/API server (`backend/internal/api/server.go`) using **OWASP Coraza v3** and embedded **OWASP Core Rule Set (CRS) v4**:

* **3-Mode Operation & Zero-Overhead Default**:
  - Supports `off` (default — Coraza engine is not compiled, zero startup/memory overhead), `detection` (`SecRuleEngine DetectionOnly`), and `on` (`SecRuleEngine On`).
  - Configurable via admin-only Web UI (`ConfigTabWaf.svelte` in `ConfigModal.svelte`), REST API (`GET/POST /api/waf/config`, `POST /api/waf/stats/reset`, `GET /api/waf/status`), and CLI flags / environment variables (`-waf-mode` / `TWSNMP_WAF_MODE`, `-waf-trusted-proxies` / `TWSNMP_WAF_TRUSTED_PROXIES`).
  - Configuration (`WAFConfEnt`) is stored separately from `MapConfEnt` in bbolt (`config/wafConf`) so only `admin` users can modify WAF rules, while still participating in HA database replication and automatic reload upon Standby promotion.
* **Safe Stream Handling & False-Positive Mitigation**:
  - Preserves `req.Body` via `io.MultiReader` after bounded inspection (`MaxRequestBodyKB`) so downstream JSON/multipart handlers never encounter premature EOF.
  - Fast-path bypasses static SPA assets, WebSockets, ACME HTTP-01 challenges, and HMAC-authenticated HA replication (`/api/ha/peer/*`). Dedicated PKI (`pki/httpsvr.go`) and OTel listeners are outside WAF scope.
  - `ApplyTWSNMPPreset` (default `true`) skips request-body inspection on **verified authenticated** operational routes (`/api/ai/`, `/api/pollings`, `/api/logs/`, `/api/otel/`, `/api/tools/`, `/api/mib/`, `/api/conf/`, `/api/system/backup`, `/api/import/`, `/api/mcp`, and `multipart/form-data`) and disables CRS rule `920350` (numeric IP Host header) without weakening unauthenticated endpoints.
* **Anti-Spoofing & Parquet Log Analytics (`LogView.svelte` / `WafReportModal.svelte`)**:
  - `TrustedProxies` CIDR list controls whether `X-Forwarded-For` / `X-Real-IP` headers are honored for `clientIP` extraction and `AllowedIPs` bypass; when empty, `RemoteAddr` is always used.
  - Summarizes matched rules into at most 1 event per request in an in-memory 50-entry ring buffer, resolves GeoIP location (`src_loc` via `datastore.GetLoc`) for `clientIP` on new events, and persists logs to **Apache Parquet** (`type: "waf"`, `<datadir>/logs/waf/*.parquet`) instead of `EventLog` (bbolt), integrated into the unified log viewer (`LogView.svelte`), filter modal (`LogFilterModal.svelte`), and analytics report modal (`WafReportModal.svelte`, including country-level GeoIP aggregation and a dedicated MapLibre GeoIP map tab).
  - Integrated with `WAFPoller` (`type: "waf"`, `stats` and `log` modes) and bilingual polling templates so WAF detections, blocks, and engine active status can trigger alerts, notifications, and AI anomaly detection.

---

## 5. Testing & Quality Policy

* **Coverage Requirement**: Maintain at least 80% statement and branch coverage across all Go backend packages (`internal/polling`, `internal/datastore`, `internal/importer`, `internal/receiver`, `internal/api`, `internal/report`, `internal/pki`, `internal/discover`, `internal/ha`).
* **Test Isolation**: Abstract network protocols, external agents, and LLM APIs behind mockable interfaces.
* **Race Detection**: All automated tests must pass cleanly with `go test -race ./...`.
* **Frontend Verification**: TypeScript strict mode, lint checks, and successful production asset bundle compilation.
* **End-to-End Verification (Playwright)**: Automated E2E test suite under `e2e/` (`auth-rbac`, `views-smoke`, `map-canvas`, `public-dashboard`, `i18n-theme`) running against an isolated `twsnmpneo` instance with seeded data, plus automated bilingual documentation screenshot capture (`e2e/scripts/capture-docs.ts`).

---

## 6. Implementation Roadmap & Milestones

The project will proceed through the following phased milestones:

```mermaid
flowchart TD
    M1["Milestone 1: SPEC.md SSOT Finalization (Current)"] --> M2["Milestone 2: Frontend Architecture & Layout Navigation"]
    M2 --> M3["Milestone 3: 1:1 Port of map.ts & vpanel.ts & Element Editors"]
    M3 --> M4["Milestone 4: Node Detail Modals, Polling Management & Tools (MIB/Ping/gNMI)"]
    M4 --> M5["Milestone 5: Dedicated Log Viewers & Receivers (sFlow, ARPWatch, OTel, MQTT)"]
    M5 --> M6["Milestone 6: Analytics & Reporting Suites (Device, IPAM, Flow, Windows, Sensors, Certs)"]
    M6 --> M7["Milestone 7: System Config, Notification Engine, AI/MCP Deepening & Packaging"]
```

1. **Milestone 1: SPEC.md SSOT Finalization** (Completed in this step)
   - Update `SPEC.md` to comprehensively document all UI views, map mechanics, 3D panel, element editors, diagnostic tools, and reporting suites ported from TWSNMP FC and FK.
2. **Milestone 2: Frontend Navigation & Layout Foundation**
   - Replace the single-page dashboard with a top navbar / routing layout supporting all views (Map, Location, Node, Polling, Discover, Log, Report, Tool, Config, System).
   - Set up internationalization (`svelte-i18n`) and dark/light theme management.
3. **Milestone 3: 1:1 Port of `map.ts`, `vpanel.ts`, and Element Dialogs**
   - Port `map.ts` (nodes, networks, lines, all 11 draw items, animations, sound alerts).
   - Port `vpanel.ts` (3D WEBGL hardware rack rendering).
   - Port editors: `NodeDialog`, `NetworkDialog`, `DrawItemDialog`, `LineDialog`.
4. **Milestone 4: Node Detail, Polling Management & Operational Tools**
   - Implement `NodeDetailModal` (Virtual Panel, Ports, Host Resource, RMON, Polling, Logs, Diagnose) with embedded Diagnostic Tools (Ping, MIB Browser, gNMI, WOL).
   - Implement `PollingDialog` and time-series telemetry charts.
   - Implement Diagnostic Dialogs (`PingDialog`, `MIBBrowserDialog`, `GNMIToolDialog`) accessible from Map context menu & NodeDetailModal.
   - Implement `DiscoverView` (Ping/SNMP sweep engine).
5. **Milestone 5: Dedicated Log Viewers & Protocol Receivers**
   - Implement dedicated views for EventLog, Syslog, SNMP TRAP, NetFlow, sFlow, ARP, OTel.
   - Implement sFlow v5 receiver and ARP Watch engine in backend.
   - Implement `LogAIDialog` for intelligent root-cause analysis.
6. **Milestone 6: Analytics & Reporting Suites**
   - Implement reporting views: Device inventory (OUI), IPAM, Server/Flow analysis, Fumble flows, Windows Event analytics, Environmental/Power sensors, TLS Certificate monitor, and AI anomaly list.
   - Backend aggregation pipelines for periodic reporting.
7. **Milestone 7: Configuration, Notification Engine, AI/MCP Deepening & Final Verification**
   - Implement `ConfigModal` (Map, Notify, AI, Icons, MIBs, Grok, Store).
   - Implement full notification dispatchers (Email, Webhook, and Command Execution).
   - Expand built-in MCP server tools and AI chat capabilities.
   - Execute full test suites (`go test -race -cover ./...`), verify frontend build, and build self-contained Go binary.
