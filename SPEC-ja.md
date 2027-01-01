# TWSNMP NEO (twsnmpneo) 開発仕様書 (SPEC-ja.md)

本仕様書は、コンテナ型ネットワーク管理ソフトウェア「TWSNMP FC」およびデスクトップ版「TWSNMP FK」の後継・統合エディションである **「TWSNMP NEO」** のアーキテクチャ設計、実装仕様、および運用ワークフローを定義するものである。
Google Antigravity 2.0 は本仕様書（および英語版 `SPEC.md`）を単一の信頼できる情報源（Single Source of Truth: SSOT）として厳格に参照し、実装・テスト・ビルド設定を自律的に進めること。

---

## 1. プロジェクト概要と目標

* **プロジェクト名称**: TWSNMP NEO
* **コンテナ名 / リポジトリ名**: `twsnmpneo`
* **継承元**: **TWSNMP FC**（コンテナ・Web版）と **TWSNMP FK**（デスクトップ・多機能版）の長所を統合した直系後継ソフトウェア。
* **主要目標**:
  1. **技術スタックの全面刷新**: レガシーな依存関係を一新し、Go 1.23+ バックエンドと Svelte 5（Runes: `$state`, `$derived`, `$props`）+ Vite + TypeScript による高パフォーマンスなモダンWebアーキテクチャを確立。
  2. **`twsnmpfk` マップ（`map.ts`）との 100% 視覚・操作互換性**:
     - `twsnmpfk/frontend/src/lib/map.ts` の p5.js キャンバス描画エンジンを直接移植。
     - **ノード (Nodes)**: 標準MDIフォントアイコン、カスタム画像アイコン、障害点滅、状態カラー発光、ラベル位置調整。
     - **ネットワーク (Networks / Network Port Panel)**: 物理/論理スイッチングハブ・ルーター・サブネットを表すコンテナ。ポート画像（`port.png`）、Link UP/DOWN LED（緑/灰）、ポート番号・名称表示、折り返し（`HPorts`）、ポート単位の接続座標計算（`getLinePos`）を再現。
     - **ライン (Lines)**: ノード間およびノード-ネットワークポート間の接続描画、障害状態カラー、帯域使用率に応じた線の太さ、パケットフロー方向アニメーション。
     - **描画アイテム (Draw Items: 全11種)**: 矩形、楕円、テキスト、静的画像、クラシックゲージ、円形ラジアルゲージ、横棒グラフ、折れ線スパークライン、KPIカード（リアルタイムポーリング数値連動）。
     - **操作性**: ドラッグ＆ドロップ配置、Shift+クリックによる新規ライン作成、複数選択、ホイールズーム・パン、背景画像、コンテキストメニュー（情報、再確認、Ping、MIBブラウザ、gNMI、Wake-on-LAN［MACアドレス保持ノードのみ］、編集、トポロジー探索、コピー、削除等）。
     - **音声通知**: 警告ビープ音（High/Low）、Ping応答音。
  3. **3D 仮想ハードウェアパネル（`vpanel.ts`）の直接移植**:
     - `twsnmpfk/frontend/src/lib/vpanel.ts` を p5.js WEBGL 3D キャンバス描画で完全移植。
     - 3D筐体、RJ45ポートテクスチャ、Link UP/DOWN緑色LED、1Gbps+通信橙色LED、背面LED、POWER青色LED、3D軌道回転（Orbit Controls）、自動回転、ポート折り返し設定。
  4. **マップ要素エディタ & 各種操作ダイアログ**:
     - **ノード編集 (`NodeDialog.svelte`)**: 名前、IP/MACアドレス、SNMP (v1/v2c/v3)、MDIアイコン、カスタム画像、認証情報、自動検出 (`NodeAutoDetectDialog`)。
     - **ネットワーク編集 (`NetworkDialog.svelte`)**: CIDR、説明、ポート設定、LLDP、ARP監視、ポート定義インポート/エクスポート。
     - **ネットワーク一括ライン編集 (`NetworkLinesDialog.svelte`)**: SW-HUBのポート一括接続管理。
     - **接続先トポロジー探索 (`FindNeighborDialog.svelte`)**: ARPテーブルやLLDP/CDP情報を基に接続先を自動探索・ライン自動生成。
     - **描画アイテム編集 (`DrawItemDialog.svelte`)**: テキスト、形状、画像、ポーリング連動ゲージ、KPIカード、ダーク/ライトプレビュー。
     - **ライン編集 (`LineDialog.svelte`)**: 接続ノード/ネットワーク選択、双方向トラフィックポーリング紐付け、スタイル・色・線幅設定。
  5. **分析 & レポートスイート（8系統）の完全移植**:
     - **デバイス分析**: LANデバイス（MAC/ベンダーOUI/IP）、Bluetooth、Wi-Fiアクセスポイント、スイッチFDBテーブル、ポートテーブル。
     - **IPAM（IPアドレス管理）**: 複数サブネット範囲登録、広域アドレス対応ヒートマップ（ECharts集約ブロック＋クリックドリルダウン展開）、IPv4/IPv6インベントリ、ホスト間通信グラフ。
     - **フロー & トラフィック分析**: Topサーバーポート、NetFlow/IPFIX統計、Fumbleフロー（未応答SYN/スキャン等の異常通信）、パケット種別分布、DNSクエリ、RADIUS、TLS、GeoIP位置解決。
     - **Windows & ホスト分析**: WindowsイベントID、ログオン監査、アカウント変更、Kerberos、特権昇格、プロセス活動、タスクスケジュール。
     - **IoT & センサー監視**: 環境センサー（温度/湿度/気圧）、地球環境・災害・宇宙天気オープンAPI監視（`earthEnv`: 地震、落雷、太陽フレア/Kp、Open-Meteo気象）、電力消費量（Wh）、動体検知、SDR無線信号強度、MQTTトピック/クライアント。
     - **セキュリティ & 証明書監視**: TLS/SSLサーバー証明書有効期限追跡、プライベートPKI認証局管理。
     - **AI 異常検知**: ノードおよびポーリングのAI異常スコアリスト (`AIList`)。
     - **ポーリング相関分析**: 独立レポートおよびモーダルでの自動発見（$N:N$ / $1:N$ 相関ネットワーク・ペア比較）、統計5手法（Pearson, Spearman, Kendall, Cross-Correlation, dCor）＋ `tensai` ML 3手法（MLP, LSTM, kNN レジーム分類）。
     - **ポーリング詳細 & ログ分析**: 9タブ構成モーダル（基本情報、ダウンタイム/SLA、ポーリングログ、時系列、ヒストグラム/統計、QQプロット、STL分解、FFT周期解析、AI異常検知）。
  6. **運用・診断ツール**:
     - **MIBブラウザ & MIBツリーエクスプローラ**: 標準・Enterprise MIBの階層ナビゲーション、SNMP Get / GetNext / Walk / Table 実行、Table結果のページネーション、直近の検索履歴と頻出MIB項目のワンクリック入力。
     - **リアルタイム Ping ツール**: 連続ICMP/UDP ping、レスポンス推移グラフ、ペイロード変更、応答音声再生。
     - **gNMI ツール & Wake-on-LAN (WOL)**。
     - **ネットワーク自動発見エンジン**: IPレンジスキャン、Ping/SNMP/ARP同時スイープ、一括登録。
  7. **総合ログビューア & Apache Parquet ストレージ**:
     - EventLog、Syslog、SNMP TRAP、NetFlow/IPFIX、sFlow、ARP Watch、OpenTelemetry、MQTT の各専用ビューア。
     - Apache Parquet 列指向圧縮保存による超高速クエリ、全カラムソート、詳細フィルタ、1万件取得、ページネーション、件数バッジ常時表示、受信推移グラフ連動、総合レポートモーダル (`LogReportModal`)。
  8. **ネイティブ AI & MCP (Model Context Protocol) 統合**:
     - `tensai` によるマルチLLM（Gemini, OpenAI, Claude, Ollama, カスタム OpenAI互換エンドポイント / LiteLLM 等）オーケストレーション。
     - **Streamable HTTP (`/api/mcp`)** による最新の双方向トランスポート、IP/CIDR ホワイトリスト制限（`-mcpFrom` / `TWSNMP_MCPFROM`）、および JWT 認証（`-mcpMode auth|noauth` / `TWSNMP_MCPMODE`）を完備したビルトイン MCP サーバー。
     - 全44種類のツール群（マップ/ノード/ライン/ポーリング CRUD・即時チェック、Ping/SNMP/MIB、NetFlow・Syslog・TRAP・イベントログ検索、AI異常検知スコア、ポーリング相関分析、OpenTelemetry APM メトリクス/トレース、各種レポート/アドレス帳）および32種のプロンプトテンプレートを提供。
     - インラインAI支援ダイアログ（ログ原因分析、ポーリング生成支援、ノード診断）。
  9. **シングルバイナリ配布**:
     - Svelte 5 でビルドされたフロントエンド資産を Go の `embed.FS` で単一実行ファイルに完全内包。

---

## 2. 技術スタック & 動作環境

### 2.1 バックエンド (Go)
* **言語バージョン**: Go 1.23+
* **データストレージ**:
  * **bbolt**: システム設定、トポロジー情報（Nodes, Networks, Lines, DrawItems）、ポーリング定義、認証情報、PKI、イベントログ
  * **Apache Parquet**: Syslog、SNMP TRAP、NetFlow/IPFIX、sFlow、MQTT、ポーリング時系列ログ（列指向圧縮、高速フィルタ、容量・日数指定による安全な自動ローテーション）
* **AI & Agent 統合**:
  * `tensai`: マルチLLMクライアント（Gemini, OpenAI, Claude, Ollama, カスタム OpenAI互換）
  * 内蔵 **MCP サーバー** (`github.com/modelcontextprotocol/go-sdk`): Streamable HTTP (`/api/mcp`) による診断・トポロジー・ログツール群およびプロンプトの提供
