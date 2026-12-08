---
title: High Availability (Active-Standby) Guide
layout: default
---

[日本語マニュアルはこちら (Japanese)](./ha_ja.html) | [Manual Home](./index.html)

# TWSNMP NEO High Availability (Active-Standby) Guide
## Autonomous Failover, Data Replication, Cloud (AWS / GCP / Azure) & Local Deployment

**TWSNMP NEO** includes built-in, cross-platform **Active-Standby High Availability (HA)** supporting **Windows, macOS, Linux, Docker, and public clouds**.
If the Active node goes down, the Standby node automatically promotes itself to Active and seamlessly continues polling, alerting, and log ingestion.

![TWSNMP NEO Active-Standby HA Architecture](./images/twsnmpneo_ha_infographic.jpg)

---

## Table of Contents
1. [How HA Works (Architecture)](#1-how-ha-works-architecture)
   - [Autonomous Peer Coordination + Health-Check Routing](#autonomous-peer-coordination--health-check-routing)
   - [Split-Brain Protection & Safety Mechanisms](#split-brain-protection--safety-mechanisms)
   - [Data Replication & Alert Deduplication](#data-replication--alert-deduplication)
2. [Configuration Guide](#2-configuration-guide)
   - [Configuring via Web UI](#configuring-via-web-ui)
   - [CLI Flags & Environment Variables](#cli-flags--environment-variables)
   - [Network Device Best Practices (SNMP ACL & Dual-Send)](#network-device-best-practices-snmp-acl--dual-send)
3. [Cloud Deployment Guides (AWS / GCP / Azure)](#3-cloud-deployment-guides-aws--gcp--azure)
   - [Cloud Service Selection Matrix](#cloud-service-selection-matrix)
   - [AWS (Amazon Web Services)](#aws-amazon-web-services)
   - [GCP (Google Cloud)](#gcp-google-cloud)
   - [Azure (Microsoft Azure)](#azure-microsoft-azure)
4. [Local & On-Premises Deployment](#4-local--on-premises-deployment)
   - [Docker Compose + HAProxy (Instant Local Testbed)](#docker-compose--haproxy-instant-local-testbed)
   - [Linux On-Premises L2 LAN (Keepalived + VIP)](#linux-on-premises-l2-lan-keepalived--vip)
   - [Windows / macOS Pair (No LB + Dual-Send)](#windows--macos-pair-no-lb--dual-send)

---

## 1. How HA Works (Architecture)

### Autonomous Peer Coordination + Health-Check Routing

TWSNMP NEO separates **cluster state & data replication** (handled natively inside Go) from **traffic/VIP routing** (handled cleanly by any Load Balancer or Keepalived):

1. **Peer-to-Peer Heartbeat & Autonomous Promotion**:
   - Active and Standby instances exchange signed heartbeats directly.
   - When Active becomes unreachable, Standby promotes itself to **Active** and immediately resumes polling, notifications, and log persistence.
   - Works identically across Windows services, macOS, Linux, Docker, and cross-OS pairs without requiring OS-specific cluster software.
2. **Zero-Auth LB / VIP Health Check (`GET /api/health?ha=active`)**:
   - External Load Balancers and Keepalived do **not** need promotion credentials or custom scripts.
   - `GET /api/health?ha=active` returns **`200 OK` when Active** and **`503 Service Unavailable` when Standby** (plain `GET /api/health` returns `200 OK` with `"role"` metadata on both nodes).

### Split-Brain Protection & Safety Mechanisms

| Mechanism | Description |
| :--- | :--- |
| **Witness Reachability Guard** | Before auto-promoting after consecutive heartbeat failures (default: `5s × 3 = 15s`), Standby verifies reachability to at least one **Witness IP** (gateway/core router, or up to 3 monitored nodes if unset), preventing dual-active promotion when Standby itself loses network connectivity. |
| **Deterministic Dual-Active Resolution** | If both nodes ever become Active during a network partition, the loser automatically demotes to Standby upon reconnection using `Epoch` > `Priority` (`primary` > `secondary`) > `NodeID`. |
| **Non-Preemptive Recovery (`nopreempt`)** | A restarted former Active detects the running Active peer at startup and joins as **Standby**, syncing the latest state first so data accumulated during the outage is never overwritten. |
| **Planned Switchover** | Admins can click **Switchover** in the Web UI to flush Active buffers, run a final Standby sync, and cleanly swap roles without data loss. |
| **Standby Read-Only Guard** | Standby Web UI displays a **`STANDBY`** header badge and blocks mutating API calls with `409 Conflict`. |
| **Mutual HA Health Alerts** | Active monitors Standby heartbeats and sync lag, logging `EventLog` (`Type: "ha"`) warnings and dispatching alerts if redundancy degrades. |

### Data Replication & Alert Deduplication

- **Peer Security**: Peer endpoints (`/api/ha/peer/*`) are protected by **HMAC-SHA256 signatures**, timestamp skew checks (±60s), a replay-blocking **Nonce cache**, and source IP allowlisting. Raw secrets are never sent over the wire.
- **Isolated Local Config (`<datadir>/ha.json`, `0600`)**: Stored outside `twsnmpneo.db` so DB replication never overwrites local node identity or peer URLs.
- **Replicated Data**: Transaction-safe `twsnmpneo.db` snapshots (`bbolt.Tx.CopyFile`), `images/`, `extmibs/`, `geoip.mmdb`, and incremental flushed `logs/<type>/*.parquet` files (toggleable via `sync_parquet`). Multi-GB/OS-specific local LLM files (`models/`, `lib/`) are excluded.
- **Alert Deduplication**: Persisting `lastNotifyTime` in `bbolt` ensures Standby promotion never re-sends historical alerts from the past hour.
- **Standby Receiver Modes**: Choose `silent_drop` (default: keeps sockets open and drops packets silently to avoid ICMP Port Unreachable in Dual-Send setups) or `close` (closes receiver ports for TCP-probing LBs).

---

## 2. Configuration Guide

### Configuring via Web UI

![High Availability (HA) Settings](./images/en/settings_ha.png)

Log in as an `admin` user on both nodes:

1. **Primary Node**:
   - Open **Settings** (gear icon) → **High Availability (HA)**.
   - Enable **Enable Active-Standby High Availability**.
   - Set **Node Priority** to `Primary`.
   - Enter the Secondary node's base URL in **Peer Server URL** (e.g. `http://192.168.1.102:8080`).
   - Click **Generate 256-bit Key**, then click **Copy**.
   - Enter **Witness IPs** (e.g. default gateway `192.168.1.1` or `10.0.1.10:443` in cloud VPCs).
   - Click **Save HA Settings**.
2. **Secondary Node**:
   - Open **Settings → High Availability (HA)**, enable HA, and select `Secondary`.
   - Enter the Primary node's URL in **Peer Server URL**.
   - Paste the exact same **256-bit Key** and **Witness IPs**, then click **Save HA Settings**.
3. **Verify**:
   - Within seconds, Primary shows **`HA ACTIVE`** (green) and Secondary shows **`STANDBY`** (amber) in the top bar.

### CLI Flags & Environment Variables

| CLI Flag | Environment Variable | Default | Description |
| :--- | :--- | :--- | :--- |
| `-ha-enable` | `TWSNMP_HA_ENABLE` | `false` | Enable Active-Standby HA mode |
| `-ha-node-id` | `TWSNMP_HA_NODE_ID` | auto | Unique node identifier |
| `-ha-priority` | `TWSNMP_HA_PRIORITY` | `primary` | `primary` or `secondary` |
| `-ha-peer` | `TWSNMP_HA_PEER` | empty | Peer TWSNMP NEO base URL (`http`/`https` only; credentials, paths, queries, fragments, and link-local addresses are rejected) |
| `-ha-secret` | `TWSNMP_HA_SECRET` | empty | 256-bit shared secret for HMAC-SHA256 |
| `-ha-allowed-ips` | `TWSNMP_HA_ALLOWED_IPS` | PeerURL IP | Comma-separated allowed peer IPs/CIDRs (`*` for any) |
| `-ha-witness` | `TWSNMP_HA_WITNESS` | monitored nodes | Comma-separated Witness IPs or `host:port` |
| `-ha-heartbeat` | `TWSNMP_HA_HEARTBEAT` | `5` | Heartbeat interval (seconds) |
| `-ha-fail-threshold` | `TWSNMP_HA_FAIL_THRESHOLD` | `3` | Consecutive failures before failover |
| `-ha-sync-interval` | `TWSNMP_HA_SYNC_INTERVAL` | `60` | Standby pull sync interval (seconds) |
| `-ha-sync-parquet` | `TWSNMP_HA_SYNC_PARQUET` | `true` | Replicate Parquet log files |
| `-ha-standby-receiver` | `TWSNMP_HA_STANDBY_RECEIVER` | `silent_drop` | Standby receiver socket mode (`silent_drop` / `close`) |
| `-ha-insecure-tls` | `TWSNMP_HA_INSECURE_TLS` | `false` | Skip TLS verification for self-signed peer certs |

### Network Device Best Practices (SNMP ACL & Dual-Send)

- **SNMP ACLs**: Add **both Primary and Secondary IPs** (plus the VIP if using Keepalived) to your switches/routers' SNMP allowlists.
- **Dual-Send Telemetry**: In L3/cloud environments without a shared L2 VIP, configure routers/collectors (`rsyslog`, `Vector`) to send Syslog/TRAP/NetFlow to **both nodes**. Standby silently drops duplicates while idle and persists immediately upon promotion.

---

## 3. Cloud Deployment Guides (AWS / GCP / Azure)

Public cloud VPCs do not support L2 VRRP multicast VIPs. Instead, place a cloud Load Balancer in front of two multi-AZ/multi-zone instances and point its HTTP health check to **`/api/health?ha=active`**.

> 💡 **Cloud Witness Tip**: Because ICMP is often restricted in cloud VPCs, configure `witness_ips` using **`IP:port` TCP targets** (e.g. `10.0.1.10:443`) on a reachable internal host or service in another subnet/AZ.

### Cloud Service Selection Matrix

| Cloud | Web UI / API / OTel LB | Syslog / TRAP / NetFlow (UDP) | Health Check Probe | Placement |
| :--- | :--- | :--- | :--- | :--- |
| **AWS** | **ALB** or **NLB** | **NLB (UDP/TCP_UDP)** + HTTP health check `/api/health?ha=active`, or **Dual-Send** | `HTTP`, Port `8080`, Path `/api/health?ha=active`, Expect `200` | Multi-AZ (e.g. `az-a` & `az-c`) |
| **GCP** | **Application LB** or **Passthrough NLB** | **Passthrough NLB (UDP)** + HTTP health check, or **Dual-Send** | `HTTP`, Port `8080`, Request path `/api/health?ha=active` | Multi-zone (e.g. `zone-a` & `zone-b`) |
| **Azure** | **Azure Load Balancer (Standard SKU)** or **App Gateway** | **Standard Load Balancer (UDP rule)** + HTTP health probe, or **Dual-Send** | `HTTP`, Port `8080`, Path `/api/health?ha=active`, Interval `5s` | Availability Zones (Zone 1 & Zone 2) |

### AWS (Amazon Web Services)
- Deploy two EC2/ECS instances across two Availability Zones (e.g. `ap-northeast-1a` and `1c`).
- Allow mutual TCP `8080`/`443` between both instances' Security Groups, plus ALB/NLB health-check ingress on port `8080`.
- Configure the ALB/NLB Target Group health check with protocol `HTTP`, port `8080`, path `/api/health?ha=active`, matcher `200`, interval `5s`, threshold `2`.

### GCP (Google Cloud)
- Deploy two Compute Engine VMs across two zones (e.g. `asia-northeast1-a` and `1b`) in unmanaged instance groups.
- Create an HTTP Health Check on port `8080` with request path `/api/health?ha=active` (interval `5s`, unhealthy threshold `2`).
- Allow GCP health-check probe ranges (`35.191.0.0/16`, `130.211.0.0/22`) and mutual peer TCP `8080`/`443` in VPC Firewall rules, then attach the backend to a Passthrough NLB (for TCP+UDP) or Application LB.

### Azure (Microsoft Azure)
- Deploy two VMs (Linux or Windows Service) across **Availability Zone 1** and **Zone 2** in the same VNet.
- Create a **Standard SKU Azure Load Balancer** with an HTTP Health Probe (`Port: 8080`, `Path: /api/health?ha=active`, `Interval: 5s`, `Unhealthy threshold: 2`).
- Attach this probe to both TCP rules (Web/OTel/MQTT) and UDP rules (Syslog/TRAP/NetFlow). Allow `AzureLoadBalancer` tag and mutual peer traffic in NSGs, and use a TCP `IP:port` Witness (e.g. `10.1.0.4:443`).

---

## 4. Local & On-Premises Deployment

Ready-to-use templates are included in `deploy/ha/`.

### Docker Compose + HAProxy (Instant Local Testbed)

```bash
export TWSNMP_HA_SHARED_SECRET=$(openssl rand -hex 32)
docker compose -f deploy/ha/docker-compose.ha.yml up -d
```

- **Unified HA Endpoint (HAProxy)**: `http://localhost:8080`
- **Primary Direct UI**: `http://localhost:18081`
- **Secondary Direct UI**: `http://localhost:18082` (`STANDBY` banner)

Test failover locally:
```bash
docker stop twsnmpneo-primary   # Secondary promotes to ACTIVE in ~15s; http://localhost:8080 keeps working
docker start twsnmpneo-primary  # Rejoins automatically as STANDBY (nopreempt) and syncs latest data
```

### Linux On-Premises L2 LAN (Keepalived + VIP)

1. Install `keepalived` and `curl` on both Linux hosts.
2. Copy `deploy/ha/keepalived/keepalived-primary.conf` and `keepalived-backup.conf` to `/etc/keepalived/keepalived.conf` on each host, adjusting `interface` (e.g. `eth0`) and `virtual_ipaddress`.
3. Start `keepalived` (`sudo systemctl enable --now keepalived`). The VIP automatically follows whichever node returns `200 OK` on `/api/health?ha=active`.

### Windows / macOS Pair (No LB + Dual-Send)

1. Run `twsnmpneo` on both machines (e.g. `twsnmpneo.exe service install -service-auto -datadir C:\twsnmpneo\data -port 8080` on Windows).
2. Configure HA on both Web UIs under **Settings → High Availability (HA)**.
3. Point Syslog/TRAP/NetFlow senders to **both IPs** (Dual-Send). Optionally place Nginx (`deploy/ha/nginx-lb.conf`) or HAProxy (`deploy/ha/haproxy.cfg`) in front for a single Web UI URL.
