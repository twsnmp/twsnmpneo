---
title: Built-in WAF (Coraza WAF) Guide
layout: default
---

[日本語マニュアルはこちら (Japanese)](./waf_ja.html) | [Manual Home](./index.html) | [High Availability (HA)](./ha.html)

# TWSNMP NEO Built-in WAF (Coraza WAF) Guide
## Pure-Go Embedded Web Application Firewall, False-Positive Tuning, Parquet Analytics & AI Anomaly Detection

**TWSNMP NEO** includes a built-in **Web Application Firewall (WAF)** powered by **OWASP Coraza v3** and the embedded **OWASP Core Rule Set (CRS) v4** in Pure Go (no CGO required).
Without deploying an external reverse proxy or standalone WAF appliance, TWSNMP NEO can inspect, detect, and block web attacks—such as SQL injection, XSS, path traversal, and command injection—targeting its Web UI and REST API.

![TWSNMP NEO Built-in Coraza WAF Architecture](./images/twsnmpneo_waf_infographic.jpg)

---

## Table of Contents
1. [Overview & Architecture](#1-overview--architecture)
   - [3-Mode Operation & Zero-Overhead Default](#3-mode-operation--zero-overhead-default)
   - [Inspection Scope, Fast-Path Bypass & Safe Body Restoration](#inspection-scope-fast-path-bypass--safe-body-restoration)
2. [False-Positive Mitigation & Anti-Spoofing](#2-false-positive-mitigation--anti-spoofing)
   - [TWSNMP Preset (`ApplyTWSNMPPreset`)](#twsnmp-preset-applytwsnmppreset)
   - [TrustedProxies Anti-Spoofing & AllowedIPs](#trustedproxies-anti-spoofing--allowedips)
   - [Path Exclusions & Disabling Rules](#path-exclusions--disabling-rules)
3. [Configuration Guide](#3-configuration-guide)
   - [Configuring via Web UI (Admin Only)](#configuring-via-web-ui-admin-only)
   - [CLI Flags & Environment Variables](#cli-flags--environment-variables)
   - [REST API Reference](#rest-api-reference)
   - [High Availability (HA) Integration](#high-availability-ha-integration)
4. [Log Analytics, Polling & AI Anomaly Detection](#4-log-analytics-polling--ai-anomaly-detection)
   - [Apache Parquet Persistence & WAF Analytics View](#apache-parquet-persistence--waf-analytics-view)
   - [Built-in WAF Polling (`stats` / `log`) & AI Anomaly Detection](#built-in-waf-polling-stats--log--ai-anomaly-detection)

---

## 1. Overview & Architecture

### 3-Mode Operation & Zero-Overhead Default

The embedded WAF (`backend/internal/waf`) supports three dynamically switchable operating modes:

| Mode | Coraza Directive | Behavior |
| :--- | :--- | :--- |
| **`off` (Default)** | *(Engine not compiled)* | Coraza engine and CRS rules are not compiled, resulting in **zero startup and memory overhead**. |
| **`detection`** | `SecRuleEngine DetectionOnly` | Evaluates rules and records matched detections in logs without blocking requests. Ideal for pre-enforcement tuning. |
| **`on`** | `SecRuleEngine On` | Blocks requests whose anomaly score meets or exceeds `InboundAnomalyThreshold` (returns JSON `403` for `/api/*` and `/public/*`, or `403 Forbidden - Blocked by WAF` otherwise). |

Configuration updates perform a dry-run compilation of the new Coraza WAF instance before atomically swapping the active state, ensuring invalid directives never disrupt running traffic.

### Inspection Scope, Fast-Path Bypass & Safe Body Restoration

The WAF middleware protects the main Echo Web/API server. Dedicated PKI (`HTTP/EST/ACME`) and OpenTelemetry receiver listeners are outside WAF scope.

* **Fast-Path Bypass**: For optimal performance and protocol compatibility, the following requests bypass WAF inspection immediately:
  * Static SPA assets (`GET`/`HEAD` requests for `.js`, `.css`, `.png`, `.svg`, `.woff2`, etc.)
  * WebSocket upgrades (`Upgrade: websocket`)
  * ACME HTTP-01 challenges (`/.well-known/acme-challenge/`)
  * HMAC-authenticated HA peer replication (`/api/ha/peer/*`)
* **Safe Body Restoration**: Request bodies are inspected up to `MaxRequestBodyKB` (default `1024` KB, range `64`–`16384` KB) and then restored onto `req.Body` using `io.MultiReader`, ensuring downstream JSON binding and multipart upload handlers never encounter premature EOF.

---

## 2. False-Positive Mitigation & Anti-Spoofing

### TWSNMP Preset (`ApplyTWSNMPPreset`)

To prevent false positives on legitimate network management workflows, `ApplyTWSNMPPreset` is enabled (`true`) by default:

1. **Authenticated Operational Body Skip**:
   For requests carrying a valid JWT (`Authorization: Bearer` or session cookie), request-body inspection is skipped on operational routes and `multipart/form-data` uploads (headers, URI, and query parameters are still inspected; unauthenticated requests are never skipped):
   * `/api/ai/`, `/api/pollings`, `/api/logs/`, `/api/otel/`, `/api/tools/`, `/api/mib/`, `/api/conf/`, `/api/system/backup`, `/api/import/`, `/api/mcp`
2. **Management-Friendly CRS Rule Adjustments**:
   * **CRS `920350`**: Allows numeric IP `Host` headers (e.g., `http://192.168.1.10:8080`).
   * **CRS `911100`**: Allows REST methods (`PUT`, `DELETE`, `PATCH`).

### TrustedProxies Anti-Spoofing & AllowedIPs

* **`TrustedProxies` (CIDR list)**: When deployed behind a reverse proxy (Nginx, Envoy, ALB, etc.), specify the proxy IP/CIDRs here. Only when the peer connection matches `TrustedProxies` will the WAF honor `X-Forwarded-For` (walking right-to-left to select the first untrusted IP) or `X-Real-IP`. **When empty, `RemoteAddr` is always used**, preventing header-based IP spoofing.
* **`AllowedIPs` (CIDR list)**: Client IP/CIDRs that bypass WAF inspection (evaluated against the verified client IP after `TrustedProxies` resolution).

### Path Exclusions & Disabling Rules

* **`ExcludedPaths`**: Exempt specific URI paths from WAF inspection using exact matches or trailing-slash prefix matches (paths starting with `//` or `/\` are rejected).
* **`DisabledRuleIDs`**: Disable specific OWASP CRS rule IDs via `SecRuleRemoveById`. You can also disable noisy rules directly from the WAF Analytics View.

---

## 3. Configuration Guide

### Configuring via Web UI (Admin Only)

![Built-in WAF (Coraza WAF) Settings](./images/en/settings_waf.png)

1. Sign in as an `admin` user and open the **WAF (Security)** tab inside the System Settings modal.
2. Choose **Mode** (`off` / `detection` / `on`), **Paranoia Level** (`1`–`4`, default `1`), and **Inbound Anomaly Threshold** (default `5`).
3. Configure **Max Request Body (KB)**, **TWSNMP Preset**, **Trusted Proxies**, **Allowed IPs**, **Excluded Paths**, **Disabled Rule IDs**, and **Log Rate Limit** (`RateLimitPerMin`, default `30` events/min, `0` = unlimited), then save.

### CLI Flags & Environment Variables

Override the initial WAF mode or trusted proxies at startup via CLI flags or environment variables:

| CLI Flag | Environment Variable | Description |
| :--- | :--- | :--- |
| `-waf-mode` | `TWSNMP_WAF_MODE` | Built-in Coraza WAF mode (`off`, `detection`, `on`). |
| `-waf-trusted-proxies` | `TWSNMP_WAF_TRUSTED_PROXIES` | Comma-separated trusted proxy IPs/CIDRs for client IP extraction. |

```bash
# Example: Start in DetectionOnly mode with trusted internal proxy CIDRs
./twsnmpneo -waf-mode detection -waf-trusted-proxies "127.0.0.1/32,10.0.0.0/8"
```

### REST API Reference

| Method & Path | Access | Description |
| :--- | :--- | :--- |
| `GET /api/waf/status` | Authenticated | Returns runtime WAF status, active mode, and counters (`checked`, `detected`, `blocked`, `rate_limited_drops`). |
| `GET /api/waf/config` | `admin` | Returns the active `WAFConfEnt`, up to 50 recent summarized events, and runtime status. |
| `POST /api/waf/config` | `admin` | Validates, dry-run compiles, atomically swaps, and persists `WAFConfEnt` to bbolt. |
| `POST /api/waf/stats/reset` | `admin` | Resets runtime counters and clears the recent event ring buffer. |
| `POST /api/waf/rules/disable` | `admin` | Appends a `rule_id` to `DisabledRuleIDs`, recompiles, and persists the configuration. |

### High Availability (HA) Integration

WAF configuration (`WAFConfEnt`) is stored separately from `MapConfEnt` in bbolt (`config/wafConf`), ensuring only `admin` users can modify WAF rules while still participating in HA database replication. Upon Standby promotion, the WAF manager automatically reloads `WAFConfEnt` from the replicated datastore. Standby read-only nodes suppress duplicate Parquet log writes.

---

## 4. Log Analytics, Polling & AI Anomaly Detection

### Apache Parquet Persistence, Unified Log View & WAF Report

![WAF Log Search View](./images/en/log_waf.png)

Matched rules are summarized into at most 1 event per request and recorded to:

1. **In-Memory Ring Buffer**: Holds the latest 50 events (including GeoIP location `src_loc` resolved via `datastore.GetLoc`), exposed via `GET /api/waf/config`.
2. **Apache Parquet (`type: "waf"`)**: Persisted to `<datadir>/logs/waf/*.parquet` instead of bbolt `EventLog`, protected by `RateLimitPerMin` (default `30` writes/min, `0` = unlimited).

In the unified Log Viewer's **WAF** tab, you can search, apply field filters (`action`, `client_ip`, `uri`, `rule_ids`) via the standard filter modal, and export CSVs. Clicking **Report** opens the dedicated **WAF Report Modal**, providing time-series detection charts, rule breakdowns with one-click rule disabling, source IP rankings (with GeoIP location), **Country Summary (GeoIP)** charts/tables, an interactive **GeoIP Map** (MapLibre GL), and AI diagnosis.

![WAF Report Modal](./images/en/log_report_waf.png)

![WAF Report Modal - Country Summary (GeoIP)](./images/en/log_report_waf_country.png)

![WAF Report Modal - GeoIP Map](./images/en/log_report_waf_map.png)

### Built-in WAF Polling (`stats` / `log`) & AI Anomaly Detection

Use polling type **`waf`** to monitor WAF activity, trigger alerts, and run AI anomaly detection:

* **`stats` mode (default)**: Evaluates runtime counter deltas and engine status.
  * Key fields: `mode`, `active` (`1` or `0`), `checked_delta`, `detected_delta`, `blocked_delta`, `rate_limited_drops_delta`, `total_events_delta`, `checked_ps`, `detected_ps`, `blocked_ps`
* **`log` (or `count`) mode**: Aggregates Parquet `waf` logs over the polling interval.
  * `Params` filters: `action=blocked`, `ip=...`, `rule=...`, `uri=...`, plus regex `Filter`
  * Key fields: `count`, `detected`, `blocked`, `unique_ips`, `unique_rules`, `unique_uris`

#### Built-in Polling Templates (English)

| Template Name | Mode | Script Example | Purpose |
| :--- | :--- | :--- | :--- |
| **WAF Detection & Block Monitor** | `stats` | `detected_delta == 0 && blocked_delta == 0` | Alert on interval detections or blocks |
| **WAF Traffic & Block AI Anomaly Detection** | `stats` | `blocked_delta < 10` | Isolation Forest (`checked_delta,detected_delta,blocked_delta`) spike detection |
| **WAF Active Status Monitor** | `stats` | `active == 1` | Verify the built-in Coraza WAF engine is active (`detection` or `on`) |
| **WAF Blocked Log Aggregation Monitor** | `log` | `blocked < 5` | Aggregate Parquet `action=blocked` logs per interval |