* **内蔵プロトコルレシーバー & サーバー**:
  * Syslog (UDP, TCP, TLS / RFC3164, RFC5424)
  * SNMP TRAP (v1, v2c, v3) + MIB OID 名前解決
  * NetFlow v5 / v9 / IPFIX
  * sFlow v5 (Flow Samples / Counter Samples)
  * ARP Watch (サブネット監視、IP-MAC変更・競合検知)
  * OpenTelemetry (OTel OTLP gRPC/HTTP レシーバー)
  * PKI: 上部ナビゲーションではレポート、PKI、ログの順に並べる。画面内は左メニューで切り替え、Root CA未構築時はCA構築とCSR作成、構築後は証明書リスト、CSR作成、証明書発行、サーバー制御を表示する。証明書リスト画面にはRoot CA / SCEP CA証明書およびCRLのダウンロード、単一検索バーによる横断フィルタリング、カラムソート、ページネーション、CSV出力、個別PEMエクスポート、失効操作をまとめる。初回起動時にはRoot CAを自動生成せず、CA構築画面から明示的に構築する。構築画面ではSAN、各サービスURL・ポート、CA鍵種別・有効期間、CRL更新間隔、発行証明書期間を設定できる。CAの破棄では確認後にCAと発行済み証明書台帳を削除する。発行証明書と失効状態はbbolt（configおよびcertsバケット）に保存し、DB起動時にcertsバケットからシリアル番号重複を自動補正する。CSRと秘密鍵はブラウザー/APIで作成しZIPダウンロード可能とし、CSRアップロードからの証明書発行をWeb UIから直接行える。OCSP/SCEP/CRL/CA証明書配信用のプレーンHTTPサーバー（デフォルトポート: 8082）およびACME/ESTサーバー（TLSポート: 8083）を内蔵し、画面から即時に稼働確認・再設定できる。SCEP登録ではCSR識別情報とチャレンジを管理対象ノードに照合する。ACMEサーバーはdns-01（ワイルドカード対応）、http-01、tls-alpn-01（RFC 8738 IP識別子と逆引きARPA SNI対応）、device-attest-01（Apple構成証明、YubiKey PIV構成証明、CBOR解析、RFC 4043 PermanentIdentifierのSAN注入）に対応する。同一TLSポート上でEST（RFC 7030 / cacerts, simpleenroll, simplereenroll）を提供し、mTLSクライアント証明書またはノードBasic認証で検証する。
* **トポロジー & クリーンアップエンジン**:
  * ノード削除時の連動処理: 紐づくポーリングおよび接続ラインの自動連動削除、孤立データの一括検出とクリーンアップ。
  * トポロジー自動探索: ARPテーブル・FDB・LLDP情報を走査し、ノード/SW-HUB間の近傍接続を探索・自動接続。
* **通知機能**:
  * Email (SMTP / OAuth2), Slack, LINE, Microsoft Teams, Discord, Mattermost, Chatwork, Webhooks
* **国際化 (i18n)**:
  * `github.com/jeandeaual/go-locale` および内部パッケージ `backend/internal/i18n` によるイベントログ、システムリソース警告、デーモン通知の多言語化対応（日本語・英語）。

### 2.2 フロントエンド (SPA)
* **言語/フレームワーク**: Svelte 5 (Runesベース: `$state`, `$derived`, `$props`) + Vite + TypeScript
* **マップ & 3D パネル描画**: **p5.js**（`map.ts` および `vpanel.ts` の 1:1 忠実移植）
* **グラフ & チャート描画**: **Apache ECharts**（マルチ軸メトリクス、トラフィックレート、レスポンスタイム、ログヒストグラム、広域IPAMヒートマップ）
* **スタイリング & UI コンポーネント**: Tailwind CSS + `shadcn-svelte` / Bits UI + Lucide Icons + MDI (Material Design Icons)
* **国際化 (i18n)**: `svelte-i18n` (日本語 / 英語切替)
* **パッケージング**: Go バイナリ内に `embed.FS` で完全埋め込み

---

## 3. ディレクトリ構成

```text
twsnmpneo/
├── .github/
│   └── workflows/
│       ├── test.yml              # CI: バックエンドテスト (-race, coverage), フロントエンド型検査/ビルド
│       └── release.yml           # CD: マルチプラットフォームクロスビルド & GHCRコンテナ公開
├── backend/
│   ├── cmd/
│   │   └── twsnmpneo/
│   │       └── main.go           # アプリケーションエントリポイント & CLIオプション解析
│   ├── internal/
│   │   ├── ai/                   # tensai マルチLLM連携 & 内蔵 MCP サーバー
│   │   ├── api/                  # REST API, WebSocket, SSE ハンドラー
│   │   ├── datastore/
│   │   │   ├── bbolt/            # ドキュメントDB (Nodes, Lines, Networks, DrawItems, Polling等)
│   │   │   └── parquet/          # 列指向ログストア (Syslog, Trap, NetFlow, sFlow, MQTT, Metrics)
│   │   ├── discover/             # ネットワーク探索エンジン (Ping/SNMP/ARPスイープ)
│   │   ├── importer/             # 旧 TWSNMP FC / FK データベース移行
│   │   ├── mib/                  # MIBパーサー、OIDツリー解決、SNMP Walkエンジン
│   │   ├── notify/               # 各種通知ディスパッチャー (SMTP, Slack, Teams, LINE, Webhook)
│   │   ├── pki/                  # 内蔵Root CA、証明書発行、SCEP, ACME
│   │   ├── polling/              # 監視ポーラー (Ping, SNMP, HTTP, TCP, DNS, NTP, TLS, Script, gNMI, Env)
│   │   ├── receiver/             # プロトコル受信機 (Syslog, TRAP, NetFlow, sFlow, OTel, MQTT, ARPWatch)
│   │   ├── report/               # 分析集計エンジン (IPAM, Devices, Flows, Windows, Sensors, Certs)
│   │   └── topology/             # 近傍トポロジー探索・ライン自動構築エンジン
│   └── web/                      # 埋め込みフロントエンド静的アセット (web.go)
├── frontend/
│   ├── src/
│   │   ├── lib/
│   │   │   ├── components/       # モーダル・ダイアログ・UI部品
│   │   │   │   ├── NodeDialog.svelte         # ノードエディタ (Node.svelte移植)
│   │   │   │   ├── NetworkDialog.svelte      # ネットワークエディタ (Network.svelte移植)
│   │   │   │   ├── NetworkLinesDialog.svelte # SW-HUBライン一括編集モーダル
│   │   │   │   ├── FindNeighborDialog.svelte # 接続先トポロジー探索・接続モーダル
│   │   │   │   ├── DrawItemDialog.svelte     # 描画アイテムエディタ (DrawItem.svelte移植)
│   │   │   │   ├── LineDialog.svelte         # ラインエディタ (Line.svelte移植)
│   │   │   │   ├── PollingDialog.svelte      # ポーリングエディタ (AddPolling.svelte移植)
│   │   │   │   ├── NodeDetailModal.svelte    # ノード詳細 (vpanel, ports, RMON, host, logs)
│   │   │   │   ├── ConfigModal.svelte        # システム環境設定 (Map, Notify, AI, Icons, MIB, Store, 背景画像)
│   │   │   │   ├── GridDialog.svelte         # グリッド整列ダイアログ（プレビュー・整列実行）
│   │   │   │   ├── ImportMapModal.svelte     # 汎用マップインポート（JSON & TWSNMP v4 .spm対応）
│   │   │   │   ├── LogReportModal.svelte     # ログ総合集計・グラフレポートモーダル
│   │   │   │   ├── MQTTReportModal.svelte    # MQTT専用7系統集計レポートモーダル
│   │   │   │   └── HelpDialog.svelte         # コンテキストヘルプ
│   │   │   ├── views/            # メイン画面ビュー
│   │   │   │   ├── MapView.svelte            # トポロジーマップ + 下部イベントログバー
│   │   │   │   ├── LocationView.svelte       # 地理GISマップビュー (MapLibre)
│   │   │   │   ├── ListView.svelte           # 統合リソース管理 (Node, Polling, Network, Line, DrawItem)
│   │   │   │   ├── DiscoverView.svelte       # ネットワーク探索スイープ画面
│   │   │   │   ├── LogView.svelte            # 統合ログ画面 (Event, Syslog, Trap, Flow, sFlow, ARP)
│   │   │   │   ├── OTelView.svelte           # OpenTelemetry 専用監視画面 (Metrics, Traces, Logs)
│   │   │   │   ├── MQTTView.svelte           # MQTT 専用監視画面 (Stats, Logs)
│   │   │   │   ├── ReportView.svelte         # 分析レポート画面 (8系統レポートスイート)
│   │   │   │   ├── PKIView.svelte            # PKI 認証局 & SCEP 証明書管理画面
│   │   │   │   └── SystemView.svelte         # TWSNMP FK準拠リソースモニター・システム稼働情報
│   │   │   ├── map/
│   │   │   │   ├── map.ts                    # p5.js マップ描画エンジン (twsnmpfk完全移植)
│   │   │   │   ├── vpanel.ts                 # p5.js 3D WEBGL 機器パネル描画エンジン
│   │   │   │   └── chart/drawitem.ts         # Gauge, Bar, Line, KPI カードキャンバスレンダラー
│   │   │   └── stores/           # Svelte 5 stores ($state) & APIクライアント
│   │   ├── static/               # デバイスアイコン & 音声ファイル
│   │   ├── App.svelte            # トップナビゲーション & アクティブ画面ルーター
│   │   └── main.ts
│   ├── package.json
│   └── vite.config.ts
├── Dockerfile
├── docker-compose.yml
├── mise.toml
├── SPEC.md                       # 英語版仕様書 (SSOT)
├── SPEC-ja.md                    # 本仕様書 (日本語 SSOT)
└── README.md
```

---

## 4. 詳細機能要件

