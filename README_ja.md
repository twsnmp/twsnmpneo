# TWSNMP NEO

[English (英語版はこちら)](README.md)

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

**TWSNMP NEO** は、コンテナ型ネットワーク管理ソフトウェア「TWSNMP FC」およびデスクトップ版「TWSNMP FK」の後継・統合エディションとなる次世代ネットワーク管理システム（NMS）です。最新のWeb技術とAI連携、Apache Parquet による超高速ログ基盤を備え、Webブラウザから直感的にネットワーク全体を可視化・監視できます。

![TWSNMP NEO メイン画面](docs/images/ja/readme_hero_banner.png)

---

## ドキュメント（GitHub Pages）

* **[はじめての TWSNMP NEO（日本語マニュアル）](https://twsnmp.github.io/twsnmpneo/index_ja.html)**
* **[ライフサイクル（リリース・導入・自動更新）ガイド](https://twsnmp.github.io/twsnmpneo/lifecycle_ja.html)**
* **[冗長化（Active-Standby HA）ガイド](https://twsnmp.github.io/twsnmpneo/ha_ja.html)**
* **[組み込み WAF（Coraza WAF）ガイド](https://twsnmp.github.io/twsnmpneo/waf_ja.html)**
* **[English Manual (英語マニュアル)](https://twsnmp.github.io/twsnmpneo/)**
* **[MCP サーバー仕様・連携ガイド](https://twsnmp.github.io/twsnmpneo/mcp_ja.html)**
* **[AI プロンプト・診断ガイド](https://twsnmp.github.io/twsnmpneo/prompt_ja.html)**

---

## 主な特徴と機能

### 1. モダンWeb & 3D ビジュアライゼーション
- **p5.js マップキャンバス & 実機パネル表示**: ノードアイコン（MDIフォント/カスタム画像）、SW-HUBネットワークポートパネル（LED点灯・折り返し表示に加え、12ベンダー35機種以上の組み込みカタログ・SNMP `sysObjectID` 自動マッチング・カスタム筐体キャリブレーションを備えた**実機パネル表示モード**に対応）、トラフィックに応じた線の太さ・パケットフローアニメーション、交差最小化＆VLANクラスタ自動レイアウト、全11種の描画アイテム（KPIカード、スパークライン、ゲージ、形状、画像）。
- **ネットワーク構成図（`nwdiag`）レポート & PlantUML エクスポート**: サブネットバスバー・VLANグルーピング・マルチホームルーター橋渡し・リーフ集約に対応したインタラクティブ SVG 構成図（パン/ズーム、サブネット名/色/順序カスタマイズ、SVG/PNG 出力）および PlantUML `nwdiag` コードエクスポート。
- **MapLibre GIS 位置情報マップ**: 国土地理院・OpenStreetMap・OpenFreeMap 等の地図タイル上にノードを配置し、広域拠点網の地理的物理配置・ノード間接続ライン（リンクオーバーレイ）・リアルタイム稼働状態を監視。未配置ノード配置、マーカードラッグ＆ドロップ、表示位置保存に対応。
- **ネットワークレポート & 3D 仮想ハードウェアパネル（`vpanel`）**: ネットワーク（SW-HUB）のダブルクリックで左サイドバータブ式のネットワークレポート（概要、ライブポートメトリクス付き 3D VPanel、FDB トポロジーグラフ/テーブル＋AI解説）を表示。WebGL による 3D スイッチングハブ描画（RJ45 ポート、Link/1Gbps+/POWER LED、マウス回転・自動回転）にも対応。
- **Apache ECharts 分析チャート**: レスポンス推移、トラフィック量、IPAMヒートマップ、各種ログの時系列・ヒストグラム分析。
- **ポーリング詳細 & 時系列統計分析**: 9タブ構成の横長モーダル（ダウンタイム/SLA、ポーリングログ履歴、Raw/時間別時系列＋線形回帰予測、ヒストグラム・基本統計量、QQプロット、LOESS STL分解、`gonum` FFT周期解析、AIレポート）による高度なポーリング深掘り分析。
- **ポーリング相関分析 & `tensai` ML**: 自動発見（$N:N$ / $1:N$ 力学相関ネットワーク図・ランキング）およびペア比較において、統計5手法（Pearson, Spearman, Kendall, 相互相関, 距離相関）と `tensai` 機械学習3手法（MLP・LSTM・kNNレジーム分類）による相関可視化とAI解説に対応。
- **公開ダッシュボード & 外部埋め込み (Public Dashboard)**: トークン認証による安全な公開画面（`/dashboard/:key`）。複数アイテム（マップ、ポーリング）の自動ローテーション、5段階状態（HIGH/LOW/WARN/REPAIR/NORMAL）の均等グリッドKPIカード、ヘッダー言語切替ボタンによる日英バイリンガル対応（i18n）、TVドラマ風緊急警報画面（Drama Alert Overlay）と電子警告音、および Wiki/社内ポータル向け iframe 埋め込みに対応。

### 2. Apache Parquet による大容量・超高速ログストレージ
- **Syslog、SNMP TRAP、NetFlow v5/v9/IPFIX、sFlow v5、ARP Watch、WAF、OpenTelemetry、MQTT、ポーリング時系列ログ**を列指向圧縮フォーマット（Parquet）で効率的に保存。
- **カテゴリ別最適化ログレポート & Syslog AI/Sigma 分析**: Syslog、SNMP TRAP、NetFlow、sFlow（Flow/Counter）、ARP Watch、WAF の各ログ種別に最適化された専用レポートモーダル（3D表示、FFT周期解析、GeoIPマップ、共通 AI 診断タブ）を搭載。さらに Syslog レポートでは **TF-IDF / 単語数ベクトル化 + `tensai` 機械学習（Isolation Forest / LOF / kNN / Z-Score）による異常ログ検知** および **組み込み Sigma ルールパック（Linux / Windows / Network / Web / Wazuh 互換等）による脅威・コンプライアンス自動検知・相関評価** を実行できます。
- 1万件単位の高速クエリ、複合条件フィルタ、および容量・日数指定による安全な自動ローテーション。
- **独立したログ保持期間ポリシー**: bbolt（イベントログ）とParquet（受信ログ）の保存日数を個別に設定し、バックグラウンドで安全に自動パージ。
- **高速検索 & Parquet コンパクション**: bbolt のインメモリキャッシュ＆遅延バッチフラッシュ、Parquet のタイムスタンプ高速フィルタリング、行数キャッシュによる並列件数スキャン、およびバックグラウンドファイル自動結合（コンパクション）による高速化。
- **Syslog プローブタグ柔軟解析 & DNS 逆引きキャッシュ**: 各種プローブログ（`twpcap`, `twWifiScan`, `twBlueScan`, `twwinlog`, `twagentneo` 等）のタグを自動判別・正規化し、レポート集計時は未登録ノードのホスト名を DNS 逆引きキャッシュで高速解決。

### 3. ネイティブ AI & 内蔵 MCP (Model Context Protocol) サーバー
- **Streamable HTTP MCP サーバー (`/api/mcp`)**: 48種の運用・診断ツール（ノード/ライン/ポーリング CRUD、NetJSON トポロジー・スナップショット差分取得、マルチレイヤー候補リンク探索・承認、即時チェック、NetFlow 検索、AI 異常検知スコア、ポーリング相関分析、OTel メトリクス/トレース、各種レポート、センサー種別フィルタ等）と32種のプロンプトテンプレートを AI エージェント（Cursor, Claude Desktop, Antigravity など）に提供（セキュリティ強化のため初期状態では無効、JWT `auth` モードがデフォルト）。
- **マルチLLMエンジン (`tensai` v0.0.37+)**: Gemini（デフォルト `gemini-3.5-flash-lite`、429/5xx 一時エラーに対する指数バックオフ自動リトライ・思考パート除外対応）、OpenAI, Claude, ローカル Ollama およびカスタム OpenAI 互換プロバイダー（Base URL 指定対応）への接続、思考モデル（Thinking models）対応、タイムアウト延長（15分）、WebGPU オフライン推論、および Pure-Go ModernBERT テキスト埋め込み（`Ruri v3` 等）に対応。定期日報の AI 要約生成でも一時的な LLM エラー時に自動リトライを行います。
- **ワンクリック AI 診断**: イベントログの原因分析、全レポート画面（Syslog, TRAP, NetFlow, IP, ARP, Sensor, MQTT, OTel 等）での統計データAI診断（Markdown表示、WAITアニメーション）、ノード健全性診断。
- **OTel APM & AI/LLM ポーリング**: OTel メトリック集計・トレースエラー率/P95レイテンシ・ハートビート監視ポーリング、OTelView からのワンクリックポーリング作成、HTTP ポーリングによる OpenAI 互換 / Ollama API の死活・RTT・モデル数監視。

### 4. TWAgent & AI セキュリティ監査 (`twagentneo` 連携)
- **マルチプロトコル自動受信**: 事前設定不要で、MQTT・Syslog (RFC 5424)・SNMP TRAP 経由で受信した `twagentneo` のテレメトリ、アラート、FIM、SCAログを自動解析・分類。
- **エージェントインベントリ & リアルタイム監視**: 稼働状態（LWT / ハートビート）、OS情報、CPU・メモリ・ディスク・ネットワークレートのリアルタイム表示、およびマップへのワンクリックノード/推奨ポーリング自動登録。
- **AI セキュリティ & コンプライアンスアラート**: Sigma ルール検知とローカル LLM (`tensai`) 判定による真の脅威判定（`IsThreat: YES/NO`）、日本語サマリー・対処手順提示。
- **ファイル整合性監視 (FIM)**: ファイルの作成・変更・削除・パーミッション変更（SHA256ハッシュ付き）のリアルタイム追跡。
- **セキュリティ設定診断 (SCA)**: CIS ベンチマークに準拠したパーミッション、残留ファイル、平文クレデンシャル、サービス構成等の監査結果とマスク済みエビデンス・是正勧告の集計。
- **プロセス別外向きTCP接続**: プロセスごとの通信先IP、サービス種別、GeoIP国別情報と偏差スコアによる異常通信判定。

### 5. 充実したプロトコルレシーバー & 診断機能
- **Syslog**: UDP, TCP, TLS (RFC 3164 / RFC 5424)
- **SNMP TRAP**: v1, v2c, v3（MIB OID名前解決および SNMPv3 トラップデコード対応）
- **動的レシーバー管理**: レシーバー設定変更時にサービス全体を再起動することなく、対象デーモンを動的にリロード・再起動。
- **フロー監視**: NetFlow v5/v9/IPFIX, sFlow v5（Flow/Counterサンプル）, Fumble異常通信検知
- **ARP監視**: IP-MAC対応関係の変更・競合・新規検知
- **OpenTelemetry**: OTel OTLP gRPC/HTTP レシーバーおよびレポート分析（初期状態では無効、設定画面から有効化可能）
- **MQTT ブローカー & クライアント**: IoTセンサー監視・トピック統計レポート
- **地球環境・災害・宇宙天気オープンAPI監視 (`env`)**: 地震・落雷・太陽フレア/Kp指数・Open-Meteo気象などのオープンAPI監視と `earthEnv` 統合レポート
- **オンデマンドレポート高速化**: カテゴリ別遅延読み込み（Lazy-load）とParquetクエリ時の時間範囲プルーニングによる高速レスポンス
- **内蔵 PKI & TLS 管理**: Root CA構築、ブラウザ内CSR作成、証明書発行、CRL / OCSP / SCEP / ACME サーバー、および自身の HTTPS 運用を自動化する ACME 自動更新クライアント（lego 統合）
- **診断ツール・一括編集**: リアルタイムPing (ICMP/UDP)、Smokeping、MTR（1:1 チャート/テーブル表示）、3D レイテンシ解析・AI解説、MIBブラウザ / MIBツリー、gNMI（列幅調整・検索・ページネーション・ショートカット対応）、Wake-on-LAN (WOL)、ポーリング一括編集（重要度・ログモード・パラメータ）
- **データベース定期バックアップ & 復元管理**: トランザクションセーフな `bbolt.Tx.CopyFile` によるスナップショットバックアップ（フル / 設定のみの軽量モード）、スケジュール定期実行（毎日/1回のみ/即時実行後毎日）と自動世代管理（1〜30世代）。Web UIでのバックアップ管理モーダル（一覧・即時作成・ダウンロード・削除）およびCLI（`-backup`, `-restore`, `-compact`）による確実な運用・リストア。
- **URL パラメータ自動ログイン & セキュリティクリーンアップ**: URLクエリによる自動ログイン（`token` または ID/パスワード）と初期表示画面指定（`view`）、URL履歴からの機密パラメータ自動除去によるセキュアなマルチウィンドウ連携（`twsnmpmw`）。
- **定期日報レポート**: 障害通知に加えて、毎朝の日報レポート（HTMLメール / Webhook）に bbolt および Parquet ログストレージの使用容量集計、および同一警告イベントの集約（`count=N`）を自動掲載。
- **UI & ステータス表示の統一**: 全画面で状態・重要度を英語大文字表記（`HIGH`, `LOW`, `WARN`, `INFO`, `NORMAL`, `REPAIR` 等）に完全統一し、WARN の配色を Amber（`#f59e0b`）に統一。ライン接続でのヘルス状態表示にも対応。
- **システム管理**: システムステータス（デーモン稼働状態・バインドエラー検出、DB容量予測、バックアップ管理、ワンクリックセルフアップデート）とリソースモニターの2タブ構成

### 6. 高可用性（Active-Standby HA）& 組み込み Coraza WAF
- **Active-Standby 冗長化 (HA)**: OS 非依存の内蔵 HA クラスタ機能。HMAC-SHA256 署名付きピアハートビート＆データレプリケーション（`bbolt` スナップショット、Parquet ログ、`images/`、`extmibs/`）、スプリットブレインを防ぐ Witness 監視、ノンプリエンプティブ復帰、認証不要の LB ヘルスチェック（`GET /api/health?ha=active`）、Web UI からの計画切り替え、およびピア認証/ハートビートエラーの詳細診断表示に対応。詳細は **[冗長化ガイド](https://twsnmp.github.io/twsnmpneo/ha_ja.html)** を参照してください。
- **組み込み Coraza WAF & 分析・ポーリング**: Pure-Go 版 **OWASP Coraza v3** + **CRS v4** を内蔵（`off` / `detection` / `on` モード切替、`TWSNMP Preset` による誤検知低減、`TrustedProxies` による IP スプーフィング対策、送信元 IP の GeoIP 位置情報 `src_loc` 解決）。検知ログを Apache Parquet に永続化し、統合ログビュー（WAF タブ）および専用 WAF レポートモーダル（時系列検知チャート、ブロック上位ルール・攻撃元 IP・1クリックルール無効化、国別集計 & GeoIP マップタブ、AI 診断）と内蔵 `waf` ポーリング（`stats` / `log` モード）による AI 異常検知に対応。詳細は **[組み込み WAF ガイド](https://twsnmp.github.io/twsnmpneo/waf_ja.html)** を参照してください。

### 7. NetJSON トポロジー・階層型 IPAM・SSH 一括運用 & エンタープライズ監視
- **マルチレイヤー・トポロジー探索、Seed BFS 自動発見 & NetJSON**: SNMP（LLDP/CDP/STP/Q-BRIDGE-MIB/LAG/IPv6 NDP/L3ルーティング）、gNMI OpenConfig、読み取り専用 SSH CLI、およびパッシブ情報（Flow/`twagentneo`/`twpcap`/OTel/Wi-Fi）を統合したマルチプロトコル隣接探索（SSE リアルタイム進捗・プロトコル別診断・確信度融合・候補リンク承認ワークフロー）、CIDR検証付き Seed ベース BFS 自動発見、プロトコル別認証分離（SNMP/SSH/gNMI）に対応した統合ノード/ネットワーク編集ダイアログ、標準 **NetJSON (`NetworkGraph`)** エクスポート/インポート（`GET /api/topology`, `POST /api/topology/receive`）、スナップショット差分比較（`GET /api/topology/diff`）、および OpenWISP/OpenWrt 互換 **NetJSON `DeviceMonitoring`** 受信（`POST /api/monitoring/netjson`）に対応。
- **階層型 IPAM 管理**: 永続的な IPv4/IPv6 サブネット管理（VLAN ID・ゲートウェイ・アラート閾値）、空き IP 自動払い出し、ARP/ノード情報と照合した不正・重複 IP 検知、CSV インポート/エクスポートに対応。
- **SSH 一括運用・設定バックアップ & PKI SSH デプロイ**: バックエンド自動生成の Ed25519 SSH クライアント鍵ペア、共有認証プロファイル管理、SSH ホスト公開鍵検証（TOFU / 固定鍵）、厳格な読み取り専用コマンドホワイトリスト（組み込みコマンド＋サーバー上の `<datadir>/ssh_allowed_commands.txt` によるシェルメタ文字フィルタ、Web UI からは編集不可の参照専用、SSH 一括実行・バックアップ・PKI 再読み込みコマンド・`ssh` ポーリングのすべてに適用）、`admin` ロール限定 RBAC と監査ログ記録、同時実行数上限（最大 50）およびアップロードパス/パーミッション検証、複数ノードへの SSH 一括コマンド実行、設定バックアップと行単位ドリフト（差分）検知、および PKI 画面からの証明書/CA ワンクリック SSH デプロイ（期限切れ警告バナー付き）に対応。
- **RADIUS ポーラー・グループ/メンテナンスウィンドウ・許容時間設定**: アクティブ `radius` ポーリング（Access-Request / Status-Server）および 802.1X アカウンティングセッション監視、ノードグループ/タグ管理、計画メンテナンス中のアラート抑止ウィンドウ、フラッピング防止のための障害/復旧許容時間設定に対応。
- **PQC 耐量子暗号監視 & Cisco Wi-Fi/モバイル MIB**: TLS 証明書監視・レポートでの耐量子暗号（PQC）対応状況判定、および Cisco Wi-Fi / 4G・5G モバイル通信向け MIB ポーリングテンプレートを標準搭載。

---

## クイックスタート

![TWSNMP NEO ライフサイクル・インフォグラフィック](docs/images/twsnmpneo_lifecycle_infographic.jpg)

> 💡 **詳しい解説**: リリースパイプライン、各OSの導入設定、自動更新の仕様詳細は **[ライフサイクルガイド（日本語）](https://twsnmp.github.io/twsnmpneo/lifecycle_ja.html)** をご参照ください。

### インストール方法

#### Docker による起動（推奨）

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

ブラウザで `http://localhost:8080` にアクセスしてください。Docker Compose で起動する場合は `docker compose up -d` を実行します。

#### Homebrew (macOS / Linux)
```bash
brew install twsnmp/tap/twsnmpneo
twsnmpneo -datastore ./data -port 8080
```
> **注意 (macOS):** macOS Sequoia 以降ではローカルネットワークプライバシー制限により、非バンドルの CLI バイナリを一般ユーザー権限で起動すると ARP テーブルが取得できない場合があります。**ARP Watch** や特権ポート（Syslog `514`、SNMP TRAP `162`）を利用する場合は `sudo twsnmpneo -datastore ./data -port 8080` のように `sudo` 付きで起動してください。

#### Windows (スタンドアロン & Windows サービス常駐)
[GitHub Releases](https://github.com/twsnmp/twsnmpneo/releases) から `twsnmpneo_windows_amd64.zip` をダウンロード・展開し、管理者権限で実行します：
```powershell
# Windows サービスとして登録（OS起動時に自動起動）
.\twsnmpneo.exe service install -service-auto -datastore C:\twsnmpneo\data -port 8080

# サービスの開始
.\twsnmpneo.exe service start
```

#### シェルスクリプト (curl インストーラー: Linux / macOS)
```bash
curl -sS https://raw.githubusercontent.com/twsnmp/twsnmpneo/main/install/install.sh | sh
```
CI環境や非対話モードで導入する場合:
```bash
curl -sS https://raw.githubusercontent.com/twsnmp/twsnmpneo/main/install/install.sh | sh -s -- -y
```

Linux で一般ユーザーとして実行する場合の Capabilities 付与：
```bash
sudo setcap 'cap_net_bind_service,cap_net_raw+ep' /usr/local/bin/twsnmpneo
```

Linux systemd サービスとして登録（常駐・OS起動時に自動起動）：
```bash
sudo /usr/local/bin/twsnmpneo service install -auto -datastore /var/lib/twsnmpneo -port 8080
sudo /usr/local/bin/twsnmpneo service start
```

---

### スマート自動更新 (Self-Updater)

TWSNMP NEO は動作環境（Docker、Homebrew、Standalone）を自己判別し、安全に最新版へ更新できます：

```bash
# 新バージョンの確認
twsnmpneo update -check

# 最新バージョンへの即時更新 & プロセス自動再起動
twsnmpneo update -y
```
※ Web UI 管理画面からも、新バージョン通知バナーからワンクリックで更新適用が可能です。

---

### データベースバックアップ & リストア・メンテナンス (CLI)

TWSNMP NEO は稼働中の安全なスナップショットバックアップやオフラインリストア、データベース圧縮に対応しています：

```bash
# 稼働中のデータベースを安全にバックアップ（指定ディレクトリへスナップショット作成）
twsnmpneo -datastore ./data -backup ./backups

# バックアップアーカイブからの安全なオフライン復元（復元前の既存DBを自動退避）
twsnmpneo -datastore ./data -restore ./backups/twsnmpneo_backup_20261031_030000.db

# bbolt データベースのオフライン領域圧縮（フラグメンテーション解消）
twsnmpneo -datastore ./data -compact ./data/twsnmpneo_compacted.db
```

---

## ソースコードからのビルド & 開発

### 必要環境
* **Go 1.27 以上**
* **Node.js 22 以上 & pnpm**
* **mise**（ツール・タスクランナー）
* **air**（バックエンドホットリロード用、mise で自動管理可能）

### mise によるビルド

[mise](https://mise.jdx.dev/) を使用してビルドおよび実行を簡単に行えます：

```bash
# 依存ツールのインストール
mise install

# リリースバイナリのビルド（フロントエンドビルド + Go embed バイナリ生成）
mise run build
# 出力先: bin/twsnmpneo
```

---

## 開発 & デバッグ起動

### 1. デバッグ版バイナリのビルド
```bash
mise run build-debug
```

### 2. バックエンドのホットリロード付きデバッグ起動 (air)
Go のソースコード変更を自動検知して再コンパイル・再起動します：
```bash
mise run run-debug
```

### 3. デバッグ版バイナリの直接実行
```bash
mise run run-direct
# (内部で ./bin/twsnmpneo --datadir ./data --debug を実行)
```

### 4. フロントエンド開発サーバーの起動 (Vite HMR)
UI開発時に Vite の高速な Hot Module Replacement を利用する場合：
```bash
mise run dev-frontend
# http://localhost:5173 で起動
```

### 5. E2E テストの実行 (Playwright)
分離されたテストサーバーを起動し、全画面・操作を自動検証する場合：
```bash
mise run e2e-install   # 初回のみ Chromium と依存パッケージを導入
mise run e2e           # ビルド + E2E テスト一括実行
```

---

## ライセンス

TWSNMP NEO は [Apache License 2.0](LICENSE) のもとで公開されています。
