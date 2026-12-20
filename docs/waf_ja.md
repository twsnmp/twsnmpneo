---
title: 組み込み WAF（Coraza WAF）ガイド
layout: default
---

[English (English Manual)](./waf.html) | [マニュアル目次](./index_ja.html) | [冗長化 (HA)](./ha_ja.html)

# TWSNMP NEO 組み込み WAF（Coraza WAF）ガイド
## Pure Go 組み込み Web Application Firewall・誤検知対策・Parquet ログ分析 & AI 異常検知

TWSNMP NEO は、**OWASP Coraza v3** と **OWASP Core Rule Set (CRS) v4** を Pure Go（CGO 不要）で統合した **組み込み Web Application Firewall（WAF）** を標準搭載しています。
リバースプロキシや外部 WAF を別途構築することなく、TWSNMP NEO の Web UI および REST API に対する SQLi・XSS・パストラバーサル・コマンドインジェクション等の Web 攻撃をリアルタイムに検知・ブロックできます。

![TWSNMP NEO 組み込み Coraza WAF アーキテクチャ](./images/twsnmpneo_waf_infographic.jpg)

---

## 目次
1. [概要とアーキテクチャ](#1-概要とアーキテクチャ)
   - [3 段階の動作モードと未使用時オーバーヘッドゼロ](#3-段階の動作モードと未使用時オーバーヘッドゼロ)
   - [検査対象とファストパス除外・安全なボディ復元](#検査対象とファストパス除外安全なボディ復元)
2. [誤検知対策と IP 偽装防止](#2-誤検知対策と-ip-偽装防止)
   - [TWSNMP プリセット（ApplyTWSNMPPreset）](#twsnmp-プリセットapplytwsnmppreset)
   - [TrustedProxies による IP 偽装防止と AllowedIPs](#trustedproxies-による-ip-偽装防止と-allowedips)
   - [パス除外とルール無効化](#パス除外とルール無効化)
3. [設定方法](#3-設定方法)
   - [Web UI からの設定手順（管理者専用）](#web-ui-からの設定手順管理者専用)
   - [CLI フラグ & 環境変数リファレンス](#cli-フラグ--環境変数リファレンス)
   - [REST API リファレンス](#rest-api-リファレンス)
   - [冗長化（HA）環境での動作](#冗長化ha環境での動作)
4. [ログ分析・ポーリング監視・AI 異常検知](#4-ログ分析ポーリング監視ai-異常検知)
   - [Apache Parquet ログ永続化と WAF 分析画面](#apache-parquet-ログ永続化と-waf-分析画面)
   - [組み込み WAF ポーリング（stats / log）と AI 異常検知](#組み込み-waf-ポーリングstats--logと-ai-異常検知)

---

## 1. 概要とアーキテクチャ

### 3 段階の動作モードと未使用時オーバーヘッドゼロ

組み込み WAF（`backend/internal/waf`）は、運用フェーズや要件に応じて以下の 3 つの動作モードを動的に切り替えられます。

| モード | Coraza ディレクティブ | 動作と特徴 |
| :--- | :--- | :--- |
| **`off`（既定）** | （エンジン未コンパイル） | Coraza エンジンおよび CRS ルールセットをコンパイルしないため、**起動時間・メモリ消費ともにオーバーヘッドゼロ**で動作します。 |
| **`detection`** | `SecRuleEngine DetectionOnly` | 攻撃や不審なリクエストを検知してログに記録しますが、通信はブロックしません。本番導入前のチューニング（誤検知確認）に最適です。 |
| **`on`** | `SecRuleEngine On` | 異常スコアがしきい値（`InboundAnomalyThreshold`）以上に達したリクエストを即座にブロックします（API 系は JSON `403`、その他は `403 Forbidden - Blocked by WAF` を返却）。 |

設定変更時は、バックグラウンドで新しい Coraza WAF インスタンスをドライランコンパイルしてからアトミックにスワップするため、ルール構文エラー時に既存の設定が破壊されることはありません。

### 検査対象とファストパス除外・安全なボディ復元

WAF ミドルウェアはメインの Echo Web/API サーバーを保護します（PKI 専用 HTTP/EST/ACME サーバーおよび OpenTelemetry レシーバは対象外です）。

* **ファストパス除外**: パフォーマンス維持とプロトコル互換性のため、以下の通信は WAF 検査をバイパスします。
  * 静的 SPA アセット（`.js`, `.css`, `.png`, `.svg`, `.woff2` 等の `GET`/`HEAD` リクエスト）
  * WebSocket 接続（`Upgrade: websocket`）
  * ACME HTTP-01 チャレンジ（`/.well-known/acme-challenge/`）
  * HMAC 認証済み HA ピア同期通信（`/api/ha/peer/*`）
* **安全なボディ復元**: `MaxRequestBodyKB`（既定 `1024` KB、範囲 `64`〜`16384` KB）の上限内でリクエストボディを検査した後、`io.MultiReader` を用いて `req.Body` を完全に差し戻します。これにより、後続の JSON バインドやマルチパートファイルアップロード処理が EOF で失敗することはありません。

---

## 2. 誤検知対策と IP 偽装防止

### TWSNMP プリセット（ApplyTWSNMPPreset）

ネットワーク管理システム特有の正規操作による誤検知を防ぐため、`ApplyTWSNMPPreset`（既定 `true`）が用意されています。

1. **認証済み運用 API のボディ検査スキップ**:
   有効な JWT（`Authorization: Bearer` またはセッション Cookie）で認証済みのリクエストに限り、以下の運用系ルートおよび `multipart/form-data` のリクエストボディ検査をスキップします（ヘッダ・URI・クエリ検査は引き続き実行されます。また、未認証リクエストはスキップされません）。
   * `/api/ai/`, `/api/pollings`, `/api/logs/`, `/api/otel/`, `/api/tools/`, `/api/mib/`, `/api/conf/`, `/api/system/backup`, `/api/import/`, `/api/mcp`
2. **管理画面向け CRS ルールの調整**:
   * **CRS `920350`**: IP アドレス直指定の `Host` ヘッダ（例: `http://192.168.1.10:8080`）を許可します。
   * **CRS `911100`**: REST API で使用する `PUT` / `DELETE` / `PATCH` メソッドを許可します。

### TrustedProxies による IP 偽装防止と AllowedIPs

* **`TrustedProxies`（CIDR リスト）**: リバースプロキシ（Nginx / Envoy / ALB 等）配下で運用する場合に指定します。接続元が `TrustedProxies` に一致する場合のみ、`X-Forwarded-For`（末尾から走査して最初の非信頼 IP を採用）または `X-Real-IP` からクライアント IP を抽出します。**未設定時は常に `RemoteAddr` を採用**するため、悪意あるクライアントによるヘッダ偽装（IP スプーフィング）を防止できます。
* **`AllowedIPs`（CIDR リスト）**: 信頼された送信元 IP/CIDR を登録すると、WAF 検査をバイパスします（`TrustedProxies` 検証後のクライアント IP で判定されます）。

### パス除外とルール無効化

* **`ExcludedPaths`**: 完全一致または末尾 `/` 付きの前方一致プレフィックスで、特定の URI パスを WAF 検査から除外できます（`//` や `/\` で始まる不正なパスは拒否されます）。
* **`DisabledRuleIDs`**: 特定の OWASP CRS ルール ID（例: `942100` 等）を `SecRuleRemoveById` で無効化できます。WAF 分析画面から検知ログを確認しつつ、ワンクリックでルールを無効化することも可能です。

---

## 3. 設定方法

### Web UI からの設定手順（管理者専用）

![組み込み WAF (Coraza WAF) 設定画面](./images/ja/settings_waf.png)

1. `admin` 権限ユーザーでログインし、システム設定モーダル内の **「WAF (セキュリティ)」** タブを開きます。
2. **動作モード**（`off` / `detection` / `on`）、**Paranoia Level**（`1`〜`4`、既定 `1`）、**異常スコアしきい値**（`InboundAnomalyThreshold`、既定 `5`）を設定します。
3. 必要に応じて **最大ボディ検査サイズ (KB)**、**TWSNMP プリセット**、**信頼プロキシ (TrustedProxies)**、**許可 IP (AllowedIPs)**、**除外パス (ExcludedPaths)**、**無効化ルール ID**、**ログ記録レート制限 (件/分、既定 `30`、`0` で無制限)** を設定して保存します。

### CLI フラグ & 環境変数リファレンス

コンテナ起動時やコマンドラインから WAF の初期モードや信頼プロキシを上書き指定できます。

| CLI フラグ | 環境変数 | 説明 |
| :--- | :--- | :--- |
| `-waf-mode` | `TWSNMP_WAF_MODE` | 組み込み Coraza WAF の動作モード（`off`, `detection`, `on`）を指定します。 |
| `-waf-trusted-proxies` | `TWSNMP_WAF_TRUSTED_PROXIES` | クライアント IP 抽出時に信頼するプロキシ IP / CIDR をカンマ区切りで指定します。 |

```bash
# 例: DetectionOnly モードかつローカルプロキシを信頼して起動
./twsnmpneo -waf-mode detection -waf-trusted-proxies "127.0.0.1/32,10.0.0.0/8"
```

### REST API リファレンス

| メソッド & パス | 権限 | 説明 |
| :--- | :--- | :--- |
| `GET /api/waf/status` | 認証ユーザー | WAF の稼働状態・動作モード・検査数・検知数・ブロック数等のランタイム統計を取得します。 |
| `GET /api/waf/config` | `admin` | 現在の `WAFConfEnt` 設定、直近の最大 50 件のサマリイベント、およびステータスを取得します。 |
| `POST /api/waf/config` | `admin` | 設定を検証・ドライランコンパイルした上で即時反映し、bbolt に永続化します。 |
| `POST /api/waf/stats/reset` | `admin` | ランタイム統計カウンタおよび直近イベントのリングバッファをリセットします。 |
| `POST /api/waf/rules/disable` | `admin` | 指定した `rule_id` を `DisabledRuleIDs` に追加して即時再コンパイル・保存します。 |

### 冗長化（HA）環境での動作

WAF 設定（`WAFConfEnt`）は通常のマップ設定（`MapConfEnt`）から分離して bbolt（`config/wafConf`）に保存されます。
これにより `admin` ユーザーのみが設定変更できるよう権限を分離しつつ、HA 構成におけるデータベースレプリケーションの対象となり、**Standby ノードの Active 昇格時にも自動的に最新設定で WAF がリロード**されます。また、Standby 読み取り専用状態では Parquet への重複ログ書き込みを抑止します。

---

## 4. ログ分析・ポーリング監視・AI 異常検知

### Apache Parquet ログ永続化と統合ログビュー・WAF レポート

![WAF ログ検索画面](./images/ja/log_waf.png)

WAF が攻撃や不審なアクセスを検知・ブロックすると、1 リクエストあたり最大 1 件のイベントに集約され、以下の 2 系統に記録されます。

1. **インメモリリングバッファ**: 最新 50 件（`datastore.GetLoc` で解決した送信元 IP の GeoIP 位置情報 `src_loc` を含む）を保持し、`GET /api/waf/config` から取得できます。
2. **Apache Parquet ストレージ（`type: "waf"`）**: `<datadir>/logs/waf/*.parquet` に永続化されます（`EventLog` 用 bbolt を圧迫しません）。ログ洪水によるディスク圧迫を防ぐため、`RateLimitPerMin`（既定: 毎分 30 件、`0` で制限なし）によるレート制限を備えています。

統合ログビューの **WAF タブ** では、標準の検索・フィルタモーダル（アクション `blocked` / `detected`、送信元 IP、URI、ルール ID）による絞り込みや CSV エクスポートが可能です。さらに「レポート」ボタンから専用の **WAF レポートモーダル** を開くと、時系列検知チャート、ルール別集計（ワンクリックでの誤検知ルール無効化）、GeoIP 位置情報付きの送信元 IP ランキング、**国別集計 (GeoIP)** チャート/テーブル、**GeoIP マップ**（MapLibre GL）、および AI 診断を利用できます。

![WAF レポートモーダル](./images/ja/log_report_waf.png)

![WAF レポートモーダル - 国別集計 (GeoIP)](./images/ja/log_report_waf_country.png)

![WAF レポートモーダル - GeoIP マップ](./images/ja/log_report_waf_map.png)

### 組み込み WAF ポーリング（stats / log）と AI 異常検知

ポーリング種別 **`waf`** を使用すると、WAF の統計やログを他のネットワーク監視項目と同様に定期監視し、アラート通知や AI 異常検知と連携できます。

* **`stats` モード（既定）**: ランタイムカウンタの区間差分および稼働状態を評価します。
  * 利用可能な主要変数: `mode`, `active` (`1` or `0`), `checked_delta`, `detected_delta`, `blocked_delta`, `rate_limited_drops_delta`, `total_events_delta`, `checked_ps`, `detected_ps`, `blocked_ps`
* **`log`（または `count`）モード**: Parquet の `waf` ログをポーリング間隔ごとに集計して評価します。
  * `Params` フィルタ: `action=blocked`, `ip=...`, `rule=...`, `uri=...` および正規表現 `Filter` に対応
  * 利用可能な主要変数: `count`, `detected`, `blocked`, `unique_ips`, `unique_rules`, `unique_uris`

#### 組み込みポーリングテンプレート（日本語）

| テンプレート名 | モード | 判定スクリプト例 | 用途 |
| :--- | :--- | :--- | :--- |
| **WAF 検知・ブロック監視** | `stats` | `detected_delta == 0 && blocked_delta == 0` | 区間内の検知数・ブロック数の発生を監視 |
| **WAF トラフィック・ブロック AI異常検知** | `stats` | `blocked_delta < 10` | Isolation Forest（`checked_delta,detected_delta,blocked_delta`）で急増を AI 検知 |
| **WAF 稼働状態監視** | `stats` | `active == 1` | 組み込み WAF が有効（`detection` または `on`）で稼働しているかを監視 |
| **WAF ブロックログ集計監視** | `log` | `blocked < 5` | Parquet の `action=blocked` ログを区間集計してしきい値監視 |