### 4.1 UI ナビゲーション & 画面構成
上部ヘッダーバーおよびユーティリティバーにより、以下の各画面を切り替えて操作する：

1. **マップ画面 (`MapView.svelte`)**:
   - `map.ts` によるトポロジーキャンバス描画。
   - 下部リアルタイムイベントログバー（展開可能なイベントドロワー付き）。
   - クイックノード検索・選択、ズームコントロール、全画面トグル、右上の固定リロードボタン。
   - Shift+クリックによる2点（ノード/ネットワークの任意の組み合わせ）選択での新規ライン作成（ノード間の複数ラインおよびネットワーク-ノード間の複数ポート接続に対応、ネットワークポートクリック時は該当ポートを事前選択。既存ラインの編集・切断はライン右クリック・ダブルクリック・`NetworkLinesDialog`・`LineList` から実行）、SW-HUB一括ライン編集、近傍接続先自動探索モーダル。
   - 空白部右クリックコンテキストメニュー（ノード追加、描画アイテム追加、新規ネットワーク、ライン追加、全ポーリング確認、自動発見、自動レイアウトサブメニュー［階層型・クラスター型・分類型・グリッド整列・元に戻す］、編集モード切替［無効時アイテム移動・選択・編集を完全ロック］、ノード情報表示切替）。
   - 背景画像設定（`ConfigModal.svelte` 内で元画像サイズ自動取得、縦横比固定、キャンバス縮尺連動配置プレビュー、保存時マップ即時リフレッシュ）。
   - 汎用マップインポート（`ImportMapModal.svelte` により JSON および TWSNMP v4 `.spm` 形式を Shift-JIS/UTF-8 自動判別でインポート、マップ即時反映）。
   - **マップ要素の一括削除（`POST /api/map/clear`、管理者限定）**: 主にテスト・検証用途の破壊的操作として、マップ設定タブ（`ConfigTabMap.svelte`）最下部のデフォルト折りたたみセクション内に `admin` ユーザー限定で配置。現在件数の表示に加え、確認チェックボックスの同意と確認フレーズ（`CLEAR MAP`、サーバー側でも必須検証）の手入力を必須とし、全ノード・描画アイテム・ネットワークノード・ライン・紐づくポーリング・AI異常検知結果（および任意でポーリング Parquet ログ）を一括削除する。マップ設定・背景画像・ユーザー・通知/PKI設定・その他ログは保持され、実行結果は `warn` レベルの監査イベントログに記録される。
2. **位置情報画面 (`LocationView.svelte`)**:
   - MapLibre を使用し、ノードの緯度経度（`Loc` プロパティ）をプロットしたGIS地図ビュー。稼働状態色に応じたアイコンとラベルを表示。
   - `ConfigModal.svelte` および地図画面のクイック設定 `LocConfModal.svelte` による包括的な地図設定：スタイルプリセット（国土地理院 淡色/標準/写真、CARTO Dark/Light、OSM Bright、MIERUNE Mono、OSM Standard）およびカスタムJSON/URL対応、中央座標、初期ズーム、アイコンサイズ選択（16〜64px）。
   - 現在の地図中心座標とズームレベルをデフォルトとして保存する「初期表示保存」機能。
   - 柔軟な配置操作：未配置ノードプルダウン配置、地図空白部右クリックによるノード配置ダイアログ、ノードマーカーのドラッグ＆ドロップによる位置変更と即時永続化、ノード選択アクション（詳細編集、位置クリア/地図から削除）。
   - 誤操作を防ぐ位置ロック / 編集可能モード切り替え。
3. **リスト画面 (`ListView.svelte`)**:
   - 左側サイドバー切り替えにより **Nodes**, **Pollings**, **Networks**, **Lines**, **Draw Items** の5大リソースを一元管理。
   - 各カテゴリのテーブルはソートに対応し、表示件数を選択できるページネーションを提供する。
   - 接続先を喪失した孤立ラインや画面外の描画アイテムのリアルタイム検知と安全な一括救済・削除機能。
   - 各種編集ダイアログ（`NodeDialog`, `NodeDetailModal`, `PollingDialog`, `NetworkDialog`, `LineDialog`, `DrawItemDialog`）とシームレスに連携。
4. **自動発見画面 (`DiscoverView.svelte`)**:
   - IPアドレス範囲（CIDR/レンジ）指定、Ping/SNMP並行スキャンの進捗プログレスバー、検出ノード一覧テーブル、ワンクリックノード/ポーリング一括登録。
5. **ログ画面 (`LogView.svelte`)**:
   - **EventLog**, **Syslog**, **SNMP TRAP**, **NetFlow / IPFIX**, **sFlow / sFlow Counter**, **ARP Watch** の専用タブ。
   - 各種ログ件数の常時バッジ表示（`/api/logs/counts`）、カラム別フィルタ、正規表現検索、日時指定、受信頻度ヒストグラム、CSVエクスポート、`LogReportModal` 総合集計モーダル、`LogAIDialog` インラインAI障害診断。
6. **OpenTelemetry 画面 (`OTelView.svelte`)**:
   - OTel専用監視ビュー。左側サイドバー（`w-60`）による **Metrics**, **Traces**, **Logs** の切り替えとリアルタイム件数バッジ表示。
   - 上部サマリーダッシュボード（縦並び4大KPI、メトリック種別円グラフ、サービス別メトリック数横棒グラフ、散布図所要時間分析）。
   - タイムラインスパン階層ツリー、インタラクティブサービスDAGトポロジー図、全列ソート対応テーブル。
   - 上部アクションバー（再読み込み、サービスDAG、全データ削除）および各テーブルの「操作」列（メトリック情報、レポート、ワンクリックポーリング作成［ホスト名・IP自動マッチング連動］、メトリック削除、ログ詳細）。
7. **MQTT 画面 (`MQTTView.svelte`)**:
   - MQTT専用監視ビュー。左側サイドバー（`w-60`）による **統計 (Stats)** および **ログ (Logs)** の切り替えとリアルタイム件数バッジ表示。
   - 上部サマリーダッシュボード（縦並び4大KPI、State分布ドーナツグラフ、Top 10トピック横棒グラフ）。
   - 上部アクションバー（再読み込み、ポーリング作成/AI支援、レポート、一括削除、削除）およびテーブル行内トピックコピー機能。
   - 全列ソート対応、統一ステータスバッジ（丸ドット＋小タグ）、ペイロード整形表示。
   - 完全ダーク/ライト両対応の7タブ集計レポートモーダル (`MQTTReportModal.svelte`)、Parquet独立ログ保存（`type: mqtt`）と自動ローテーション。
