---
title: 冗長化（Active-Standby HA）ガイド
layout: default
---

[English (English Manual)](./ha.html) | [マニュアル目次](./index_ja.html) | [ライフサイクルガイド](./lifecycle_ja.html)

# TWSNMP NEO 冗長化（Active-Standby HA）ガイド
## 自律フェイルオーバー・データ同期・クラウド (AWS / GCP / Azure) & ローカル構築手順

TWSNMP NEO は、**OS を問わず（Windows / macOS / Linux / Docker / クラウド）** 動作する **Active-Standby 方式の冗長化（High Availability）機構** を標準搭載しています。
Active ノードが障害でダウンしても、Standby ノードが自動的に監視・通知・ログ収集を引き継ぎ、ネットワーク監視を途切れさせません。

![TWSNMP NEO Active-Standby HA アーキテクチャ](./images/twsnmpneo_ha_infographic.jpg)

---

## 目次
1. [冗長化の仕組み（アーキテクチャ）](#1-冗長化の仕組みアーキテクチャ)
   - [自律連携 ＋ 外部ヘルスチェック追従モデル](#自律連携--外部ヘルスチェック追従モデル)
   - [スプリットブレイン防止と安全機構](#スプリットブレイン防止と安全機構)
   - [データ同期と二重通知の抑止](#データ同期と二重通知の抑止)
2. [具体的な設定方法](#2-具体的な設定方法)
   - [Web UI からの設定手順](#web-ui-からの設定手順)
   - [CLI フラグ & 環境変数リファレンス](#cli-フラグ--環境変数リファレンス)
   - [監視対象機器側の推奨設定（SNMP ACL・Dual-Send）](#監視対象機器側の推奨設定snmp-acl-dual-send)
3. [クラウド環境での構成ガイド（AWS / GCP / Azure）](#3-クラウド環境での構成ガイドaws--gcp--azure)
   - [クラウドサービス選定マトリクス](#クラウドサービス選定マトリクス)
   - [AWS (Amazon Web Services) での構成](#aws-amazon-web-services-での構成)
   - [GCP (Google Cloud) での構成](#gcp-google-cloud-での構成)
   - [Azure (Microsoft Azure) での構成](#azure-microsoft-azure-での構成)
4. [ローカル環境・オンプレミスでの使い方](#4-ローカル環境オンプレミスでの使い方)
   - [Docker Compose + HAProxy で今すぐ試す（ローカル検証）](#docker-compose--haproxy-で今すぐ試すローカル検証)
   - [Linux オンプレミス同一 L2 ネットワーク（Keepalived + VIP）](#linux-オンプレミス同一-l2-ネットワークkeepalived--vip)
   - [Windows / macOS 2台構成（LB なし・Dual-Send）](#windows--macos-2台構成lb-なしdual-send)

---

## 1. 冗長化の仕組み（アーキテクチャ）

### 自律連携 ＋ 外部ヘルスチェック追従モデル

TWSNMP NEO の冗長化は、**「TWSNMP NEO 同士による自律的な死活監視・昇格」** と **「外部ロードバランサ（LB）や Keepalived によるシンプルなヘルスチェック追従」** の組み合わせで構成されています。

1. **ピア間の直接ハートビート & 自律昇格**
   - Active と Standby が定期的に署名付きハートビートを交換します。
   - Active が応答しなくなった場合、Standby 自身が **Active へ自動昇格** し、停止していたポーリング・アラート通知・ログ保存を即座に再開します。
   - そのため、Windows 同士や macOS、別拠点のクラウド間など **Keepalived が使えない環境でも単体でフェイルオーバーが完結** します。

2. **認証不要の LB / VIP 用ヘルスチェック（`GET /api/health?ha=active`）**
   - 外部の LB や Keepalived に対して切替用のパスワードやトークンを渡す必要はありません。
   - 各ノードの `GET /api/health?ha=active` は、**Active 時のみ `200 OK`、Standby 時は `503 Service Unavailable`** を返却します（通常の `GET /api/health` は両系とも `200 OK` を返します）。
   - LB や Keepalived はこの URL を監視するだけで、自動的に Active 側へ通信や仮想 IP（VIP）を向けます。

### スプリットブレイン防止と安全機構

| 安全機構 | 仕組みと効果 |
| :--- | :--- |
| **Witness（証人）疎通チェック** | ハートビート断（既定: 5秒 × 3回 = 15秒）を検知しても、設定された **Witness IP（ゲートウェイやコアルータ等）に疎通できる場合のみ** 昇格します。Standby 側の LAN ケーブル抜けによる誤昇格（二重 Active）を防ぎます。 |
| **二重 Active 自動解消** | 万一ネットワーク分断などで両系が Active になった場合でも、通信復旧時に `Epoch`（世代番号）＞ `Priority`（`primary` > `secondary`）＞ `NodeID` の優先ルールで片方が即座に Standby へ降格します。 |
| **非プリエンプト復帰 (`nopreempt`)** | ダウンしていた旧 Active が復旧して再起動した際、対向がすでに Active であれば **自動的に Standby として起動** し、現 Active から最新データを同期します。障害中に蓄積されたデータの巻き戻りを防ぎます。 |
| **計画切替（Switchover）** | メンテナンス等で役割を入れ替える際は、Web UI の **「手動切替 (Switchover)」** を押すことで、Active のメモリバッファをフラッシュ → Standby へ最終同期 → 安全に役割交代を行います。 |
| **Standby 書き込み保護** | Standby 稼働中の Web UI には上部ヘッダーに **`STANDBY`** バッジが表示され、変更系 API（ノード追加・削除等）は `409 Conflict` でブロックされます。 |
| **HA 相互死活監視アラート** | Active 側は Standby の応答断や同期遅延を常時監視し、異常時はイベントログ（`Type: "ha"`, `Level: "warn"`）と既存通知チャネル（メール・Slack 等）で警告します。 |

### データ同期と二重通知の抑止

- **ピア認証セキュリティ**: ピア間通信（`/api/ha/peer/*`）は共有鍵そのものをネットワークに流さず、**HMAC-SHA256 署名 ＋ タイムスタンプ（±60秒）＋ リプレイ防止 Nonce ＋ 対向 IP 制限** で保護されます。
- **ノード固有設定の分離（`<datadir>/ha.json`）**: 対向 URL や優先度などのローカル設定は `twsnmpneo.db` とは別の `<datadir>/ha.json`（パーミッション `0600`）に保存されるため、DB 同期で上書きされません。
- **同期対象データ**:
  - `twsnmpneo.db`（`bbolt.Tx.CopyFile` によるトランザクション安全なスナップショット）
  - 付帯アセット（`images/`、`extmibs/`、`geoip.mmdb`）
  - フラッシュ済み `logs/<type>/*.parquet` の差分（狭帯域回線向けに ON/OFF 選択可）
  - ※ 大容量・OS 依存のローカル LLM モデル（`models/`, `lib/`）は同期対象外です。
- **二重通知抑止**: 最終通知済みイベント時刻（`lastNotifyTime`）を `bbolt` に永続化しているため、フェイルオーバー昇格時に過去の通知済みアラートが再送されることはありません。
- **Standby 中のレシーバ動作**:
  - `silent_drop`（既定・推奨）: ポートを開けたまま保存をスキップします。Dual-Send 環境でルータに ICMP Port Unreachable を返しません。
  - `close`: レシーバポートを閉鎖します。TCP ポートの開閉で死活を見る LB 向けです。

---

## 2. 具体的な設定方法

### Web UI からの設定手順

![冗長化 (HA) 設定画面](./images/ja/settings_ha.png)

両ノードで同じ共有シークレットを設定し、互いの URL を指定します（`admin` ロールでログインしてください）。

1. **1号機（Primary）の設定**
   - 右上の歯車アイコン（**システム設定**）→ **「冗長化 (HA)」** タブを開きます。
   - **「Active-Standby 冗長化を有効にする」** にチェックを入れます。
   - **ノード優先度**: `Primary (通常時の優先 Active)` を選択します。
   - **対向サーバー URL**: 2号機の URL（例: `http://192.168.1.102:8080` または `https://...`）を入力します。
   - **「256bit鍵を生成」** をクリックし、表示された鍵を **「コピー」** します。
   - **Witness IP**: デフォルトゲートウェイやコアルータ（例: `192.168.1.1`、クラウドでは VPC 内サーバーの `10.0.1.10:443` 等）を入力します。
   - **「HA設定を保存」** をクリックします。

2. **2号機（Secondary）の設定**
   - 同様に **システム設定 → 「冗長化 (HA)」** タブを開きます。
   - **「Active-Standby 冗長化を有効にする」** にチェックを入れます。
   - **ノード優先度**: `Secondary (通常時の待機 Standby)` を選択します。
   - **対向サーバー URL**: 1号機の URL（例: `http://192.168.1.101:8080`）を入力します。
   - **共有シークレット**: 1号機でコピーした 256bit 鍵を貼り付けます。
   - 1号機と同じ **Witness IP** を入力し、**「HA設定を保存」** をクリックします。

3. **動作確認**
   - 数秒後、1号機のヘッダーに **`HA ACTIVE`**（緑）、2号機のヘッダーに **`STANDBY`**（黄）が表示され、「システム」画面の HA ステータスカードで `ONLINE` と最終同期時刻が確認できれば完了です。

---

### CLI フラグ & 環境変数リファレンス

コンテナ起動時や自動化スクリプトからは CLI フラグまたは `TWSNMP_HA_*` 環境変数で直接構成できます（CLI / 環境変数の指定は起動時に `<datadir>/ha.json` へ反映されます）。

| CLI フラグ | 環境変数 | 既定値 | 説明 |
| :--- | :--- | :--- | :--- |
| `-ha-enable` | `TWSNMP_HA_ENABLE` | `false` | HA モードを有効化 (`true` / `false`) |
| `-ha-node-id` | `TWSNMP_HA_NODE_ID` | 自動生成 | ノード識別子（ホスト名＋ランダム文字列） |
| `-ha-priority` | `TWSNMP_HA_PRIORITY` | `primary` | `primary` または `secondary` |
| `-ha-peer` | `TWSNMP_HA_PEER` | なし | 対向 TWSNMP NEO のベース URL（例: `https://10.0.2.10:8080`。`http`/`https` のみ許可、認証情報・パス・クエリ・フラグメント・リンクローカルアドレスは拒否） |
| `-ha-secret` | `TWSNMP_HA_SECRET` | なし | ピア間 HMAC-SHA256 共有鍵（256-bit hex 推奨） |
| `-ha-allowed-ips` | `TWSNMP_HA_ALLOWED_IPS` | PeerURL IP | 許可する対向 IP / CIDR（カンマ区切り、`*` で全許可） |
| `-ha-witness` | `TWSNMP_HA_WITNESS` | 監視ノード | Witness 対象（IP または `host:port` のカンマ区切り） |
| `-ha-heartbeat` | `TWSNMP_HA_HEARTBEAT` | `5` | ハートビート間隔（秒） |
| `-ha-fail-threshold` | `TWSNMP_HA_FAIL_THRESHOLD` | `3` | 自動昇格までの連続失敗回数 |
| `-ha-sync-interval` | `TWSNMP_HA_SYNC_INTERVAL` | `60` | Standby の Pull 同期周期（秒） |
| `-ha-sync-parquet` | `TWSNMP_HA_SYNC_PARQUET` | `true` | Parquet ログの差分同期を行うか |
| `-ha-standby-receiver` | `TWSNMP_HA_STANDBY_RECEIVER` | `silent_drop` | Standby 時のレシーバ動作（`silent_drop` / `close`） |
| `-ha-insecure-tls` | `TWSNMP_HA_INSECURE_TLS` | `false` | 対向ピアが自己署名証明書の場合に検証をスキップ |

---

### 監視対象機器側の推奨設定（SNMP ACL & Dual-Send）

1. **SNMP 許可 IP（ACL）**:
   - スイッチやルータで SNMP 応答先 IP を制限している場合は、**1号機の実 IP・2号機の実 IP**（Keepalived 併用時は **VIP** も含む）をすべて許可リストに登録してください。
2. **Syslog / SNMP TRAP / NetFlow の Dual-Send**:
   - L3 環境やクラウド環境など VIP を使わない構成では、監視対象機器や中継コレクタ（`rsyslog` / `Vector` 等）の送信先に **1号機と2号機の両方** を設定してください。Standby 時は重複保存せず、昇格の瞬間から即座にログを保存できます。

---

## 3. クラウド環境での構成ガイド（AWS / GCP / Azure）

クラウド環境では OS レベルの VRRP（マルチキャスト VIP）が利用できないため、**各クラウドのロードバランサの HTTP ヘルスチェックに `/api/health?ha=active` を指定する構成** が標準かつ最も確実です。

> 💡 **クラウドでの Witness 設定のコツ**: クラウド VPC 内では ICMP Ping がブロックされている場合があるため、`witness_ips` には **`10.0.1.10:443` のように到達可能な `IP:ポート` 形式**（別 AZ の踏み台・DNS・監視対象 TCP ポート等）を指定すると確実に TCP 疎通で判定できます。

### クラウドサービス選定マトリクス

| クラウド | Web UI / API / OTel 用 LB | Syslog / TRAP / NetFlow (UDP) 対策 | ヘルスチェック設定 | 配置推奨 |
| :--- | :--- | :--- | :--- | :--- |
| **AWS** | **ALB** または **NLB** | **NLB (UDP/TCP_UDP リスナー)** ＋ HTTP ヘルスチェック `/api/health?ha=active`、または **Dual-Send** | `HTTP` / Port `8080` / Path `/api/health?ha=active` / Matcher `200` | マルチ AZ（例: `ap-northeast-1a` & `1c`） |
| **GCP** | **Application LB** または **Internal/External Passthrough NLB** | **Passthrough NLB (UDP)** ＋ HTTP ヘルスチェック、または **Dual-Send** | `HTTP` / Port `8080` / Request Path `/api/health?ha=active` | マルチゾーン（例: `asia-northeast1-a` & `b`） |
| **Azure** | **Azure Load Balancer (Standard SKU)** または **App Gateway** | **Standard Load Balancer (UDP 規則)** ＋ HTTP 正常性プローブ、または **Dual-Send** | `HTTP` / Port `8080` / Path `/api/health?ha=active` / 間隔 `5s` | 可用性ゾーン分散（Zone 1 & Zone 2） |

---

### AWS (Amazon Web Services) での構成

1. **EC2 / ECS 配置**:
   - 同一 VPC 内の異なるアベイラビリティゾーン（例: `ap-northeast-1a` と `ap-northeast-1c`）に TWSNMP NEO インスタンスを 1 台ずつ起動します。
   - **セキュリティグループ**:
     - ピア間通信: 2 台のセキュリティグループ間で TCP `8080`（HTTPS の場合は `443`）を相互許可します。
     - LB ヘルスチェック: ALB / NLB からの TCP `8080` を許可します。
     - 監視対象への疎通: ICMP / SNMP (UDP 161) 等のアウトバウンドを許可します。
2. **ターゲットグループ設定（ALB / NLB 共通）**:
   - **プロトコル**: HTTP（HTTPS 運用の場合は HTTPS）
   - **ヘルスチェックパス**: `/api/health?ha=active`
   - **成功コード**: `200`
   - **正常のしきい値**: `2` 回 / **非正常のしきい値**: `2` 回 / **間隔**: `5` 秒
   - NLB で UDP（Syslog `514`, TRAP `162`, NetFlow `2055`）を受ける場合も、ターゲットグループのヘルスチェックプロトコルに `HTTP`・パス `/api/health?ha=active`・ポート `8080` を指定すれば、Active 側のみにトラフィックが流れます。
3. **Witness 設定**:
   - VPC 内の別インスタンスや NAT ゲートウェイ先の安定ホスト（例: `10.0.0.10:443`）を `witness_ips` に設定します。

---

### GCP (Google Cloud) での構成

1. **Compute Engine (GCE) 配置**:
   - リージョン内の異なるゾーン（例: `asia-northeast1-a` と `asia-northeast1-b`）に VM（またはコンテナ最適化 OS）を 2 台作成し、それぞれ非マネージドインスタンスグループに割り当てます。
2. **ヘルスチェック作成**:
   - プロトコル: `HTTP`
   - ポート: `8080`
   - リクエストパス: `/api/health?ha=active`
   - チェック間隔: `5秒` / 正常しきい値: `1` / 異常しきい値: `2`
3. **ロードバランサ & ファイアウォール**:
   - **VPC ファイアウォール**: GCP ヘルスチェックプローブ元 IP 帯（`35.191.0.0/16`, `130.211.0.0/22`）から TCP `8080` への Ingress、および 2 台間の相互 TCP `8080`（または `443`）を許可します。
   - **Passthrough NLB**（TCP/UDP 両対応）または **Application Load Balancer**（Web UI の HTTPS 終端向け）に上記ヘルスチェックを紐づけます。
   - 注意: オンプレ機器から VPN/Interconnect 経由で Syslog/TRAP を送る場合は、機器側で両 VM の内部 IP へ Dual-Send するか、Internal Passthrough NLB の VIP を送信先にします。

---

### Azure (Microsoft Azure) での構成

1. **VM 配置**:
   - 同一 VNet 内の **Availability Zone 1** と **Zone 2** に Linux/Windows VM を配置します（OS を問わず動作するため、Windows Server サービス版でもそのまま構築できます）。
2. **Azure Load Balancer (Standard SKU) の構成**:
   - **バックエンドプール**: 2 台の VM を登録。
   - **正常性プローブ (Health Probe)**:
     - プロトコル: `HTTP`
     - ポート: `8080`
     - パス: `/api/health?ha=active`
     - 間隔: `5` 秒 / 非正常しきい値: `2`
   - **負荷分散規則**:
     - TCP `8080` / `443`（Web UI・API・OTel）および UDP `514` / `162` / `2055`（Syslog・TRAP・NetFlow）の規則に、上記の HTTP 正常性プローブを割り当てます。
     - Active のみが `200 OK` を返すため、すべての通信が自動的に Active 側へ誘導されます。
3. **NSG（ネットワークセキュリティグループ）と Witness**:
   - NSG で `AzureLoadBalancer` サービスタグからの TCP `8080`、および 2 台間の相互 TCP `8080`/`443` を許可します。
   - Azure 環境では外部 ICMP が制限されることが多いため、`witness_ips` には VNet 内の到達可能な **TCP ポート**（例: `10.1.0.4:443` や社内 DNS `10.1.0.5:53`）を指定することを推奨します。

---

## 4. ローカル環境・オンプレミスでの使い方

リポジトリの `deploy/ha/` ディレクトリに、すぐに使える構成テンプレート一式を同梱しています。

### Docker Compose + HAProxy で今すぐ試す（ローカル検証）

お手元の PC（macOS / Windows / Linux）で Docker さえあれば、1 コマンドで「Primary + Secondary + HAProxy LB」の 2 台冗長構成を起動してフェイルオーバーを体験できます。

```bash
# ランダムな 256-bit 共有鍵を生成して 2台構成 + HAProxy を起動
export TWSNMP_HA_SHARED_SECRET=$(openssl rand -hex 32)
docker compose -f deploy/ha/docker-compose.ha.yml up -d
```

- **統合アクセス URL（HAProxy）**: `http://localhost:8080`（自動的に現在 `ACTIVE` なノードへ接続）
- **1号機 直接確認**: `http://localhost:18081`
- **2号機 直接確認**: `http://localhost:18082`（`STANDBY` バッジ表示）

**フェイルオーバー動作テスト**:
```bash
# 1. Primary を強制停止してダウンを模擬
docker stop twsnmpneo-primary

# 2. 約 15 秒後、Secondary が自動で ACTIVE に昇格し、http://localhost:8080 が継続利用できることを確認
docker logs -f twsnmpneo-secondary

# 3. Primary を再起動（nopreempt により自動的に STANDBY として復帰・同期）
docker start twsnmpneo-primary
```

---

### Linux オンプレミス同一 L2 ネットワーク（Keepalived + VIP）

同一 LAN セグメント内の Linux サーバー 2 台であれば、**Keepalived (VRRP)** で仮想 IP（VIP）を管理する構成が最適です。Web UI、Syslog、SNMP TRAP、NetFlow、MQTT (`twagentneo`) のすべてを単一の VIP で透過的に引き継げます。

1. 両サーバーに `twsnmpneo`（サービス登録推奨）と `keepalived` をインストールします。
   ```bash
   sudo apt-get install -y keepalived curl   # Ubuntu / Debian の例
   ```
2. 同梱テンプレートをコピーし、インターフェース名（例: `eth0`）と VIP（例: `192.168.1.100/24`）を環境に合わせて編集します。
   - Primary 側: `deploy/ha/keepalived/keepalived-primary.conf` → `/etc/keepalived/keepalived.conf`
   - Secondary 側: `deploy/ha/keepalived/keepalived-backup.conf` → `/etc/keepalived/keepalived.conf`
3. 両サーバーで Keepalived を起動します。
   ```bash
   sudo systemctl enable --now keepalived
   ```
   > ℹ️ テンプレートの `keepalived.conf` にはすでに `nopreempt` と `/usr/bin/curl -fsS http://127.0.0.1:8080/api/health?ha=active` チェックが組み込まれているため、TWSNMP NEO の役割切り替えと VIP の移動が完全に連動します。

---

### Windows / macOS 2台構成（LB なし・Dual-Send）

Keepalived やロードバランサを用意できないオフィス内 LAN の Windows Server 2 台、または macOS 2 台でも冗長化できます。

1. それぞれのマシンで `twsnmpneo` を起動します（Windows ではサービス登録を推奨）。
   ```powershell
   # Windows サービス登録の例
   .\twsnmpneo.exe service install -service-auto -datadir C:\twsnmpneo\data -port 8080
   .\twsnmpneo.exe service start
   ```
2. 両マシンの Web UI（`http://<1号機IP>:8080` と `http://<2号機IP>:8080`）から **システム設定 → 冗長化 (HA)** を設定します。
3. **監視・通知の引き継ぎ**:
   - 1号機がダウンすると、約 15 秒で 2号機が自動的に Active へ昇格し、すべてのポーリング監視とメール/Slack 障害通知を継続します。
   - Syslog や SNMP TRAP を受信している場合は、送信元機器に **1号機と 2号機の両方の IP** を設定してください（Standby 待機中は `silent_drop` で保存をスキップし、昇格と同時に保存を開始します）。
4. ブラウザのアクセス先を 1 つにまとめたい場合は、既存の社内 Nginx / HAProxy に `deploy/ha/nginx-lb.conf` や `deploy/ha/haproxy.cfg` を適用してください。
