---
title: Getting Started with TWSNMP NEO
layout: default
---

[日本語マニュアルはこちら (Japanese)](./index_ja.html) | [High Availability (HA)](./ha.html) | [Built-in WAF](./waf.html) | [MCP Server](./mcp.html) | [AI Prompts](./prompt.html)

# Getting Started with TWSNMP NEO
Next-Generation Container-Native & Web-Based Network Management System

![](./images/appicon.png){: width="200"}

---

## 1. Introduction

**TWSNMP NEO** represents the next generation of the renowned **TWSNMP** network management system series.
It consolidates the container portability of **TWSNMP FC** and the advanced visual and AI capabilities of **TWSNMP FK**, built from the ground up on modern web architecture (Go 1.27+, Svelte 5 with Runes, and TypeScript).

![](./images/en/readme_hero_banner.png)

### Core Highlights
- **Zero-Install Web Experience**: Full management capabilities accessible from any modern desktop or mobile browser.
- **p5.js, Real-Device Panels & 3D WebGL Canvas**: Hardware-accurate switching hub panels with real-time port LEDs, **Real-Device Panel display mode** (35+ built-in vendor models across 12 vendors with SNMP auto-matching and custom chassis calibration), and full 3D interactive hardware panels (`vpanel`).
- **Network Architecture Diagram (`nwdiag`) & PlantUML Export**: Dedicated `nwdiag`-style network diagram report (interactive SVG with subnet bus bars, VLAN grouping, multi-homed gateway bridges, leaf range collapsing, SVG/PNG export) and PlantUML `nwdiag` export.
- **GIS Geographic Map (MapLibre)**: Plot network nodes across geographic tile layers (OpenStreetMap, GSI, CARTO, etc.) with real-time health status coloring and interactive positioning.
- **Public Dashboard & Embed System**: Token-authenticated public view (`/dashboard/:key`) featuring multiple item rotations, twFathom-style KPI cards, TV drama alert overlay with audio hazard alarm, and iframe embedding.
- **TWAgent & AI Security Telemetry (`twagentneo`)**: Zero-config cross-platform agent ingestion, live host telemetry, Sigma rule detection with local LLM verification, File Integrity Monitoring (FIM), and CIS Benchmark Security Configuration Assessment (SCA).
- **Apache Parquet Columnar Storage & Fast Compaction**: Millions of Syslog, TRAP, NetFlow, and sFlow records stored with high compression ratios, in-memory caching, timestamp range filtering, and automated background file compaction.
- **Enterprise Database Backup & Disaster Recovery**: Transaction-safe live snapshots via `bbolt.Tx.CopyFile`, automated recurring schedules, generation rotation, web-based archive management, and offline CLI disaster recovery & compaction.
- **Native AI & Built-in MCP Server (48 Tools)**: Integrated multi-LLM client (`tensai`) and Model Context Protocol (MCP) server for instant root cause diagnosis, topology/polling automation, NetJSON topology, snapshot diffing, multi-layer candidate discovery & link approval, NetFlow & AI anomaly inspection, polling correlation analysis, OTel APM metrics/traces inspection, and natural language polling creation.
- **Self-Contained Private PKI & SSH Operations**: Issue, renew, and automate TLS certificates via ACME and SCEP directly within your network manager, deploy certificates via SSH, and execute concurrent SSH batch commands/configuration backups with shared credentials.
- **NetJSON, Managed IPAM & RADIUS**: Standard NetJSON (`NetworkGraph` / `DeviceMonitoring`) interoperability, hierarchical IPv4/IPv6 IPAM with auto-allocation, active RADIUS / 802.1X polling, node groups, and maintenance windows.
- **Active-Standby High Availability (HA)**: Built-in cross-platform Active/Standby redundancy with autonomous failover, Witness split-brain guard, HMAC-authenticated data replication, and planned switchover ([High Availability Guide](./ha.html)).
- **Built-in Coraza WAF**: Pure-Go OWASP Coraza v3 + CRS v4 embedded Web Application Firewall with Parquet log analytics, one-click rule tuning, and `waf` polling ([Built-in WAF Guide](./waf.html)).

---

## 2. Installation & Startup

TWSNMP NEO runs either as a Docker container or as a standalone lightweight executable binary.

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

After startup, open your browser and go to `http://<host-ip>:8080`.

### Running with Docker Compose

Create a `docker-compose.yml` file:

```yaml
services:
  twsnmpneo:
    image: ghcr.io/twsnmp/twsnmpneo:latest
    container_name: twsnmpneo
    restart: always
    ports:
      - "8080:8080"       # Web UI & REST / MCP API
      - "514:514/udp"     # Syslog UDP
      - "162:162/udp"     # SNMP TRAP UDP
      - "2055:2055/udp"   # NetFlow / IPFIX
      - "6343:6343/udp"   # sFlow
    volumes:
      - ./data:/data
```

Launch with:

```bash
docker compose up -d
```

### Homebrew (macOS / Linux)

```bash
brew install twsnmp/tap/twsnmpneo
twsnmpneo -datastore ./data -port 8080
```

> **Note (macOS):** On macOS Sequoia and later, Local Network Privacy restricts non-bundled CLI binaries from reading the ARP table. Run with `sudo` (`sudo twsnmpneo -datastore ./data -port 8080`) when using **ARP Watch** or privileged ports (Syslog `514`, SNMP TRAP `162`).

### Windows (Standalone & Background Service)