8. **レポート画面 (`ReportView.svelte`)**:
   - アナリティクスレポートスイート：
     - **デバイス分析**: LANデバイス (OUIベンダー解決), Bluetooth, Wi-Fi AP, スイッチFDBテーブル, ポートテーブル
     - **IPAM (IP管理)**: 複数サブネット範囲対応、ECharts集約ブロック＋ドリルダウン対応広域IPヒートマップ、IPv4/IPv6一覧、通信ホスト関係グラフ
     - **ポーリング稼働率 (SLA)**: ポーリング稼働率・SLA達成率統計
     - **イベントログ分析**: イベント種別、重要度レベル、関連ノードごとの集計および発生動向の分析
     - **Syslog分析**: ホスト、タグ、ファシリティ、重要度レベルごとの集計および発生動向の分析
     - **SNMP TRAP分析**: 送信元、TRAP種別、Enterprise、重要度レベルごとの集計および発生動向の分析
     - **フロー分析 (NetFlow)**: Topサーバーポート, フロー一覧, Fumbleフロー (未応答異常通信), イーサネット種別, DNSクエリ, RADIUS, TLS, GeoIP
     - **sFlow分析**: サンプルフローおよびカウンター集計分析
     - **ARP監視分析**: IP/ノード、ベンダー、状態種別（新規検知/MAC変更）、重要度レベルごとの集計および発生動向の分析
     - **MQTT分析 (`MqttReport.svelte`)**: トピック別メッセージ頻度・サイズ統計、クライアント接続状況の集計および AI による傾向分析
     - **OpenTelemetry分析 (`OTelReport.svelte`)**: サービス別メトリクス集計、レイテンシ傾向、および AI によるボトルネック分析
     - **TWAgent & AI セキュリティ監査 (`AgentReport.svelte`)**: `twagentneo` クロスプラットフォームエージェント（MQTT、Syslog RFC 5424、SNMP TRAP 自動受信）の専用分析・監査スイート：
       - **エージェント一覧 & テレメトリ (`twAgentInfo`)**: エージェントID、ホスト名、IP、OS、バージョン、オンライン/オフライン状態、CPU/メモリ/ディスク/ネットワーク使用率、未登録ノードおよび推奨ポーリングのマップへのワンクリック自動登録
       - **AI セキュリティ & コンプライアンスアラート (`twAgentAlert`)**: Sigma ルールとローカル LLM (`tensai`) の判定による脅威アラート（真の脅威判定 `IsThreat: YES/NO`、重要度、日本語サマリー、推奨是正措置）
       - **ファイル整合性監視 (`twAgentFIM`)**: ファイル作成・変更・削除・パーミッション変更（SHA256ハッシュ）の履歴
       - **セキュリティ設定診断 (`twAgentSCA`)**: CIS ベンチマーク準拠のパーミッション・不要ファイル・平文シークレット・サービス構成の監査結果とマスク済みエビデンス、AI是正勧告
       - **プロセス別外向きTCP接続 (`twAgentTCP`)**: プロセスごとの接続先IP、サービス名、GeoIP国別情報と偏差スコアによる異常通信判定
     - **セキュリティ & 証明書**: TLS/SSLサーバー証明書有効期限追跡, PKI CA一覧
     - **センサー & IoT**: 環境（温度/湿度）, 電力消費 (Wh), 動体検知, SDR無線強度, MQTTトピック/クライアント
     - **AI 異常検知**: ノードおよびポーリングのAI異常スコアリスト
     - **ポーリング相関分析 (`CorrelationReport.svelte` / `CorrelationModal.svelte`)**: 左サイドバーの独立レポートカテゴリおよび `PollingDetailModal` / `PollingList` / `PollingReport` からのクイック起動モーダルを提供。**自動発見（Auto Discovery）**（$N:N$ または $1:N$ 基準ポーリング、ノード間フィルタ、状態変化含有、`AbortController` によるキャンセル、力学モデル相関ネットワーク図、ソート・ページネーション対応ペア一覧）および **ペア比較（Pair Comparison）**（ノード/ポーリング絞り込み、変数チップ選択、統計5アルゴリズム `pearson`/`spearman`/`kendall`/`crosscorr`/`dcor` ＋ `tensai` ML 3アルゴリズム `mlp`（Permutation Feature Importance付き）・`lstm`（ペア分析用順次RNN）・`knn`（混同行列付きレジーム分類）、2軸/正規化重ね合わせグラフ、散布図＋回帰線、ラグ棒グラフ、変数ヒートマップ行列）を搭載。`parquet.Store.GetPollingLogsBatch`（シングルパス並列Parquetスキャン＋未フラッシュメモリバッファ統合）、REST API（`GET /api/correlation/candidates`, `POST /api/correlation/analyze`, `POST /api/correlation/discover`、`readonly` ユーザーも閲覧可）、および `ReportAIExplainModal`（`report_type: "correlation"`）と連携。
     - **ネットワーク構成図 (`NwdiagReport.svelte`)**: TWSNMP FK から移植した `nwdiag` 形式のサブネット水平バス構成図レポート（`backend/internal/topology/nwdiag.go`, `nwdiagLayout.ts`）。IPv4 ノード・ネットワークノード・任意の ARP ホストを `/24` または `/16` プレフィックスおよび VLAN 別に集約し、L2/L3 ラインからのクロスサブネットブリッジ推定、クライアント/ARP ホストのレンジ集約、サブネット名・8色プリセットカラー・表示順・表示/非表示のリアルタイムカスタマイズ、および PlantUML (`.puml`) / SVG / 2x PNG ダウンロードに対応。REST API（`POST /api/nwdiag`, `POST /api/nwdiag/render`, `GET /api/topology?format=plantuml|nwdiag`、`readonly` および HA Standby でも閲覧可）およびマップ設定（`ConfigTabMap.svelte`）からの `.puml` エクスポートにも対応。
     - **ポーリング詳細 & ログ分析モーダル (`PollingDetailModal.svelte`)**: `PollingList` / `NodeDetailModal` / `PollingReport` から開く9タブ構成の横長分析モーダル（基本情報、ダウンタイム & SLA、ポーリングログ、`Raw`/`Hourly Stats`・線形回帰予測付き時系列、ヒストグラム & 基本統計、QQプロット、LOESS STL分解、`gonum` FFT周期解析、AI異常検知）。全期間デフォルト表示・プリセット切替、`CSV` / `CSV (Data)` エクスポート、AI診断（`report_type: "polling_detail"`）、ログ削除（`DELETE /api/pollings/:id/logs`）、および `/api/pollings/:id/time-analyze` API に対応。
     - **ログレポート解析エンジン & DNS 逆引きキャッシュ (`logreport`)**:
       - Syslog プローブタグ柔軟検知: `twWifiScan`, `twBlueScan`, `twpcap`, `twwinlog`, `twsdrpower`, `twagentneo` 等からの送信ログにおいて、リレーやSyslogサーバによりホスト名やメッセージ先頭にタグが混入した場合でも自動抽出し、`type=` のKey-Valueを正規化して高速集計。
       - DNS 逆引きキャッシュ: レポート集計処理（`pcap` パケット解析やフロー解析等）において、マップ未登録のノード（IPアドレス）に対して自動的に DNS 逆引き（Reverse Lookup）を行いホスト名を表示。TTL 1時間のメモリキャッシュ（`sync.Map`）により高速性とネットワーク負荷軽減を両立。
9. **PKI 証明書画面 (`PKIView.svelte`)**:
   - 左側サイドバーナビゲーション（証明書リスト、CSR作成、証明書発行、サーバー制御、CA構築）。
   - 内部認証局 (CA) の状態確認、証明書一覧（ソート・ページネーション・単一検索・CSV出力）、手動発行、SCEP/ACME/CRL/OCSP プロトコルサーバー稼働制御。
   - 診断ツール（Ping, MIBブラウザ, gNMI, Wake-on-LAN）は、マップの右クリックメニューおよびノード詳細モーダル（`NodeDetailModal`）からダイアログとして起動する。
10. **システム画面 (`SystemView.svelte`)**:
   - TWSNMP FK準拠の高精度リソースモニター。
   - トップサマリーカード: CPU使用率、メモリ使用量、ゴルーチン数、ディスク使用量、稼働時間、Gitコミットハッシュ・バージョン。
   - ECharts 時系列テレメトリグラフ（CPU、メモリ、ゴルーチン、ディスクI/O・容量推移）。
   - 各種内蔵デーモン（レシーバー、ポーラー、DB）の稼働状態・パケット処理数カウンター一覧。受信デーモンのバインドエラー（ポート競合・権限不足等）発生時は該当カードに `error` ステータスとエラー詳細を表示し、システム全体のステータスにも反映する。
11. **ヘッダーユーティリティバー & システム設定 (`ConfigModal.svelte`)**:
   - システム設定はヘッダー右端のアイコンボタンよりモーダル起動。
   - 左メニューでマップ設定、ポーリング設定、データベース設定、受信デーモン、通知・アラート、AI / LLM 支援、MIB管理を切り替える。マップ関連設定（マップ名称・サイズ・アイコン・背景画像・インポート）、ポーリング/SNMP設定、GeoIP・イベントログ保持期間・データストア設定を各専用画面に分離する。通知認証情報、AI APIキー、カスタムアイコン、Grokパターンおよびデータストア運用機能も引き続き設定できる。
   - **ログ保存期間ポリシー**: bbolt（イベントログ: `EventLogDays`、初期値30日）とParquet列指向ログ（Syslog/TRAP/Flow等: `ParquetLogDays`、初期値14日、既存 `LogDays` との互換性維持）の保存日数を個別に分離設定。10分毎のバックグラウンド自動ローテーション処理により、bboltの古いイベントログ削除（`CleanOldEventLogs`）およびParquetファイル削除（`LogStore.Rotate`）が確実に実行される。
   - **データベース定期バックアップ & 復元運用**: `twsnmpneo.db`（bbolt）の自動定期バックアップ機能。実行モード（毎日 `daily`、1回のみ `once`、即時実行後毎日 `once_daily`、無効）、実行時刻（HH:MM形式、初期値 `03:00`）、保持世代数（1〜30世代の自動ローテーション）、設定のみ保存（イベントログやOTelトレースを除外しトポロジー・設定のみを高速保存する軽量モード `ConfigOnly`）をデータベース設定画面より設定可能。トランザクションセーフな `bbolt.Tx.CopyFile` により稼働中書き込みによる破損リスクを完全排除。`SystemView.svelte` にバックアップ管理モーダル（`BackupManagerModal.svelte`）を備え、手動即時バックアップ、アーカイブ一覧表示、ダウンロード、削除を提供。CLI機能として `-backup <dir>`、`-restore <backup_file>`（復元前の安全な自動退避付き）、および `-compact <target_file>` によるオフラインDB圧縮を完備。
   - **定期日報レポートへのストレージ容量集計**: 毎朝の定期日報レポート（HTMLメール / Webhook送信）において、bbolt データベースサイズに加え、Apache Parquet 列指向ログストレージの合計容量・使用状況を集計して自動レポート表示。

### 4.9 ネイティブ AI & MCP 統合および共通UI標準規約

* **内蔵 MCP サーバーツール群 (44種類)**:
  - **アクセス制御**: 初期状態では無効（`EnableMCP: false`）・`auth` モードがデフォルト。`-mcpFrom`（`TWSNMP_MCPFROM`）および `-mcpMode auth|noauth`（`TWSNMP_MCPMODE`）と Web UI マップ設定に対応し、起動時の明示的な CLI/環境変数指定は保存済み初期設定より優先適用（空欄時はループバックアドレスのみ許可、指定時は設定したIP/CIDRのみ許可、空のリモートアドレスは拒否）。
  - **マップ・トポロジー**: `get_node_list`, `get_node`, `add_node`（ノードのみ登録し PING ポーリングは自動追加しない）, `update_node`, `delete_node`（一意名/ID指定・紐づくポーリングと接続ラインをカスケード削除）, `get_network_list`, `get_line_list`, `add_line`, `delete_line`, `get_system_status`（稼働中の設定済みレシーバー状態と uptime を返却）, `diagnose_node`
  - **ポーリング・診断**: `get_polling_list`, `get_polling`, `add_polling`, `update_polling`（即時再チェック予約）, `delete_polling`（連動ライン削除）, `check_polling`（`polling_id` / `node_id` / `all` 指定による即時実行）, `get_polling_log`, `get_polling_log_data`（CSV 形式時系列メトリクス）, `do_ping`, `get_mib_tree`, `snmpwalk`, `snmpset`
  - **レポート・AI異常検知**: `get_sensor_list`（`type_filter` / `state_filter` 対応）, `get_mac_address_list`, `get_ip_address_list`, `get_wifi_ap_list`, `get_bluetooth_device_list`（`public_address_only` 対応）, `get_server_certificate_list`, `get_resource_monitor_list`, `get_report_summary`（指定レポート種別のレコード詳細取得）, `get_ai_anomaly_list`（AI 異常スコア一覧取得）, `analyze_polling_correlation`（2ポーリング間の相関分析）, `discover_polling_correlations`（ポーリング相関の自動発見）
  - **OpenTelemetry APM**: `get_otel_metrics`（メトリック一覧・値取得）, `get_otel_traces`（分散トレーススパン取得）
  - **ログ・トラフィック調査**: `search_event_log`, `add_event_log`, `search_syslog`, `get_syslog_summary`, `search_snmp_trap_log`, `search_netflow`, `get_ip_address_info`, `get_mac_address_info`
  - **MCP プロンプト**: 32 種類の対話用プロンプトテンプレートを提供
