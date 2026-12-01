# TWSNMP NEO Active-Standby High Availability (HA) Guide

## 概要 / Overview

TWSNMP NEO は OS 非依存（Windows / macOS / Linux / Docker / Cloud）で動作する自律型 Active-Standby 冗長化機構を内蔵しています。

1. **自律昇格 & Witness スプリットブレイン防止**:
   - Active ⇔ Standby 間でリプレイ防止付き HMAC-SHA256 署名ハートビートとデータ差分同期（`bbolt` スナップショット + アセット + Parquet ログ）を実行します。
   - Active 応答断を検知した際、Witness IP（ゲートウェイやコアルータ、未設定時は登録済み監視対象ノード）に疎通できる場合のみ自動昇格します。
2. **外部 LB / Keepalived とのゼロ認証連携 (`GET /api/health?ha=active`)**:
   - Active 稼働時は `200 OK`、Standby 待機時は `503 Service Unavailable` を返します。
   - クラウド LB（AWS ALB/NLB, GCP, Azure）、HAProxy、Keepalived 等は、**切替用の認証情報を一切持たずにこの URL をヘルスチェックするだけで自動的に Active 系へ通信・VIP を誘導**できます。
3. **非プリエンプト復帰 (`nopreempt`) と手動 Switchover**:
   - 障害から復旧して再起動した旧 Active は、対向がすでに Active 稼働中であれば自動的に Standby として起動・同期するため、データの巻き戻しが起きません。
   - 役割を戻したい場合は Web UI の **「手動切替 (Switchover)」** ボタンから無停止で入れ替えできます。

---

## 構成パターン別の推奨ガイド

### 1. Docker Compose + HAProxy（ローカル検証・コンテナ本番）
30秒で 2台構成＋自動 LB 切替を起動できます。

```bash
export TWSNMP_HA_SHARED_SECRET=$(openssl rand -hex 32)
docker compose -f deploy/ha/docker-compose.ha.yml up -d
```

- 統合エンドポイント: `http://localhost:8080`（HAProxy が現在 `ACTIVE` のノードへ自動転送）
- 1号機 直接確認: `http://localhost:18081`
- 2号機 直接確認: `http://localhost:18082`（`STANDBY` バナー表示・読み取り専用）

### 2. Windows / macOS / L3 別拠点環境（VIP なし構成）
1. 1号機・2号機それぞれの Web UI「システム設定 → 冗長化 (HA)」を開く。
2. 1号機で **「256bit鍵を生成」→「コピー」** し、1号機を `Primary`、2号機を `Secondary` として互いの URL と同じ共有鍵を設定して保存。
3. **Syslog / SNMP TRAP / NetFlow の欠損防止（Dual-Send）**:
   - ルータやスイッチの送信先に **1号機 IP と 2号機 IP の両方** を登録してください。
   - Standby 側は既定の `silent_drop` モードにより待機中は保存をスキップして重複を防ぎ、昇格した瞬間に保存を開始します。
4. Web UI のアクセスを単一 URL にまとめたい場合は、`haproxy.cfg` やクラウド LB のヘルスチェック先に `/api/health?ha=active` を指定します。

### 3. Linux オンプレミス同一 L2 サブネット（Keepalived VRRP VIP）
- `keepalived/keepalived-primary.conf` と `keepalived-backup.conf` を各ホストの `/etc/keepalived/keepalived.conf` に配置してください。
- Web UI・Syslog・SNMP TRAP・NetFlow・MQTT (`twagentneo`) のすべてを単一の仮想 IP（VIP）で透過的に引き継げます。
- **SNMP ACL のヒント**: 監視対象スイッチ側で SNMP 許可 IP を制限している場合は、**Active 実 IP・Standby 実 IP・VIP の 3 つ** を許可リストに入れておくと最も確実です。