Download `twsnmpneo_windows_amd64.zip` from [GitHub Releases](https://github.com/twsnmp/twsnmpneo/releases) and register as a native Windows service:

```powershell
# Register as service (Automatic start on boot)
.\twsnmpneo.exe service install -service-auto -datastore C:\twsnmpneo\data -port 8080

# Start service
.\twsnmpneo.exe service start
```

### Linux (curl Installer & systemd Service)

```bash
# One-liner curl install
curl -sS https://raw.githubusercontent.com/twsnmp/twsnmpneo/main/install/install.sh | sh

# Grant network capabilities
sudo setcap 'cap_net_bind_service,cap_net_raw+ep' /usr/local/bin/twsnmpneo

# Run directly
twsnmpneo -datastore ./data -port 8080

# Or register as a Linux systemd background service
sudo twsnmpneo service install -auto -datastore /var/lib/twsnmpneo -port 8080
sudo twsnmpneo service start
```

### Smart Self-Updater

TWSNMP NEO detects its runtime environment (Docker, Homebrew, Standalone) and provides seamless self-updates:

```bash
# Check for updates
twsnmpneo update -check

# Update in-place and safely restart
twsnmpneo update -y
```

---

## 3. User Interface Overview

TWSNMP NEO is engineered as a responsive Single Page Application (SPA).

![](./images/en/map_overview.png)

- **Top Navigation Bar**:
  - Quick switching between **Map, Reports, PKI, Logs, and Settings**.
  - **Light / Dark Mode Toggle** with immediate theme adaptation.
  - **Global Severity Counters** (Critical, Warning, Low, Unknown).
- **Main Interactive Canvas**: Pan, zoom, drag-and-drop nodes, and multiselect.
- **Context Menus**: Right-click nodes, network switches, lines, or draw items. Menus follow a unified action system ("Info", "Edit", "Delete") and dynamically adapt options (such as showing "Wake On Lan" only when a valid MAC address is configured).

![](./images/en/map_context_menu.png)

---

## 4. Map Screen

### Nodes and Networks (SW-HUB Port Panel)

- **Nodes**: Physical servers, routers, endpoints, and appliances with status glows (Green: Normal, Yellow: Warning, Red: Critical, Gray: Inactive).
- **Networks (SW-HUB Container & Real-Device Panel Mode)**: Visualizes physical switches either in classic grid mode (RJ45 port images, Link UP/DOWN status LEDs, port numbers, and auto-wrapping layout) or in **Real-Device Panel mode**, rendering realistic front chassis panels from a built-in catalog of 35+ models across 12 vendors (Cisco, Yamaha, Allied Telesis, Aruba, Buffalo, Fortinet, Juniper, MikroTik, NEC, TP-Link, Ubiquiti, Arista) with SNMP `sysObjectID` auto-matching, live port LEDs, and custom model calibration. For **unmanaged networks** (switches without SNMP/IP), each port automatically inherits the operational state of its connected peer (bound polling/node state, `up` between unmanaged hubs, or `unknown` when unconnected), matching TWSNMP FC/FK behavior.

![](./images/en/map_network_ports.png)

![](./images/en/map_device_panel.png)

Right-clicking any network (SW-HUB) container opens a dedicated context menu providing direct access to information inspection, PING, MIB browser, neighbor topology finder, container property edits, and batch port-line editing. Double-clicking a network (or selecting Info) opens the **Network Report Modal** with left-sidebar tabs for **Overview**, **Panel** (interactive VPanel with live port metrics), and **FDB** (MAC forwarding topology graph, searchable table, and AI explanation). The **Network Lines** dialog also supports search, sorting, and compact icon-only actions:

![](./images/en/network_context_menu.png)

![](./images/en/network_report.png)

![](./images/en/network_report_fdb.png)

Switching hubs and networks can also be managed via the dedicated inventory list:

![](./images/en/network_list.png)

### Connection Lines & Packet Flow Animation

Shift+click any two endpoints (nodes or networks in any combination) to open `LineDialog` and add a new line, supporting multiple parallel lines between nodes as well as multiple port connections between a network and a node. Clicking directly on a network port pre-selects that port and indicates ports that are already in use. Existing lines can be edited or disconnected via the line right-click context menu, double-clicking a line, the Network Lines dialog, or the Lines inventory table. The Info Polling selector in `LineDialog` supports sorting and incremental search, and when bound to traffic polling metrics, line widths dynamically scale with bandwidth utilization while packet flow dots animate in real time.

![](./images/en/line_dialog.png)

Lines can also be audited and managed in the Lines inventory table (Source, Destination, Width, Info/Port discovery reason, and Connection Health):

![](./images/en/line_list.png)

### Draw Items (11 Types)

Enrich your topology map with functional and aesthetic widgets:

![](./images/en/map_drawitems.png)

1. **Rectangles / Ellipses**: Zone grouping and network perimeter boundaries
2. **Text / Labels**: Custom headers and descriptions
3. **Static Images**: Floor blueprints, office maps, or rack layouts
4. **Classic Gauge**: Analog dial needle meters
5. **Radial Gauge**: Donut charts for CPU / memory utilization
6. **Bar Gauge**: Horizontal resource meters (storage, bandwidth)
7. **Sparkline**: Time-series micro-charts
8. **Real-Time KPI Cards**: High-impact numeric metric displays with color thresholding

All configured draw items can also be audited and managed in the Draw Items inventory list:

![](./images/en/drawitem_list.png)

### 3D Virtual Hardware Panel (vpanel)

Right-click any switch node and select **Virtual Panel** to launch the 3D WebGL hardware representation.

![](./images/en/map_vpanel_3d.png)

- Full 3D orbital rotation and zoom (Orbit Controls).
- High-resolution RJ45 port textures with active Link UP/DOWN green LEDs, 1Gbps+ speed amber LEDs, and Power LEDs.

### Map Canvas Menu & Automatic Layout

Right-clicking the empty map background opens the canvas context menu:
- **Instant Element Creation**: Quickly add nodes, networks, draw items, and lines directly to the canvas.
- **Bulk Recheck & Auto-Discovery**: Immediate polling recheck and discovery sweeps.
- **Automatic Layout**: Reorganize cluttered node topologies with crossing-minimized algorithm-driven layouts (Hierarchical, Multi-Tier, Clustered, VLAN Cluster, Categorized, Grid Alignment).

![](./images/en/map_auto_layout_menu.png)

### Map Settings & Background Images

Configure global map appearance and underlying canvas properties:
- **Map Name & Canvas Size**: Auto-scaling or fixed virtual dimensions.
- **Node Icon Size**: 1 (Tiny) to 5 (Huge) slider adjustment.
- **Background Image**: Overlay network topologies onto architectural blueprints or regional maps with custom coordinate offsets and dimensions.
- **Import Map Data**: Restore or import layouts exported from TWSNMP FC, FK, NEO, or standard **NetJSON (`NetworkGraph`)** format.
- **NetJSON / PlantUML Export & Topology Snapshots**: Download the current topology in NetJSON format (`GET /api/topology?format=netjson`) or PlantUML `nwdiag` format, ingest NetJSON pushes (`POST /api/topology/receive`), save topology snapshots, and compare structural/state differences (`Diff`).
- **Admin-Only Bulk Clear (Danger Zone)**: Administrators can clear all map elements (nodes, networks, draw items, lines, pollings, and optionally polling logs) with live element counts and strict confirmation (`CLEAR MAP` phrase + acknowledgment checkbox).

![](./images/en/settings_map.png)

### GIS Location Map (MapLibre)

Powered by MapLibre GL, the GIS Location view visualizes node physical distribution across real-world geographic map layers based on each node's latitude and longitude (`Loc` property). Ideal for wide-area networks (WAN) and multi-site campus infrastructure monitoring.

![](./images/en/location_map.png)

- **Comprehensive Map Style Presets**: Built-in map tile presets including Geospatial Information Authority of Japan (GSI Pale, Standard, Photo), OpenFreeMap (Dark / Positron), OSM Bright, MIERUNE Mono, OSM Standard, or custom tile JSON/URLs.
- **Intuitive Node Placement**: Place unmapped nodes directly from the top selector dropdown or right-click any blank map point to summon the node placement dialog. Easily reposition nodes using marker drag-and-drop with instant coordinate persistence.
- **Save Default View**: Save the current map center and zoom level as the default startup viewpoint with a single click.
- **Location Lock Toggle**: Toggle editing mode to lock markers and prevent accidental dragging during monitoring operations.
- **Real-Time State Indicators**: Node marker icons and labels dynamically reflect real-time operational health (Normal, Warning, High Error, Critical).
- **Topology Link Overlay**: Toggle `Show Links` to render `LineEnt` connections between geocoded nodes as state-colored GeoJSON lines on the GIS map.

![](./images/en/location_config.png)

---

## 5. Auto-Discovery & Topology Exploration

### IP Range & Seed-Based BFS Auto-Discovery

Scan subnets (e.g., `192.168.1.0/24`) using simultaneous ICMP Ping, SNMP walk, and ARP discovery, or run **Seed-Based Streaming BFS Discovery** with CIDR validation to traverse neighbors hop-by-hop automatically.

![](./images/en/discover_dialog.png)

During execution, real-time discovery progress (phase, hop count, limit indicators, and immediate stop) and categorized service detection counters (SNMP, Web, SSH, Mail, File, RDP, LDAP) are displayed:

![](./images/en/discover_running.png)

### Multi-Protocol Neighbor Topology Finder (Find Neighbor)

Inspects switch ARP caches, Bridge/Q-BRIDGE MIB FDB tables (including Cisco VLAN indexing and unmanaged switch virtualization), LLDP/CDP/STP neighbor tables, LAG (`dot3ad`/`ifStackTable`), IPv6 NDP, L3 routing (OSPF/BGP/ISIS/NextHop), **gNMI OpenConfig**, **read-only SSH CLI**, and passive telemetry (Flow/`twagentneo`/`twpcap`/OTel/Wi-Fi) to automatically identify and suggest multi-layer connections for both networks and regular nodes.
During discovery, progress streams in real time via **SSE** (`/api/topology/neighbors/:id/stream`) with per-protocol diagnostics. The widened dialog supports searching, sorting, layer filtering (`l2_physical`, `l3_logical`, `flow`, `otel`, `wireless`), and confidence filtering ("Strict only"), allowing you to review detection reasons, fused confidence scores, and evidence (`Strict` / `Speculative`) before approving lines to connect (unselected by default to prevent unintended connections):

- **Detection Reasons & Confidence**:
  - **`LLDP` / `CDP` / `STP` (Strict)**: Direct neighbor or spanning-tree port connections identified via LLDP, Cisco CDP, or STP.
  - **`FDB` (Strict) / `FDB (N)` (Speculative)**: Connections detected from the switch FDB (MAC address table). Ports with 2 or fewer learned MAC addresses are shown as `FDB` (Strict), while ports with 3 or more MAC addresses are shown as `FDB (N)` (Speculative, indicating multiple devices behind an uplink or hub).
  - **`ARP` (Strict) / `ARP (N)` (Speculative)**: Connections detected from the ARP table. Interfaces with 2 or fewer ARP entries are shown as `ARP` (Strict), while interfaces with 3 or more entries are shown as `ARP (N)` (Speculative).
  - **`Subnet` (Speculative)**: Connections inferred from nodes belonging to the same subnet when direct SNMP neighbor data is unavailable.

![](./images/en/find_neighbor_dialog.png)

---

## 6. Node & Polling Management

### Node List & Node Details

View and manage all monitored nodes, IP/MAC bindings, hardware vendors, and operational states in a real-time searchable inventory list:

![](./images/en/node_list.png)

Right-clicking any node and selecting "Info" opens the Node Details view, displaying system health metrics and an **inline list of all configured pollings**. Users can inspect polling trend charts, add new pollings directly from the Polling tab, jump into polling edits, or launch node editing via the dedicated top-level action button.

![](./images/en/node_detail.png)

Clicking the **AI Node Health Diagnosis** button triggers an LLM evaluation of node status, active polling warnings, and risk factors, rendering root cause explanations and recommended remediation actions in structured Markdown with bilingual (Japanese/English) toggling:

![](./images/en/node_health_ai.png)

### Unified Node & Network Property Editor (2-Column & Separated Protocol Auth)

Both the Node and Network configuration dialogs share a unified, expansive two-column layout with separated per-protocol credentials:
- **Left Column (Primary Information)**: Hostname, IP address, MAC address, address mode, icon selector (MDI or custom graphics) or Real-Device Panel model selector (for networks), node groups/tags (comma-separated), description, and auto-recheck option.
- **Right Column (Separated Protocols & Credentials)**: Dedicated configuration sections for **SNMP** (v1/v2c/v3 or `None`), **SSH** (with host public key verification TOFU / fixed key and shared credential profiles), **gNMI**, and multiple URL endpoints for web monitoring—preventing credential conflicts across protocols.

![](./images/en/node_dialog.png)

![](./images/en/network_dialog.png)

### Extensive Polling Protocols

- **PING**: ICMP, UDP, Smokeping, MTR
- **SNMP**: v1 / v2c / v3 Get, Walk, and Table extractions (including built-in Cisco Wi-Fi and 4G/5G cellular MIB templates)
- **HTTP / HTTPS**: Response codes, latency, body regex matching, SSL validity, dynamic JSON metrics (`metrics/json`)
- **AI / LLM Endpoint Monitoring (`http`)**: Health, latency (`rtt_ms`), and available model count (`models`) monitoring for OpenAI-compatible (`/v1/models`) and Ollama (`/api/tags`) endpoints with auto-bearer token extraction
- **OpenTelemetry APM (`otel`)**: OTel metrics aggregation (Gauge/Sum direct calculation, min/max/count/elapsed), distributed trace evaluation (error rate, P95 duration, HTTP 4xx/5xx and gRPC errors), and telemetry heartbeat loss detection
- **TCP / TLS**: Port reachability, handshake latency, certificate verification, and PQC (Post-Quantum Cryptography) readiness checks (`pqc` mode for hybrid/PQC key exchange and ML-DSA certificates)
- **RADIUS (`radius`)**: Active RADIUS authentication (`Access-Request`) / `Status-Server` probing and 802.1X accounting session monitoring
- **DNS / NTP**: Query resolution and time offset
- **gNMI**: gRPC telemetry streaming and config inspection
- **STUN**: Public IP monitoring and NAT type detection
- **MQTT**: IoT topic subscription and metric assertion
- **Env (`env`)**: Global environmental, disaster, and space weather open API monitoring (earthquakes, lightning, solar flares/Kp index, Open-Meteo weather)
- **Flapping Prevention (Tolerance Thresholds)**: Configurable `Fail tolerance (sec)` and `Repair tolerance (sec)` per polling to suppress transient spike alerts.
- **Bulk Polling Edit**: Select multiple pollings in the Polling List to batch-update severity level, log mode, and polling parameters at once.

![](./images/en/polling_list.png)

![](./images/en/polling_bulk_edit.png)

### Polling Detail & Time-Series Analysis

Clicking a polling's detail button from the Polling List, Node Details, or Polling Report opens the 9-tab landscape **Polling Detail Modal**:
- **Basic Info & Downtime/SLA**: Configuration summary, latest key/value results, SLA %, outage count, MTBF/MTTR, and downtime timeline.
- **Polling Logs & Time Series**: Stacked state histogram with interactive `dataZoom`, searchable log table, Raw vs. Hourly Stats charts, and linear regression forecasting.
- **Statistical & Spectral Analysis**: Histogram & descriptive statistics, Normal QQ Plot, 4-panel LOESS STL decomposition (Observed / Trend / Seasonal / Residual), `gonum` FFT frequency spectrum, AI Anomaly score timeline, and CSV / CSV (Data) export.

![](./images/en/polling_detail.png)

![](./images/en/polling_detail_stl_fft.png)

Global default polling parameters (interval, timeout, retry count, SNMP mode, community string) and **Maintenance Windows** (scheduled alert/action suppression by node or group) can be configured under System Configuration:

![](./images/en/settings_polling.png)

### AI Polling Setup Assistant

Describe monitoring requirements in natural language (e.g., *"Create a polling that alerts if CPU utilization exceeds 85%"*), and the AI automatically generates the appropriate OID, polling type, and threshold expression. *(Experimental feature under development)*

---

## 7. Diagnostic & Operational Tools

### Ping / Smokeping / MTR / 3D Analysis

- **Real-Time Ping**: Continuous ICMP/UDP ping with real-time response graphs, histogram distribution, and audio cues.
- **Smokeping**: Visualizes latency jitter, median RTT, and packet drop distributions.
- **MTR**: Per-hop traceroute latency statistics with a 1:1 chart/table split layout.
- **3D Analysis & AI**: Interactive 3D latency/TTL/hop visualization and AI diagnostic summaries.

![](./images/en/ping_tool.png)

![](./images/en/ping_smokeping.png)

![](./images/en/ping_mtr.png)

![](./images/en/ping_3d.png)

### MIB Browser & MIB Tree Explorer

Browse standard RFC MIBs and vendor private MIB trees. Perform Get / GetNext / Walk / Table operations, sort table columns, and export data directly to CSV.

![](./images/en/mib_browser.png)

![](./images/en/mib_tree.png)

### gNMI Tool

Query modern telemetry streams and inspect configurations over gRPC. Features resizable table columns, inline real-time search, pagination (10 to 100 items), and keyboard shortcuts (Enter to Get, Escape to close).

![](./images/en/gnmi_tool.png)

### Wake-on-LAN (WOL)

Execute directly from the node's right-click context menu on the map or via the "WOL" button at the top of the Node Details modal. Broadcasts Magic Packets to the target MAC address for instant remote power-on.

---

## 8. Analytics & Reporting Suite

TWSNMP NEO incorporates 10 dedicated analytics engines:

![](./images/en/report_device_lan.png)

### Network Architecture Diagram (`nwdiag`) & PlantUML Export
Automatically generates a clean `nwdiag`-style logical network diagram from your live topology, organized into 3 tabs:
- **Diagram**: Interactive SVG canvas with pan/zoom, subnet bus bars, optional VLAN grouping, multi-homed router/gateway bridges, automatic leaf range collapsing, live node state indicators, and one-click **SVG / PNG export**.
- **PlantUML**: Live-generated PlantUML `nwdiag` source code with one-click copy and `.puml` file download.
- **Subnets**: Customize subnet display names, color presets, ordering, and visibility to tailor architecture diagrams for documentation and operations.

![](./images/en/report_nwdiag.png)

![](./images/en/report_nwdiag_plantuml.png)

### Device Analytics (LAN / Wi-Fi / Bluetooth / FDB)
Vendor OUI breakdown, signal strength, and rogue device tracking.

### IPAM (IP Address Management Heatmap & Managed Subnets)
Multi-subnet utilization heatmaps, IP conflict/rogue IP detection against live ARP/Node tables, persistent hierarchical IPv4/IPv6 subnet management (VLAN ID, Gateway, alert thresholds), next-available IP auto-allocation, and CSV import/export. Also supports ingesting OpenWISP/OpenWrt **NetJSON `DeviceMonitoring`** payloads (`POST /api/monitoring/netjson`).

![](./images/en/report_ipam_heatmap.png)

### Flow & Traffic Analysis (NetFlow / sFlow / Fumble)
Top talkers, top ports, and Fumble anomalous connection tracking.

### Host Analysis (Windows Events / Processes)
Windows Security event auditing, privilege escalation, and active processes.

### IoT & Environmental Sensors (Temperature / Power / Earth & Space Weather)
Temperature, humidity, pressure, energy consumption (Wh), and global environmental/disaster/space weather open API feeds (`earthEnv` — earthquakes, lightning, solar flares/Kp index, and Open-Meteo weather) with interactive trend charts.

![](./images/en/report_sensor_env.png)

### MQTT Reports
IoT/Smart device message volume statistics by topic, client connections, and AI trend summaries.

![](./images/en/report_mqtt.png)

### OpenTelemetry (OTel) Reports
Distributed trace summaries, service latencies, and AI bottleneck diagnostics. Features a top header action bar for reload, report, and deletion, along with **one-click polling creation** directly from metric and trace tables (with automatic hostname and IP address node matching).

![](./images/en/report_opentelemetry.png)

### TWAgent & AI Security Audit (`twagentneo`)
Integrates rich telemetry and AI security audits from cross-platform `twagentneo` agents across MQTT, Syslog (RFC 5424), and SNMP TRAP without prior manual configuration:
- **Agents Inventory & Telemetry (`twAgentInfo`)**: Agent ID, hostname, IP, OS, version, online/offline status (LWT/heartbeat), live CPU/memory/disk rates, and network throughput, with one-click topology node and polling registration.
- **AI Security & Compliance Alerts (`twAgentAlert`)**: Sigma rule matches analyzed by local LLM (`tensai`) with threat validation (`IsThreat: YES/NO`), severity ratings, Japanese summaries, and remediation actions.
- **File Integrity Monitoring (`twAgentFIM`)**: Real-time event log of file creation, modification, deletion, and permission changes with SHA256 hashes.
- **Security Configuration Assessment (`twAgentSCA`)**: CIS Benchmark-aligned system and security configuration audits with masked proofs, actionable remediation steps, and AI root cause summaries.
- **Process TCP Connections (`twAgentTCP`)**: Active outbound/inbound TCP socket destinations per process with GeoIP mapping, service identification, and statistical deviation scoring.

### TLS/SSL Certificate Monitoring
Expiration countdown, revocation status verification, and PQC (Post-Quantum Cryptography) readiness tracking (`Full` / `KEX` / `Cert` / `Classic` badges for hybrid KEMs such as `X25519MLKEM768` and `ML-DSA` certificates).

![](./images/en/report_cert_monitor.png)

### AI Anomaly Detection Scores
Statistical anomaly scoring and ranking across nodes and pollings.

### Polling Correlation Analysis (`tensai` ML)
Discover hidden relationships across nodes and pollings via the dedicated Correlation Report or quick-launch modal:
- **Auto Discovery**: $N:N$ or $1:N$ base-polling scan with force-directed correlation network graph and ranked pair table.
- **Pair Comparison**: 5 statistical methods (Pearson, Spearman, Kendall, Cross-Correlation with lag profile, Distance Correlation) plus 3 `tensai` ML algorithms (MLP with Permutation Feature Importance, sequential LSTM, and kNN regime classification) with dual-axis overlay, scatter+regression, lag bar chart, and AI interpretation.

![](./images/en/report_correlation_discover.png)

![](./images/en/report_correlation_pair.png)

### One-Click "AI Diagnosis" Across All Reports
Click the "AI Diagnosis" button on any report toolbar (Syslog, TRAP, NetFlow, IP, ARP, Sensor, MQTT, OTel) to trigger instant LLM analysis of the current statistical data, producing bottleneck insights and actionable remediation steps in structured Markdown with smooth loading animations.

![](./images/en/ai_cause_diagnosis.png)

![](./images/en/report_polling_sla.png)

![](./images/en/report_event_analytics.png)

---

## 9. High-Speed Log Management (Apache Parquet)

Built on **Apache Parquet** columnar compression, TWSNMP NEO processes massive log volumes with exceptional speed and minimal storage overhead.

![](./images/en/log_event.png)

![](./images/en/log_syslog.png)

### Supported Log Types
- **Event Logs**: System lifecycle events, status changes, downtime/SLA & AI report modal, and AI Root Cause analysis.
- **Syslog**: UDP/TCP/TLS reception, severity breakdowns, log pattern normalization, 3D host distribution, FFT periodicity analysis, plus **ML Anomaly Detection** (TF-IDF / word-count vectorization with `tensai` Isolation Forest, LOF, kNN, Z-Score) and **Sigma Rule Detection** (11 built-in rule packs for Linux, Windows, Network, Web, and Wazuh-compatible compliance/threat correlation) inside the dedicated Syslog Report modal.
- **SNMP TRAP**: v1/v2c/v3 traps with MIB OID name translation, type/source breakdown, and 3D source visualization.
- **NetFlow / IPFIX & sFlow**: Flow sampling (histogram, traffic, top lists, 3D view, flow graph, FFT, GeoIP map) and sFlow counter telemetry (I/F BPS/PPS, CPU, Memory, Disk, Network).
- **ARP Watch**: Continuous IP-MAC binding change/conflict logs and IP/3D analytics.
- **OpenTelemetry**: Distributed traces and OTLP log ingestion with unified row actions and one-click polling creation.
- **MQTT Logs**: Real-time IoT message histories.
- **WAF Logs & Report**: Pure-Go **OWASP Coraza v3** + **CRS v4** detections with GeoIP source location tracking (`src_loc`) stored in Apache Parquet, integrated into the unified Log Viewer (**WAF** tab with field filtering for `action`, `client_ip`, `uri`, `rule_ids`) and a dedicated **WAF Report Modal** (severity timeline charts, top blocked rules with one-click rule disabling, source IP rankings, **Country Summary (GeoIP)** and **GeoIP Map** tabs, and AI diagnosis), alongside built-in `waf` polling (`stats` / `log`). See the **[Built-in WAF Guide](./waf.html)**.

![](./images/en/log_report_syslog_ml.png)

![](./images/en/log_report_syslog_sigma.png)

![](./images/en/log_waf.png)

![](./images/en/log_report_waf.png)

![](./images/en/log_report_waf_country.png)

![](./images/en/log_report_waf_map.png)

![](./images/en/log_arp.png)

### Receivers & Daemons Settings
Log and packet receiving daemons (Syslog UDP/TCP:514, SNMP TRAP UDP:162, NetFlow UDP:2055, sFlow UDP:6343, ARP Watch CIDR, OpenTelemetry OTLP gRPC/HTTP:4318, MQTT Broker) can be enabled or configured under Receivers & Daemons settings.
For security hardening, the OpenTelemetry (OTel) receiver is disabled by default (`EnableOTel: false`) and can be enabled here when needed.
Configuration updates dynamically reload and restart target daemons without restarting the application. Full support for SNMPv3 TRAP decryption and MIB OID name resolution is built-in.

![](./images/en/settings_receivers.png)

### Independent Log Retention Policy & Parquet Compaction
Database event logs (bbolt) and high-volume streaming logs (Parquet) feature independent retention periods. A background cleaner runs every 10 minutes to automatically purge expired bbolt event records and rotate Parquet files based on both age and disk quotas.
In addition, in-memory caching (`sync.Map`) with deferred batch flushing, flush-safe concurrent queries (merging active and in-flight flush buffers without transient gaps or duplicates), fast timestamp range query pruning, and automated background file compaction (Compact) ensure peak query speeds and low disk fragmentation across years of operation.

### Probe Tag Auto-Parsing & Cached Reverse DNS
Automatically recognizes and normalizes syslog probe tags (`twpcap`, `twWifiScan`, `twBlueScan`, `twwinlog`, `twagentneo`, etc.) even when upstream relays embed or prepend tags to hostnames, extracting clean `type=` key-value payloads. In addition, report generation automatically executes reverse DNS lookups for unregistered IP nodes, caching hostnames with a 1-hour TTL for high-performance zero-delay visualization.

### AI Root Cause Diagnosis
When critical events occur, one-click AI analysis summarizes correlated preceding and succeeding logs to identify the root cause and provide clear remediation steps in Markdown.

![](./images/en/ai_cause_diagnosis.png)

---

## 10. Built-in PKI (Certificate Authority) & TLS Management

A complete, self-contained Private PKI system embedded directly within your network manager. Modeled after the production-grade TWSNMP FC Web server architecture, it offers an intuitive left-sidebar interface with full protocol server integration.

![](./images/en/pki_root_ca.png)

### Root CA Setup & Certificate Ledger
Generate Root CA keys and certificates securely (supporting RSA and ECDSA key curves) with explicit initialization. Features expiring/expired certificate warning banners, unified keyword search, revoked certificate counts, column sorting, pagination, CSV export, individual PEM download, revocation actions, and one-click **SSH Certificate/CA Deployment** (admin-only, with optional reload commands validated against the SSH allowlist).

![](./images/en/pki_deploy_ssh.png)

### SSH Batch Operations, Config Backups & Shared Credentials
Launch **SSH Ops** (`SSHBatchModal`) from the List or PKI view (admin-only) to execute concurrent SSH commands across multiple nodes, capture configuration backups with line-by-line drift detection, and manage reusable **Shared Credential Profiles** alongside an auto-generated backend Ed25519 SSH client keypair (public-key export and key rotation).
- **Read-Only Command Allowlist**: For security, SSH batch execution, configuration backups, PKI reload commands, and `ssh` pollings only permit built-in read-only commands or custom entries explicitly defined in `<datadir>/ssh_allowed_commands.txt` on the server (shell metacharacters are rejected on load; the allowlist is displayed read-only in the Web UI under **Settings > SSH Credentials** and cannot be edited via the browser).
- **RBAC, Concurrency Cap & Audit Logging**: SSH batch execution, credential management, keypair rotation, and PKI SSH deployment require the `admin` role, bound batch concurrency (max 50), validate upload paths and octal file modes, and record detailed audit events (username, client IP, executed/blocked commands).

![](./images/en/ssh_batch_modal.png)

### In-Browser CSR Generation
Simultaneously generate private keys and CSRs with immediate ZIP package downloads. Issue and download signed PEM certificates from uploaded CSR files.

### CRL / OCSP / SCEP / ACME Services
- **Plain HTTP Listener (Port 8082)**: Serves Root CA certificates (`/ca.pem`), SCEP CA certificates (`/scepca.pem`), CRL (`/crl`), OCSP (`/ocsp`), and SCEP (`/scep`) (preventing TLS bootstrap issues and circular dependencies).
- **ACME Listener (Port 8083)**: RFC 8555-compliant Automated Certificate Management Environment (Let's Encrypt compatible).
- Real-time service status monitoring with status-aware background coloring and immediate runtime configuration updates.

![](./images/en/pki_server_control.png)

### ACME Auto-Renewal Client & TLS Certificates
When operating TWSNMP NEO over HTTPS (TLS), the built-in ACME client (powered by lego) can automatically acquire and renew certificates from public ACME providers like Let's Encrypt or the internal ACME server. It also supports manual PEM certificate/key file paths and seamless certificate migration from TWSNMP FC.

![](./images/en/pki_cert_manager.png)

---

## 11. AI & MCP Integration

### LLM Configuration (Local LLM / Cloud AI Services)

Configure AI providers (Local `tensai` LLM, Gemini, OpenAI, Claude, Ollama, or Custom OpenAI-compatible endpoints with configurable Base URL) and parameters directly from the settings.
Gemini integration defaults to `gemini-3.5-flash-lite` with automatic exponential backoff retries on transient errors (429/5xx, `Retry-After` support) and thinking-part filtering; periodic AI report summaries also automatically retry transient LLM failures.

![](./images/en/ai_settings.png)

#### Local LLM & WebGPU Acceleration
TWSNMP NEO includes an offline inference engine (`tensai` v0.0.37+) requiring zero external cloud dependencies or API keys. Supports one-click Hugging Face model downloads, expanded model presets (including Pure-Go ModernBERT text embeddings such as `Ruri v3`), hardware-accelerated local WebGPU inference, rich Markdown output formatting, language switching, and smooth loading animations.
HTTP timeouts for local and external LLMs are extended to 15 minutes, with built-in output parsing for reasoning and thinking models (such as DeepSeek-R1 and Qwen) via Ollama.

![](./images/en/ai_gpu_manager.png)

### Native Streamable HTTP MCP Server

TWSNMP NEO provides a built-in **Model Context Protocol (MCP)** server over Streamable HTTP (`/api/mcp`). For security, MCP is disabled by default (`EnableMCP: false`) and defaults to JWT `auth` mode; enable it in AI & MCP settings when connecting external AI agents.
48 diagnostic and management tools (node/line/polling CRUD, NetJSON topology, snapshot diff, multi-layer candidate discovery & link approval, immediate polling check, Ping/SNMP/MIB, NetFlow/Syslog/Trap/Event logs, AI anomaly scores, polling correlation analysis, OTel APM metrics/traces, report summaries, sensor filters) and 32 prompt templates are exposed directly to AI agents like Cursor, Claude Desktop, and Antigravity to inspect network status, query logs, manage monitoring configurations, and execute diagnostic tools autonomously.

Refer to the **[MCP Specification & Guide](mcp.html)** and **[AI Prompts Guide](prompt.html)** for architecture details.

---

## 12. Public Dashboard & Embed System

TWSNMP NEO features a secure, token-authenticated public dashboard designed for external sharing, NOC video walls, and team monitors without login credentials.

![](./images/en/public_dashboard.png)

### Key Features
- **Secure Token-Based Public Access (`/dashboard/:key`)**:
  Read-only public URL using a randomized secret key. Sensitive data (IP addresses, MAC addresses, credentials, LLM API keys) is automatically sanitized and masked before transmission.
- **Multiple Item Registration & Auto-Rotation**:
  Register multiple views (complete topology map and specific critical node polling metrics like response times, bandwidth, or CPU load) and rotate through them automatically at custom intervals.
- **twFathom-Style Summary KPI Cards**:
  Arranges balanced 5-level severity breakdown pills (HIGH, LOW, WARN, REPAIR, NORMAL) in equal-width grids across the top banner. Delivers instant visibility across node states, polling states, 24-hour log ingestion volume (Event/Syslog/Trap), and AI anomaly scores.
- **Bilingual Internationalization (i18n)**:
  Instant JA/EN locale toggle button in the header with persistent preferences, fully translating KPI labels, date formatting, chart tooltips, and alert overlay messages.
- **Smooth Time-Series Charting**:
  Features smooth gradient area and line charts powered by Apache ECharts for historical trending and instant spike detection.
- **TV-Drama Style Emergency Alert Overlay (Drama Alert Overlay)**:
  Configure alert trigger conditions independently per item (Warning and above, or High Critical only). When triggered, an eye-catching full-screen hazard overlay displays top/bottom hazard stripes, a pulsing red background, exact incident details (node, poller, value, timestamp, count), and a DISMISS button.

![](./images/en/public_dashboard_drama.png)

- **Web Audio Audible Siren**:
  Synthesizes an electronic beep siren directly via the browser's Web Audio API (configurable per item with auto-silence timeout).
- **External Embedding (iframe)**:
  Supports embedding into internal portals and wikis with `Content-Security-Policy: frame-ancestors *`. Use `?embed=true` to enable compact mode with reduced header padding.

---

## 13. Settings & System Administration

### System Status & Resource Monitor (Two-Tab Layout)

The system administration interface is organized into two dedicated tabs:

![](./images/en/system_monitor.png)

- **"System Status" Tab**:
  - **Daemon Health**: Comprehensive overview of Syslog, TRAP, NetFlow, sFlow, ARP Watch, OpenTelemetry, MQTT, MCP server, and PKI/ACME daemons, including immediate bind error reporting (port conflicts or permission failures) on individual receiver cards and overall system status.

  ![](./images/en/system_monitor_error.png)

  - **System Info & Self-Update**: Hardware specs (OS, CPU cores, architecture, uptime) and version information. Live update notification banners alert when new releases are available, enabling one-click in-place self-updates directly from the Web UI.
  - **Capacity Forecast & DB Backup**: One-click database backups and storage growth predictions.
- **"Resource Monitor" Tab**:
  - Real-time telemetry charts for CPU utilization, memory heap, active Goroutines, swap, and disk I/O metrics.

![](./images/en/system_resource_monitor.png)

### Public Dashboard Configuration

Configure the public dashboard via the "Dashboard" tab in System Configuration: enable/disable public access, regenerate keys, add and reorder public items (map and pollings), set custom titles and rotation intervals, configure Drama Alert trigger rules, and copy URLs or iframe embed snippets with a single click:

![](./images/en/settings_dashboard.png)

### Notifications (Email / Webhook)

Receive instant alerts and periodic reports across supported channels:
- **Email** (SMTP / Google OAuth2 / Microsoft 365 OAuth2): Formatted HTML alert summaries (including direct access links back to TWSNMP NEO) and daily operational reports (including storage footprint analytics for both bbolt and Parquet, alongside grouped warning event summaries `count=N`). Stored SMTP passwords are masked in responses and preserved when left blank on save, and non-ASCII local hostnames automatically fall back to an ASCII-safe SMTP HELO/EHLO identifier.
- **Webhooks**: Real-time event notifications and daily report postings sent directly to your custom webhook endpoints or automation workflows (including storage metrics and grouped warning events).
- **External Command Execution**: Execute arbitrary OS scripts or commands triggered on fault level state changes.

![](./images/en/settings_notify.png)

### Database Settings & Scheduled Backups

![](./images/en/settings_backup.png)

- **Independent Log Retention**:
  - **Event Log Retention (bbolt, Days)**: Historical retention for system and polling state change alerts (default: 30 days).
  - **Streaming Log Retention (Parquet, Days)**: Retention duration for large streaming logs such as Syslog, SNMP TRAP, and Flow records (default: 14 days).
  - **Max Parquet Storage (GB)**: Configurable disk storage cap for Parquet columnar logs.
- **Automated Database Backups**:
  - **Schedule Mode**: Choose from Disabled, Daily (`daily`), Once (`once`), or Run Once & Daily (`once_daily`).
  - **Execution Time**: Configurable scheduled runtime (HH:MM format, e.g. `03:00`).
  - **Retained Generations**: Automatically rotates and keeps between 1 and 30 generations.
  - **Config-Only Mode (`ConfigOnly`)**: Saves a lightweight, instant snapshot containing map topology, nodes, lines, and polling definitions while omitting voluminous event logs and OTel traces.
- **Topology Export & Reset**: Export map data and polling configurations as JSON / ZIP archives or reset the database.

### Backup Management & Disaster Recovery

Open the dedicated Backup Manager modal directly from the System Status tab to inspect and manage all database archives.

![](./images/en/backup_manager.png)

- **Web UI Management**:
  - Inspect backup archives with file names, sizes, and creation timestamps.
  - Trigger on-demand backups instantly ("Full Backup" or "Config-Only Backup").
  - Download backup archives directly in the browser and remove old backups.
- **Offline CLI Disaster Recovery & Maintenance**:
  - Offline Restoration (`-restore`): Restores the database from a backup file with automatic pre-restore safety archiving of the active DB.
    ```bash
    twsnmpneo -datastore ./data -restore ./backups/twsnmpneo_backup_20261031_030000.db
    ```
  - Database Compaction (`-compact`): Reclaims unused database space and resolves bbolt fragmentation.
    ```bash
    twsnmpneo -datastore ./data -compact ./data/twsnmpneo_compacted.db
    ```

### Device Panel Catalog & Custom Calibration

Manage real-device front panel definitions from the **Device Panel** tab in System Settings:
- **Built-in Catalog (35+ Models / 12 Vendors)**: Browse pre-calibrated switch and router front panels (Cisco, Yamaha, Allied Telesis, Aruba, Buffalo, Fortinet, Juniper, MikroTik, NEC, TP-Link, Ubiquiti, Arista) used for Real-Device Panel mode on the topology map.
- **Custom Device Calibration Modal**: Upload a custom front-panel photo or diagram and visually calibrate port bounding boxes and Link/Speed LED positions on an interactive canvas, then assign the custom model to any Network container.

![](./images/en/settings_device_panel.png)

![](./images/en/device_calibration_modal.png)

### Icon Management & Custom Assets

Manage built-in Material Design Icons (MDI) and import/export custom PNG/JPEG/SVG image icons for map nodes and topology elements.

![](./images/en/settings_icon.png)

### High Availability (Active-Standby HA)

![High Availability (HA) Settings](./images/en/settings_ha.png)

Configure built-in **Active-Standby High Availability** from the **High Availability (HA)** tab in System Settings (admin only) or via CLI flags / environment variables (`-ha-enable`, `TWSNMP_HA_ENABLE`):
- **Autonomous Failover & Witness Guard**: Standby monitors Active via HMAC-SHA256 heartbeats and verifies Witness IP reachability before promoting, preventing split-brain scenarios.
- **Data Replication**: Automatically synchronizes `bbolt` snapshots, Parquet logs, custom `images/`, and `extmibs/` to the Standby node.
- **Planned Switchover & Status Monitoring**: Inspect HA role (`HA ACTIVE` / `STANDBY` header badge), peer reachability, sync lag, and detailed peer authentication/heartbeat error diagnostics from the System Status and HA Settings views, and execute zero-data-loss planned switchovers or manual syncs with one click.

For cloud (AWS / GCP / Azure) and on-premises (Docker Compose + HAProxy, Keepalived, Windows/macOS) deployment guides, refer to the **[High Availability Guide](./ha.html)**.

### Built-in WAF (Coraza WAF)

![Built-in WAF (Coraza WAF) Settings](./images/en/settings_waf.png)

Protect the TWSNMP NEO Web UI and REST API with the embedded **OWASP Coraza v3** + **CRS v4** Web Application Firewall from the **WAF (Security)** tab in System Settings (admin only):
- **3-Mode Operation**: Switch dynamically between `off` (zero overhead), `detection` (log only), and `on` (block requests exceeding `InboundAnomalyThreshold`).
- **False-Positive Mitigation**: Enable `TWSNMP Preset` to skip body inspection on authenticated operational APIs and allow numeric IP `Host` headers and REST methods (`PUT`/`DELETE`/`PATCH`), plus configure `TrustedProxies`, `AllowedIPs`, `ExcludedPaths`, and `DisabledRuleIDs`.

For tuning, CLI flags, and Parquet log / polling details, refer to the **[Built-in WAF Guide](./waf.html)**.

### SSH Credentials & Allowed Commands

![SSH Credentials Settings](./images/en/settings_ssh.png)

Manage SSH automation credentials and inspect permitted read-only commands from the **SSH Credentials** tab in System Settings (admin only):
- **System SSH Public Key**: Copy or regenerate the auto-generated backend Ed25519 SSH client keypair (`~/.ssh/authorized_keys` deployment without uploading private keys).
- **Credential Profiles**: Define reusable SSH user/password or system-key profiles for SSH batch operations, backups, and PKI certificate deployment.
- **Allowed SSH Commands (Read-Only)**: Displays the combined read-only allowlist (built-in commands plus custom entries from `<datadir>/ssh_allowed_commands.txt`). To protect against command injection, the allowlist cannot be edited from the browser and shell metacharacters are rejected on load.

### User Account Management & Access Control

Manage multi-user access with granular role-based permissions (`ADMINISTRATOR`, `OPERATOR`, `READ-ONLY`) and secure credential management.

![](./images/en/settings_user.png)

- #### URL Parameter Auto-Login & History Sanitization (`twsnmpmw` Integration)

Seamlessly integrates with multi-window managers and centralized monitoring portals like `twsnmpmw`:
- **Supported Parameters**:
  - Token Login: `?token=<JWT_TOKEN>`
  - Credentials: `?user=<username>&password=<password>` (or `UserID`, `Password`)
  - Target View: `?view=map` (`location`, `list`, `logs`, `otel`, `mqtt`, `reports`, `system`, `pki`)
- **Automatic History Sanitization**: Following authentication, all credential query parameters are instantly sanitized and erased from the browser address bar (`cleanAuthParams`) using `window.history.replaceState`, eliminating security risks when copying or sharing dashboard URLs.

---

## Conclusion

TWSNMP NEO delivers a robust, container-native network observability platform with 3D visualization, big data log storage, and native AI integration. Start managing your network today using Docker or standalone binaries!