* **OTel APM & LLM エンドポイント監視ポーリング**:
  - **OTel APM (`otel`)**: `metric`（Gauge/Sum等の直接集計・評価）、`trace`（期間内エラー率・P95所要時間・HTTP 4xx/5xx/gRPCエラー評価）、`heartbeat`/`last`（ハートビート途絶検知）
  - **LLM API監視 (`http`)**: `llm/openai`（OpenAI互換 `/v1/models`）、`llm/ollama`（Ollama `/api/tags`）、`metrics/json` によるAPI死活・RTT（`rtt_ms`）・モデル数（`models`）監視、`pe.Filter` による認証トークン（Bearer/API Key）自動付与

* **対象コンポーネント**:
  - `LogAIDialog`: ログ行の詳細AI原因分析・復旧対策提示モーダル。
  - `LogReportModal`: SLA・停止時間・ログ統計のAI総合分析要約タブ。
  - `ReportAIExplainModal`: 分析レポートスイート全般（LANデバイス、IPAM、ARP監視、フロー、SNMP TRAP、ポーリングSLA、イベントログ、Windowsログ、センサー、Wi-Fi/Bluetooth、パケット解析、AI異常スコア、証明書監査）のAI総合診断・運用助言モーダル。
  - `AIPollingAssistDialog`: MIB定義からの自動ポーリング設定提案。
  - `NodeDiagnoseDialog`: ノード疎通・障害履歴診断。
* **共通マークダウンパース & サニタイズ (`AIMarkdown.svelte` & `markdown.ts`)**:
  - `marked` による GFM（GitHub Flavored Markdown: 表、取り消し線、自動リンク等）および改行対応（`breaks: true` による `<br>` / ソフト改行の反映）。
  - `DOMPurify` による厳格な XSS サニタイズ処理。表（`table`, `thead`, `tbody`, `tr`, `th`, `td`）、コード（`code`, `pre`）、段落・見出し（`h1`〜`h4`）、リスト（`ul`, `ol`, `li`）、引用（`blockquote`）、太字（`strong`）、水平線（`hr`）、リンク（`a` に `target="_blank" rel="noopener noreferrer"` を自動付与）などの構造タグを安全に描画。
  - ダーク/ライト完全対称のタイポグラフィスタイリング:
    - **テーブル**: 枠線結合、パディング付きヘッダー（`bg-slate-100 dark:bg-slate-800`）、偶数行ゼブラ縞（`even:bg-slate-50 dark:even:bg-slate-800/40`）、セル境界線、テーブル横スクロール（`overflow-x-auto`）。
    - **コード**: インラインコードバッジ（等幅フォント、枠線、背景色）、コードブロック（`pre`、ダークテーマコンテナ）。
* **手動実行トリガー運用（画面表示時の自動問い合わせ禁止）**:
  - AI関連のダイアログやタブの初期表示時に、自動でLLMへ問い合わせることを禁止する。
  - ダイアログは対象ログ・イベントや集計データを確認・設定できる状態で開き、ユーザーが明示的に「AIログ診断を実行」または「AIレポート生成を実行」ボタンを押下して初めて推論を開始する。
  - 推論完了後は「再診断を実行」/「再分析」ボタンに切り替わり、条件（言語等）を変更して再実行が可能。
* **猫キャラクターによるWAITアニメーション画面 (`AnimatedCatLogo mode="loading"`)**:
  - LLM推論中（`aiLoading` / `isDiagnosing`）は、TWSNMPのロゴ猫キャラクターを用いたWAIT画面（`AnimatedCatLogo mode="loading" size="lg"`）を中央に表示する。
  - レーダー波パルス、軌道周回リング、スキャンビーム、バウンス効果、および推論中テキスト（`$_('log.aiReasoning')` / 「マルチLLM推論中...」）による視覚的フィードバックを提供。
* **問い合わせ言語の切り替え（日本語 / 英語）**:
  - 画面が日本語表示（`$locale` が `ja`）の場合、条件設定バーに「回答言語: [日本語] [英語 (English)]」の切り替えトグルを常時配置（デフォルトは日本語）。
  - 画面が英語表示の場合は英語固定で動作。
  - 選択された言語に応じたプロンプトおよびシステム指示（マークダウン形式、表組み、箇条書き、日本語または英語での回答指定）をLLMへ送信。
  - バックエンド `/api/ai/diagnose` も `lang` パラメータ（`ja` / `en`）を受け付け、言語に応じたアラート診断プロンプトを適用。
* **モーダルサイズ拡張、縦スクロール & クリップボードコピー機能**:
  - ダイアログ幅を `max-w-4xl`〜`max-w-5xl`、高さを `h-[90vh]`（または `max-h-[90vh]`）に設定し、複数列の比較テーブルも横欠けなく閲覧可能とする。
  - flexbox の `min-h-0 overflow-y-auto` により、長文のAI解説もモーダル内で滑らかに縦スクロール可能。
  - 診断結果をワンクリックで全文クリップボードへ保存できるコピーボタンを配置し、視覚的なコピー完了フィードバック（2秒間）を表示。

---

### 4.10 UI/UX デザイン標準 & フロントエンド設計規約

TWSNMP NEO のすべての画面・コンポーネント開発において、統一されたユーザー体験と高い視認性・保守性を維持するため、以下の規約を厳格に適用する。

#### 4.10.1 ダークモード & ライトモード完全対応規約
* **テキスト・背景の対称ペアリング**:
  - `text-white` や `text-black` を単独で使用することを固く禁止する（ダーク/ライト切り替え時に文字が消える原因となる）。
  - 必ずライト/ダーク双方のユーティリティクラスをペアで指定する。
    - 画面背景: `bg-slate-50 dark:bg-slate-950`
    - パネル・カード背景: `bg-white dark:bg-slate-900`
    - 主テキスト: `text-slate-900 dark:text-white` または `text-slate-800 dark:text-slate-100`
    - 補助・ラベルテキスト: `text-slate-500 dark:text-slate-400`
    - ボーダー線: `border-slate-200 dark:border-slate-800`
* **ブラウザネイティブ要素のカラー制御**:
  - チェックボックス (`<input type="checkbox">`) やネイティブセレクトボックス (`<select>`) がOS側のダークモード設定に引きずられてライトモード時に黒く沈むのを防止するため、`frontend/src/app.css` の `:root { color-scheme: light; }` および `:root.dark { color-scheme: dark; }` を遵守する。
* **Apache ECharts のテーマ連動**:
  - グラフ初期化時は必ず `isDarkMode()` を参照し、`echarts.init(dom, isDarkMode() ? "dark" : undefined)` で初期化する。
  - テキスト・軸線・グリッド線等の色はハードコードせず、テーマ関数・ヘルパー経由でライト用（`#1e293b`/`#334155`/`#64748b`）とダーク用（`#f8fafc`/`#cbd5e1`/`#94a3b8`）を切り替える。

#### 4.10.2 ボタン配置 & 配色規約
* **ヘッダーアクションバーへの集約**:
  - 画面やテーブルに対する主操作ボタン（再読み込み、新規追加、ポーリング作成、レポート表示、一括削除など）は、**画面上部ヘッダー（またはアクションバー）の右側**に集約配置する。
  - テーブル下部のフッター領域にリロードや全選択ボタン等の操作系ボタンを配置することは禁止し、フッターはページネーション専用とする。
* **行単位（コンテキスト）アクションの配置**:
  - トピック文字列のクリップボードコピーや個別詳細表示など、特定レコードに紐づくアクションはテーブルの行セル内にアイコンボタン（ホバー表示または常時表示）として配置する。
* **意味論的カラーパレット（Subtle Tint Styling）**:
  - ボタンは高彩度のべた塗り（Solid fill）を避け、ライトモードでの高い文字コントラストとダークモードでの落ち着いた調和を両立する「半透明・淡色背景＋境界線＋濃色テキスト」のパレットに統一する。
    - **基本・再読み込み (Neutral)**: `bg-white dark:bg-slate-800 border-slate-300 dark:border-slate-700 text-slate-700 dark:text-slate-200 hover:bg-slate-100 dark:hover:bg-slate-700`
    - **作成・追加 (Primary/Add)**: `bg-blue-50 dark:bg-blue-950/40 border-blue-300 dark:border-blue-800/60 text-blue-800 dark:text-blue-300 hover:bg-blue-100 dark:hover:bg-blue-900/40`
    - **レポート・分析 (Success/Report)**: `bg-emerald-50 dark:bg-emerald-950/40 border-emerald-300 dark:border-emerald-800/60 text-emerald-800 dark:text-emerald-300 hover:bg-emerald-100 dark:hover:bg-emerald-900/40`
    - **ツール・DAG (Indigo)**: `bg-indigo-50 dark:bg-indigo-950/40 border-indigo-300 dark:border-indigo-800/60 text-indigo-800 dark:text-indigo-300 hover:bg-indigo-100 dark:hover:bg-indigo-900/40`
    - **削除・クリア (Danger/Delete)**: `bg-rose-50 dark:bg-rose-950/40 border-rose-300 dark:border-rose-800/60 text-rose-800 dark:text-rose-300 hover:bg-rose-100 dark:hover:bg-rose-900/40`
    - **無効状態 (Disabled)**: `opacity-40 cursor-not-allowed`

#### 4.10.3 テーブル表示 & 操作標準
* **全列ソート対応 (Universal Column Sorting)**:
  - テーブルのヘッダーカラムはすべてクリックによる昇順・降順ソートに対応させる。
  - ヘッダー右側に Lucide アイコン（`ArrowUp`, `ArrowDown`、非ソート時は半透明の `ArrowUpDown`）を配置し、現在のソート状態を一目で把握できるようにする。
* **境界線の洗練と行ハイライト**:
  - 不要な太い枠線や区切り線を排除し、繊細なボーダー（`divide-y divide-slate-200/80 dark:divide-slate-800/40`）または境界線なしの余白中心デザインとする。
  - 行選択時のハイライトは `bg-cyan-50 dark:bg-cyan-950/40 text-cyan-900 dark:text-cyan-100` を適用する。
* **ステータス & ログレベルバッジの統一**:
  - ノード状態（State）、ポーリング状態/レベル（Polling State/Level）、イベント・ログ（Event Logs）、各種レポート等、全画面における状態・重要度の表示は、日本語モードであっても**イベント・ログ基準の英語大文字表記（`HIGH`, `LOW`, `WARN`, `INFO`, `NORMAL`, `REPAIR`, `OFF`, `UNKNOWN` 等）に完全統一**する。バッジやセレクトボックス等で日本語（「注意」「軽度」「復帰」など）に翻訳・表示ゆれさせない。
  - 状態（State）や重要度（Level）の表示は、すべて「色付き丸ドット（`h-1.5 w-1.5 rounded-full shrink-0`）＋極小タグ（`rounded px-1.5 py-0.5 text-[9px] font-bold uppercase border leading-none`）」スタイルで統一する。
    - **Normal / Info**: 緑・青ドット（`bg-emerald-500` / `bg-sky-500`）＋薄緑/青バッジ（`bg-emerald-50 text-emerald-700 border-emerald-200 dark:bg-emerald-950/40 dark:text-emerald-300 dark:border-emerald-800/60` または `sky`）
    - **Warn / Low**: 橙ドット（`bg-amber-500`）＋薄橙バッジ（`bg-amber-50 text-amber-700 border-amber-200 dark:bg-amber-950/40 dark:text-amber-300 dark:border-amber-800/60` / `bg-amber-100 text-amber-800 border-amber-300 dark:bg-amber-500/10 dark:text-amber-400 dark:border-amber-500/30`）。WARN の配色は厳格に Amber（`#f59e0b`）に統一し、Orange や黄緑色への分岐を禁止する。
    - **High / Error**: 赤ドット（`bg-rose-500`）＋薄赤バッジ（`bg-rose-50 text-rose-700 border-rose-200 dark:bg-rose-950/40 dark:text-rose-300 dark:border-rose-800/60` / `bg-rose-100 text-rose-800 border-rose-300 dark:bg-rose-500/10 dark:text-rose-400 dark:border-rose-500/30`）
    - **Repair**: 青緑/シアン・青ドット（`bg-cyan-500` / `bg-sky-500`）＋薄青バッジ（`bg-cyan-50 text-cyan-700 border-cyan-200 dark:bg-cyan-950/40 dark:text-cyan-300 dark:border-cyan-800/60`）
    - **Debug / Unknown / Off**: 灰ドット（`bg-slate-500`）＋薄灰バッジ（`bg-slate-100 text-slate-600 border-slate-200 dark:bg-slate-800 dark:text-slate-400 dark:border-slate-700`）
* **数値・メトリクス等の色分け原則**:
  - 単なるパケット数や回数などの列を無意味に列単位で色分けすることは禁止する。
  - 所要時間（ミリ秒・秒）やリソース使用率（CPU・メモリ負荷）など、「閾値を超えると問題となる数値」についてのみ、高負荷・長時間を強調する色分け（緑→黄→赤）を適用する。

#### 4.10.4 ナビゲーション & ダッシュボードレイアウト構造
* **左側サイドバーナビゲーション (`w-60`)**:
  - サブカテゴリや複数プロトコル・ログ種別を切り替える画面（LogView, ReportView, ListView, OTelView, MQTTView等）は、上部タブではなく左側固定サイドバー方式に統一する。
  - 各メニュー項目にはリアルタイム件数バッジを常時配置し、初期表示時に 0 と表示されたままにならないよう画面マウント時に並列ロードする。
* **上部サマリーダッシュボード (`h-64`)**:
  - メインテーブルの上部に高さ `h-64` 前後のサマリーダッシュボードを配置する。
  - 左端に4つのKPIカードを縦一列にコンパクト配置し、右側の広大なエリアを活用して状態分布円グラフやTop N横棒グラフ、散布図などを並列表示する。

#### 4.10.5 多言語対応・国際化 (i18n) 標準規約
* **バックエンド国際化アーキテクチャ (`backend/internal/i18n`)**:
  - **CLI設定 & ロケール自動判定**:
    - `-lang` コマンドライン引数（`en` または `ja`）による言語指定をサポート。
    - `github.com/jeandeaual/go-locale` を利用した OS ロケールの自動検出および英語（`en`）フォールバック機構を具備。
  - **翻訳エンジン & マスターキー管理**:
    - マスターキーを英語文字列として管理（`Trans(key)`）。設定言語が `ja` の場合は対応する日本語訳を返却し、未登録キーや非対応言語の場合は英語キーをそのままフォールバック。
    - `sync.RWMutex` によるスレッドセーフな言語設定・取得（`SetLang(l)`, `GetLang()`）。
  - **ローカライズ対象イベントログ & システム通知**:
    - トポロジー変更、ノード・ポーリング・ライン・ネットワーク・描画アイテム等の CRUD イベントログ、ARP監視イベント、ストレージ/メモリ/CPU高負荷等のリソース警告、各種レシーバーの起動・停止メッセージを動的に多言語化。
* **フロントエンド国際化基盤 (`svelte-i18n`)**:
  - `svelte-i18n` による多言語管理。サポート対象は日本語（`ja`、デフォルト）および英語（`en`）。
  - 選択中のロケールは `localStorage` の `twsnmp_locale` に永続化し、上部ナビゲーションバーの言語切替ボタンから即座に変更可能。
* **100% 翻訳キー同期規約 (Key Parity)**:
  - `frontend/src/locales/ja.json` と `frontend/src/locales/en.json` は厳格に 1:1 のキー同期を維持し、片方に存在するキーは必ずもう片方にも定義する。
  - Svelte テンプレート内への非英語・非日本語文字列のハードコードを禁止し、すべて `$_('...')` または動的ガード（`(get(locale) || 'ja').startsWith('ja') ? ... : ...`）経由で表示する。
* **共通ユーティリティ & フォーマット標準 (`common.ts`)**:
  - **状態名解決 (`getStateName(state, t)`)**: 現在のロケールに応じて状態名称（`重度障害` / `High Severity`、`軽度障害` / `Low Severity`、`注意` / `Warning`、`正常` / `Normal`、`復旧` / `Repaired`、`不明` / `Unknown`）を動的解決。
  - **所要時間フォーマット (`renderDuration(sec)`)**: 日本語表示時は「X日 Y時間 Z分 W秒」、英語表示時は「Xd Yh Zm Ws」を動的に生成。
  - **メタデータコレクション (`stateList`, `iconList`, `addrModeList`)**: 英語メタデータフィールド（`textEn`, `nameEn`）およびアクセサ（`getIconName(val)`, `getAddrModeName(val)`）を完備。
* **Canvas およびテレメトリチャートの国際化 (`map.ts`, `vpanel.ts`, `echarts`)**:
  - p5.js Canvas 描画エンジンおよび ECharts のツールチップ・軸ラベルは、`(get(locale) || 'ja').startsWith('ja')` によりアクティブ言語を動的判定して描画。

#### 4.10.6 GeoIP データベース管理標準
* **データベース形式**: MaxMind GeoLite2 / GeoIP2 City & ASN バイナリデータベース（`.mmdb`）。
* **UI & 自動検出**:
  - ドラッグ＆ドロップ対応のアップロード UI。
  - ファイル種別（City / ASN）およびバージョン・ビルド日時の自動パースと表示。

---

### 4.11 認証 & マルチユーザー管理

* **URL パラメータ自動ログイン & セキュリティクリーンアップ (`twsnmpmw` 連携)**:
  - URL クエリパラメータによる自動ログイン（`token=<JWT>` によるトークン認証、または `user=<UserID>&password=<Password>` によるID/パスワード認証）に対応。
  - `view` パラメータ（`map`, `location`, `list`, `logs`, `otel`, `mqtt`, `reports`, `system`, `pki`）による初期表示画面のダイレクト指定に対応。
  - 認証処理後、ブラウザのアドレスバー履歴（`window.history.replaceState`）から認証パラメータ（`UserID`, `Password`, `user`, `password`, `token`）を自動的に削除・クリーンアップし、認証情報の漏洩や履歴残存を防止。
  - 外部統合ツール（`twsnmpmw` 等のマルチウィンドウ統合マネージャーや運用ポータル）からのシームレスなシングルサインオンおよび画面直接遷移をサポート。

---

### 4.12 レガシーデータストアマイグレーション (TWSNMP FC -> TWSNMP NEO)

* **CLI マイグレーション機能 (`-import-fc`)**:
  - TWSNMP FC のデータストアを抽出し、クリーンにコンパクションした TWSNMP NEO データストアへ自動変換・移行する。
  - **CLI フラグ**:
    - `-import-fc <path>`: 移行元 TWSNMP FC のデータディレクトリパスまたは `twsnmpfc.db` パス。
    - `-datadir <path>`: 移行先 TWSNMP NEO のデータディレクトリパス (デフォルト: `./data`)。
    - `-import-events`: 過去のイベントログの移行有無 (デフォルト: `true`)。
    - `-force`: 移行先に `twsnmpneo.db` が既に存在する場合に強制上書きする。
    - `-run-after-import`: マイグレーション完了後、そのまま TWSNMP NEO サービスを起動する。
* **DB コンパクション & 抽出移行**:
  - 肥大化した bbolt DB ファイルの直接コピーではなく、有効な設定・エンティティ（`config`, `nodes`, `lines`, `networks`, `items`, `pollings`, `users`, `eventlog`）のみを抽出し、新規に最適化された `twsnmpneo.db` を再構築。
  - マップ設定のログ保存形式を自動的に `parquet` に移行。
  - DB サイズ削減率（%）および移行レポートをコンソールに出力。
* **アセットファイルの自動コピー**:
  - カスタムアイコンおよび背景画像 (`icons/` / `images/` -> `images/`) の自動コピー。
  - GeoIP データベース (`geoip.mmdb`) の自動コピー。
  - ユーザー定義 MIB (`mib.txt`, `extmibs/`) の自動コピー。
  - カスタム監視/通知スクリプト (`cmd/`) の実行権限 (`0755`) 保持自動コピー。
  - 内蔵化・不要ファイル (`yasumi.txt`, `services.txt`, `mac-vendors-export.csv`, `tlsparams.csv`, `polling.json`, `mail_*.html`, `cert.pem`, `key.pem`) の自動除外。

---

### 4.14 サービス対応 & CLI 管理（Windows & Linux）

* **Service Control Manager (SCM) 完全連携 (Windows)**:
  - `golang.org/x/sys/windows/svc` および `golang.org/x/sys/windows/svc/mgr` を採用。
  - サービスメタデータ:
    - サービス名: `twsnmpneo`
    - 表示名: `TWSNMP NEO Service`
    - 説明: `TWSNMP NEO Network Management Service`
  - `svc.IsWindowsService()` による動的環境検知。SCM から起動された場合、作業ディレクトリを自動的に実行ファイルパスへ変更（`System32` 起因のパス解決問題を防止）。
  - SCM の状態遷移（`StartPending`, `Running`, `StopPending`, `Stopped`）および停止シグナル（Stop / Shutdown）に応じた graceful shutdown（bbolt, parquet, 各種レシーバー・サーバーの正常コミット終了）。
* **Linux systemd 完全連携**:
  - systemd ユニットファイル（`/etc/systemd/system/twsnmpneo.service`）をコマンドラインから自動生成・配置・管理。
  - ユニットファイル設定:
    - `Type=simple`（既存の `SIGTERM` シグナルハンドラーによるグレースフルシャットダウンと完全整合）
    - `Restart=always`、`RestartSec=5s` による異常終了時の自動再起動
    - `LimitNOFILE=65536` によるソケット・ファイルディスクリプタ上限設定
    - 相対パス（`-datadir` 等）の自動絶対パス展開および `WorkingDirectory` の適正化
  - ライフサイクル管理: `systemctl` コマンド（`daemon-reload`, `enable`, `disable`, `start`, `stop`, `is-active`, `is-enabled`）の自動実行。
  - 権限および環境チェック: root/sudo 権限（`os.Geteuid() == 0`）および systemd (systemctl) の事前検証。
* **コマンドライン管理（Windows / Linux 統一 CLI）**:
  - `twsnmpneo service install [options]`: SCM または systemd にサービス登録。同時指定された設定引数（`-datadir`, `-port`, `-tls` 等）を保持し、相対パスは自動的に絶対パスに解決して登録。
  - `twsnmpneo service install -auto`: 自動起動設定（SCM: Automatic / systemd: `systemctl enable`）。
  - `twsnmpneo service install -delayed`: 遅延自動起動設定（SCM: Automatic (Delayed Start) / systemd: `systemctl enable`）。
  - `twsnmpneo service remove` / `uninstall`: 稼働中であれば停止・無効化した上でサービス登録・ユニットファイルを削除。
  - `twsnmpneo service start`: サービスを開始（SCM / `systemctl start`）。
  - `twsnmpneo service stop`: サービスを停止（SCM / `systemctl stop`）。
  - `twsnmpneo service status`: サービス稼働状態（`Running (Automatic)`, `Stopped (Manual)`, `Not Installed` 等）を照会・表示。
  - フラグ形式（`-service <action>`, `-service-auto`, `-service-delayed`）も互換サポート。
* **セルフアップデート時のサービス自動再起動連携**:
  - サービス稼働中のセルフアップデート適用時、直接子プロセスを spawn すると SCM 管理外の孤立プロセスとなってポートや bbolt DB（`twsnmpneo.db`）がロック競合するため、サービス環境では**遅延 SCM 再起動コマンド（`timeout /t 3 & sc start twsnmpneo`）をデタッチ起動し、自サービスは SCM に正常停止（`svc.Stopped`）を通知して終了**。
  - SCM 管理下で最新バイナリが正規サービスとして自動再開し、Web UI からのワンクリックアップデートが完結。
* **プラットフォーム分離**:
  - `//go:build windows`、`//go:build linux`、`//go:build !windows && !linux` により完全分離。macOS / Docker 環境等では分かりやすいエラーメッセージを返却し、ビルドやテストへの影響を遮断。

### 4.15 公開ダッシュボード & 外部埋め込みシステム

**TWSNMP FC** から移植・大幅拡張された公開ダッシュボード機能：
* **トークン認証による安全な公開アクセス**:
  - `/dashboard/:key` によるログイン不要の読み取り専用アクセス。
  - 機密情報（ノードIPアドレス、MACアドレス、SNMP認証情報、LLM APIキー等）をレスポンス前に自動サニタイズ。
  - 公開 REST API:
    - `GET /public/api/dashboard/:key`: アイテム一覧、サマリーKPI、サニタイズ済みマップトポロジー、最新測定値、時系列ログを返却。
    - `GET /public/api/dashboard/:key/image/:name` / `GET /public/api/dashboard/:key/icon/:id`: 背景画像やカスタムアイコンを安全に配信。
    - `GET /public/api/map/:key`: TWSNMP FC との完全な後方互換エンドポイント。
* **複数アイテム登録（マップ & ポーリング）**:
  - 「ネットワークマップ」や特定のノードの「ポーリング」を複数選択してカスタムタイトル付きで登録可能。
  - 上部タブバーにより、マップと各ポーリングメトリクスを瞬時に切り替え表示。
* **twFathom 風モダンダッシュボード & ドラマ風緊急警報画面**:
  - **上部 KPI カード群**: 5段階状態（重度障害、軽度障害、注意、復旧、正常）の均等グリッドピル表示により視認性と余白バランスを最適化。ノード状態、ポーリング状態、24時間受信ログ、AI異常検知スコア・件数を常時俯瞰。
  - **日英バイリンガル対応 (i18n)**: ヘッダー部の言語切替ボタンにより日本語/英語を即座にトグル可能。永続化ストレージと連動し、日付書式やチャート、アラート文言を含め全テキストを多言語化。
  - **時系列推移チャート**: ECharts による滑らかなグラデーション折れ線・エリアチャート（データズーム、ホバーツールチップ付き）。
  - **緊急警報画面 (Drama Alert Overlay - アイテム別設定可能)**:
    - 黄色と黒のハザードストライプ、赤点滅パルス背景、異常対象・値・発生回数・初検/終検時刻表示、DISMISS（警報確認）ボタンを備えた TV ドラマ風緊迫オーバーレイ。
    - 登録アイテムごとに警報発火条件を個別に設定可能:
      - マップ画面: 指定レベル以上（注意以上 または 重度のみ）の障害ノードが存在する場合に発火。
      - ポーリング画面: 当該ポーリングで障害が検知された場合（注意以上 または 重度のみ）に発火。
    - Web Audio API による電子警告音（Beep音、デフォルトOFF、アイテム毎にON/OFF可能、自動停止タイムアウト付き）。
* **外部サイト埋め込み（iframe）対応**:
  - 公開ルートでは `X-Frame-Options` を解除し、`Content-Security-Policy: frame-ancestors *` を設定して Wiki、社内ポータル等への自由な iframe 埋め込みを保証。
  - `?embed=true` クエリパラメータによるヘッダー縮小・余白最適化コンパクト表示モード。
  - システム設定画面での iframe 埋め込みタグワンクリックコピー機能。

### 4.16 冗長化（Active-Standby HA）システム

Windows・macOS・Linux・Docker・クラウド環境で OS を問わず動作し、外部ロードバランサ（LB）や Keepalived（VRRP）とも透過的に連携できる自律型 Active-Standby 冗長化機能（`backend/internal/ha`）：

* **自律フェイルオーバー & 外部ヘルスチェック連携**:
  - **OS 非依存のピア協調動作**: Active と Standby の `twsnmpneo` 同士が直接ハートビート監視とデータ Pull 同期を行い、Active ダウン時に Standby が自律的に Active へ昇格してポーリング監視・通知・ログ保存を引き継ぐ。
  - **認証不要の LB / VIP 用ヘルスチェック (`GET /api/health?ha=active`)**: `active` 稼働時（および HA 無効 `standalone` 時）は `200 OK`、`standby` 待機時は `503 Service Unavailable` を返却（通常の `GET /api/health` は両系とも `200 OK` と `role` 情報を返却）。クラウド LB・HAProxy・Nginx・Keepalived は切替認証情報を持たず、このエンドポイントの `200`/`503` を参照するだけで通信先・VIP を自動切替できる。
* **ローカル分離設定 & ピア間暗号認証**:
  - **ノード固有設定の分離 (`<datadir>/ha.json`, 権限 `0600`)**: DB 同期で自身の対向 URL や優先度が上書きされないよう、HA 設定（有効化、ノードID、優先度 `primary`/`secondary`、対向 URL、共有鍵、Witness IP、周期設定、Parquet 同期有無、Standby レシーバ動作等）を DB 外に保持。
  - **Web UI と CLI / 環境変数の両対応**: システム設定モーダル（`admin` 権限、256-bit 共有鍵のワンクリック生成・コピー対応）および CLI フラグ／環境変数（`-ha-enable` / `TWSNMP_HA_ENABLE` 等）の双方から設定可能。
  - **リプレイ防止付き HMAC-SHA256 署名 & 対向 IP 制限**: ピア間 API（`/api/ha/peer/*`）は `X-HA-Timestamp`（±60秒検査）、`X-HA-Nonce`（リプレイ拒否キャッシュ）、`X-HA-Signature`（リクエスト＋ボディ SHA-256 の HMAC-SHA256 署名）と対向ホスト／IP 制限で保護し、共有鍵平文をネットワーク上に流さない。
* **スプリットブレイン防止・非プリエンプト復帰・計画 Switchover**:
  - **Witness（証人）疎通ガード**: ハートビート連続失敗検知時、設定された `witness_ips`（未指定時は登録済み監視対象ノードから最大3台）への Ping / TCP 疎通が1つ以上成功した場合のみ自動昇格し、Standby 自身のネットワーク孤立による二重 Active を防止。
  - **二重 Active 検知時の自動降格**: ネットワーク分断復旧時などに両系 Active を検知した場合は、`epoch`（世代番号）＞ `priority`（`primary` > `secondary`）＞ `node_id` 辞書順の優先ルールにより敗者側が即座に Standby へ自動降格。
  - **非プリエンプト復帰 (`nopreempt`) と手動 Switchover**: 障害復旧した旧 Active は対向が Active 稼働中であれば自動的に Standby として起動・同期してデータ巻き戻しを防ぎ、Web UI の「手動切替（Switchover）」実行時にバッファフラッシュ→最終差分同期→降格／昇格を無停止で遂行する。
* **データ同期・二重通知抑止・Standby 制御・相互監視アラート**:
  - **同期対象**: `twsnmpneo.db`（`tx.CopyFile` 安全スナップショット）、付帯アセット（`images/`, `extmibs/`, `geoip.mmdb`）、およびフラッシュ済み `logs/*.parquet` のファイル差分（狭帯域向けに Parquet 同期 ON/OFF 選択可、大容量ローカル LLM は対象外）。
  - **二重通知抑止 (`lastNotifyTime`)**: 最終通知済みイベント時刻を `bbolt` に永続化し、再起動やフェイルオーバー昇格時に過去1時間分の通知が再送される問題を防止。
  - **Standby 待機制御とレシーバモード**: Standby 中はポーリング・通知・トポロジー監視・AI 異常計算および変更系 API（`409 Conflict`）を停止。レシーバは DB/Parquet への保存を停止し、ソケット挙動として `silent_drop`（既定：Dual-Send 機器への ICMP Port Unreachable 抑止）と `close`（ポート閉鎖）を選択可能。
  - **HA 相互死活監視と連携テンプレート**: 昇格・降格時だけでなく、Active が Standby の応答断・同期遅延（`warn`）および復旧（`repair`）を自動検知してイベントログ記録＆通知を実行。また `deploy/ha/` に Docker Compose + HAProxy、Nginx LB、Keepalived の実践設定例を同梱。

### 4.17 組み込み Web Application Firewall (Coraza WAF)

**OWASP Coraza v3** と組み込み **OWASP Core Rule Set (CRS) v4**（Pure Go / CGO 不要）により、メイン Web/API サーバー（`backend/internal/api/server.go`）を保護する組み込み WAF（`backend/internal/waf`）：

* **3 段階の動作モードと未使用時オーバーヘッドゼロ**:
  - `off`（既定・Coraza エンジンをコンパイルせず起動時間/メモリ消費ゼロ）、`detection`（`SecRuleEngine DetectionOnly`）、`on`（`SecRuleEngine On`）を切替可能。
  - 管理者専用 Web UI（`ConfigModal.svelte` 内 `ConfigTabWaf.svelte`）、REST API（`GET/POST /api/waf/config`, `POST /api/waf/stats/reset`, `GET /api/waf/status`）、CLI フラグ／環境変数（`-waf-mode` / `TWSNMP_WAF_MODE`, `-waf-trusted-proxies` / `TWSNMP_WAF_TRUSTED_PROXIES`）で設定可能。
  - 設定（`WAFConfEnt`）は `MapConfEnt` から分離して bbolt（`config/wafConf`）に保存し、`admin` 権限のみ更新可能としつつ HA レプリケーションおよび Standby 昇格時の自動リロードに対応。
* **安全なボディ復元と誤検知対策**:
  - `MaxRequestBodyKB` 上限内で検査したリクエストボディを `io.MultiReader` で `req.Body` に差し戻し、後続の JSON / マルチパートハンドラを破壊しない。
  - 静的 SPA アセット、WebSocket、ACME HTTP-01 チャレンジ、HMAC 認証済み HA 同期（`/api/ha/peer/*`）はファストパス除外（PKI 専用 HTTP/EST/ACME サーバーおよび OTel レシーバは対象外）。
  - `ApplyTWSNMPPreset`（既定 `true`）により、有効な JWT 認証済みリクエストに限り運用系 API（`/api/ai/`, `/api/pollings`, `/api/logs/`, `/api/otel/`, `/api/tools/`, `/api/mib/`, `/api/conf/`, `/api/system/backup`, `/api/import/`, `/api/mcp`, `multipart/form-data`）のボディ検査をスキップし、数値 IP の Host ヘッダを検知する CRS ルール `920350` を除外。
* **IP 偽装防止と Parquet ログ検索・分析画面 (`WAFView.svelte`)**:
  - `TrustedProxies`（CIDR リスト）に一致するプロキシ経由時のみ `X-Forwarded-For` / `X-Real-IP` を信頼し、未設定時は常に `RemoteAddr` を採用。
  - 1 リクエスト最大 1 件に集約してメモリ内リングバッファ（最大 50 件）へ記録し、新規イベント記録時に `datastore.GetLoc` でアクセス元 IP の GeoIP 位置情報（`src_loc`）を解決したうえで `EventLog`（bbolt）ではなく **Apache Parquet（`type: "waf"`）** へ永続化し、統合ログビューおよび専用レポートモーダル（`WafReportModal.svelte`：国別集計・GeoIP マップタブを含む）で可視化・検索・CSV 出力が可能。
  - 組み込み WAF 専用ポーリング（`type: "waf"`、`stats` / `log` モード）および日英テンプレートを備え、検知数・ブロック数・稼働状態の監視、アラート通知、AI 異常検知と連携可能。

---

## 5. テスト & 品質保証方針

* **テストカバレッジ**: Go バックエンドの全主要パッケージ（`polling`, `datastore`, `importer`, `receiver`, `api`, `report`, `pki`, `discover`, `topology`, `ha`）において C1カバレッジ（分岐網羅）80%以上を維持する。
* **テストの独立性**: 外部ネットワーク通信、ハードウェア機器、LLM API等はすべてモック/フェイクサーバーに抽象化し、自律的にCI環境で実行可能とする。
* **レースコンディション検証**: すべての自動テストは `go test -race ./...` をパスすること。
* **フロントエンド品質**: TypeScript strict mode、Svelte a11y 警告ゼロ、本番ビルドの正常終了を保証する。
* **E2E テスト（Playwright）**: `e2e/` 配下の自動テストスイート（認証・RBAC、全画面スモーク、マップキャンバス、公開ダッシュボード、i18n/テーマ切替）を分離されたテストサーバー上で実行し、さらに日英ドキュメントスクリーンショット自動取得（`e2e/scripts/capture-docs.ts`）をサポートする。

---

## 6. 実装ロードマップ & 進捗状況

```mermaid
flowchart TD
    M1["Milestone 1: SPEC.md & SPEC-ja.md SSOT 策定・同期 (完了)"] --> M2["Milestone 2: フロントエンド基盤・統合ナビゲーション (完了)"]
    M2 --> M3["Milestone 3: map.ts / vpanel.ts / 要素エディタ移植 (完了)"]
    M3 --> M4["Milestone 4: ノード詳細・ポーリング・診断ツール (MIB/Ping/gNMI) (完了)"]
    M4 --> M5["Milestone 5: 統合ログ・各種レシーバー・OTel・MQTT (完了)"]
    M5 --> M6["Milestone 6: レポートスイート (IPAM広域ヒートマップ・デバイス・フロー等) (完了)"]
    M6 --> M7["Milestone 7: システムリソースモニター刷新・トポロジー探索・連動削除 (完了)"]
    M7 --> M8["Milestone 8: プライベートPKI Web運用・通知エンジン完全検証・FC移行UI (次フェーズ)"]
```

1. **Milestone 1〜7 (実装済み)**:
   - コアアーキテクチャ刷新、p5.js マップおよび 3D パネルの完全移植。
   - 統合 `ListView` による全要素管理・孤立アイテム救済。
   - 各種レシーバー（Syslog, TRAP, NetFlow v5/v9/IPFIX, sFlow, ARPWatch, OTel, MQTT）の稼働および Parquet ストレージ保存。
   - ログ画面の機能拡張（1万件取得、ページネーション、全列ソート、ヒストグラム連動、総合レポートモーダル）。
   - 専用 `OTelView`（散布図、スパン階層、サービスDAG）および専用 `MQTTView`（統計、ログ、7系統レポート）。
   - MIBサブシステムおよびTRAPのOID名前解決。
   - 複数サブネット対応 IPAM（ECharts集約ブロック＋ドリルダウン展開）。
   - トポロジー探索エンジン (`FindNeighborDialog`)、SW-HUBライン一括管理 (`NetworkLinesDialog`)、Shift+クリックによる新規ライン作成。
   - ノード削除時のポーリング・ライン自動連動削除と孤立データ自動クリーンアップ。
   - TWSNMP FK準拠のシステム画面リソースモニター（CPU/メモリ/ゴルーチン/ディスク時系列テレメトリ）。
2. **Milestone 8: 残存ステップ & 最終検証**:
   - プライベートPKI（証明書発行・一覧・ダウンロード・ACME/SCEP）のWeb UI運用機能の実装・連携。
   - 通知ディスパッチャー（Email, Slack, LINE, Teams, Webhook）の実送出検証およびテスト送信UIの整備。
   - 旧FCデータベースインポーターのUI実行・変換結果確認フローの結合。
   - バックエンド全パッケージのテストカバレッジ80%達成および `-race` による完全検証。
