---
title: はじめてのTWSNMP NEO
layout: default
---

[English (英語版はこちら)](./index.html) | [ライフサイクル（リリース・導入・自動更新）](./lifecycle_ja.html) | [冗長化 (HA)](./ha_ja.html) | [WAF (Coraza)](./waf_ja.html) | [MCP仕様](./mcp_ja.html) | [AIプロンプト](./prompt_ja.html)

# はじめてのTWSNMP NEO
次世代コンテナネイティブ・Webベース ネットワーク管理システム

![](./images/appicon.png){: width="200"}

---

## 1. はじめに

**TWSNMP NEO** は、長年にわたり日本のネットワーク管理で親しまれてきた **TWSNMP** シリーズの最新進化版です。
コンテナ版 **TWSNMP FC** のポータビリティと、デスクトップ版 **TWSNMP FK** の高度な可視化・AI連携機能を完全に統合し、最新の Web 標準（Go 1.27+ / Svelte 5 / TypeScript）で再構築されました。

![](./images/ja/readme_hero_banner.png)

### 主な特徴
- **ブラウザだけで完結する高度な運用**: インストール不要でPCやタブレットのブラウザからアクセス可能。
- **p5.js・実機パネル & 3D WebGL マップ**: スイッチングハブの物理ポートやLED点灯状態、12ベンダー35機種以上の組み込みカタログとカスタム筐体キャリブレーションを備えた**実機パネル表示モード**、および 3D ハードウェアパネルをリアルに再現。
- **ネットワーク構成図（`nwdiag`）レポート & PlantUML エクスポート**: サブネットバスバー・VLANグルーピング・マルチホームルーター橋渡し・リーフ集約に対応したインタラクティブ SVG 構成図（SVG/PNG出力）および PlantUML `nwdiag` エクスポート。
- **GIS 位置情報マップ (MapLibre)**: 国土地理院やOpenStreetMap等の各種地図タイル上にノードを配置し、広域ネットワークの物理配置を直感的に監視。
- **公開ダッシュボード & 外部埋め込み**: トークン認証による安全な公開画面（`/dashboard/:key`）。複数アイテム（マップ、ポーリング）の自動ローテーション、twFathom風KPIカード、TVドラマ風緊急警報画面（Drama Alert Overlay）と電子警告音、および Wiki/社内ポータル向け iframe 埋め込みに対応。
- **TWAgent & AI セキュリティ監査 (`twagentneo`)**: クロスプラットフォームエージェントの自動認識、リアルタイムテレメトリ、Sigmaルール検知＋ローカルAI判定、ファイル整合性監視 (FIM)、CIS ベンチマークセキュリティ設定診断 (SCA)。
- **Apache Parquet 列指向ストレージ & 高速コンパクション**: 数百万件の Syslog、TRAP、NetFlow、sFlow を高速圧縮保存し、インメモリキャッシュと Parquet 自動結合（コンパクション）により瞬時に検索・集計。
- **安全なデータベース運用 & 自動バックアップ**: トランザクションセーフなスナップショットによる定期バックアップ・自動世代管理、Web UIからの即時バックアップ/ダウンロード/復元管理、およびCLIオフライン復元・DB圧縮に対応。
- **マルチLLM & 内蔵 MCP サーバー (48 ツール)**: 生成AI（Gemini, OpenAI, Claude, Ollama）と Model Context Protocol (MCP) を標準搭載し、AIによるログ原因調査、ノード・ポーリング管理、NetJSON トポロジー・差分取得、マルチレイヤー候補リンク探索・承認、NetFlow・AI異常スコア確認、ポーリング相関分析、OTel APM/トレース取得を支援。
- **ゼロ依存プライベート PKI & SSH 一括運用**: ブラウザから即座に Root CA を立ち上げ、ACME/SCEP による証明書自動配布や SSH 経由のワンクリック証明書デプロイ、共通認証プロファイルを用いた複数ノードへの SSH 一括コマンド実行・設定バックアップを実現。
- **NetJSON・階層型 IPAM & RADIUS**: 標準 NetJSON（`NetworkGraph` / `DeviceMonitoring`）相互運用、空きIP自動払い出し対応の階層型 IPv4/IPv6 IPAM、アクティブ RADIUS / 802.1X 監視、ノードグループ・メンテナンスウィンドウに対応。
- **高可用性（Active-Standby HA）**: OS 非依存の内蔵 Active/Standby 冗長化。自律フェイルオーバー、Witness によるスプリットブレイン防止、HMAC 認証付きデータレプリケーション、計画切り替えに対応（[冗長化ガイド](./ha_ja.html)）。
- **組み込み Coraza WAF**: Pure-Go 版 OWASP Coraza v3 + CRS v4 を内蔵。Parquet ログ永続化、WAF 分析ビュー、1クリックルール無効化、内蔵 `waf` ポーリングに対応（[組み込み WAF ガイド](./waf_ja.html)）。

---

## 2. インストールと起動

TWSNMP NEO は、Docker コンテナ、Homebrew、Windows サービス、単一実行バイナリとして多様な環境で動作します。

![](./images/twsnmpneo_lifecycle_infographic.jpg)

> 📖 **詳細ガイド**: 各プラットフォームごとの詳細なセットアップ手順や自動更新の仕組みについては **[ライフサイクルガイド（リリース・導入・自動更新）](./lifecycle_ja.html)** をご覧ください。

### Docker による起動（推奨）

最も簡単な起動方法は Docker です。データ保存用ディレクトリをマウントして起動します：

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

起動後、ブラウザで `http://<ホストのIP>:8080` にアクセスします。

### Docker Compose による起動

`docker-compose.yml` を作成して管理することも可能です：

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

```bash
docker compose up -d
```

### Homebrew (macOS / Linux)

macOS や Linuxbrew では Homebrew Tap より手軽に導入可能です：

```bash
brew install twsnmp/tap/twsnmpneo
twsnmpneo -datastore ./data -port 8080
```

> **注意 (macOS):** macOS Sequoia 以降ではローカルネットワークプライバシー制限により、非バンドルの CLI バイナリを一般ユーザー権限で起動すると ARP テーブルが取得できない場合があります。**ARP Watch** や特権ポート（Syslog `514`、SNMP TRAP `162`）を利用する場合は `sudo twsnmpneo -datastore ./data -port 8080` のように `sudo` 付きで起動してください。

### Windows (スタンドアロン & Windows サービス常駐)

[GitHub Releases](https://github.com/twsnmp/twsnmpneo/releases) より `twsnmpneo_windows_amd64.zip` をダウンロード・展開し、管理者権限のコマンドプロンプトや PowerShell から Windows サービスとして登録・常駐化できます：

```powershell
# サービス登録（OS起動時に自動起動）
.\twsnmpneo.exe service install -service-auto -datastore C:\twsnmpneo\data -port 8080

# サービス開始
.\twsnmpneo.exe service start
```

### Linux (curl インストーラー & systemd サービス常駐)

```bash
# curl ワンライナーインストール
curl -sS https://raw.githubusercontent.com/twsnmp/twsnmpneo/main/install/install.sh | sh

# 特権ポート (514/162) & Rawソケット (Ping) 許可
sudo setcap 'cap_net_bind_service,cap_net_raw+ep' /usr/local/bin/twsnmpneo

# 一般プロセスとして直接起動
twsnmpneo -datastore ./data -port 8080

# または Linux systemd サービスとして登録（OS起動時に自動起動）
sudo twsnmpneo service install -auto -datastore /var/lib/twsnmpneo -port 8080
sudo twsnmpneo service start
```

### スマート自動更新 (Self-Updater)

動作環境を自動検出し、CLI や Web UI から安全に自己更新を実行できます：

```bash
# 更新チェック
twsnmpneo update -check

# 最新バージョンへ即時更新 & プロセス自動再起動
twsnmpneo update -y
```

---

## 3. 画面構成と基本操作

TWSNMP NEO は直感的なシングルページアプリケーション（SPA）です。

![](./images/ja/map_overview.png)

- **上部ヘッダーバー**:
  - **マップ / レポート / PKI / ログ / 設定**: 各機能画面へのワンクリック遷移。
  - **ライト / ダークモード切替**: 視認性に優れたテーマ切り替え。
  - **全体障害ステータス**: 重大・警告・注意の発生件数を常時表示。
- **メインキャンバス**: トポロジーマップのインタラクティブ操作（ズーム、パン、ドラッグ＆ドロップ）。
- **コンテキストメニュー**: ノードやネットワーク（SW-HUB）、ライン、描画アイテムを右クリックして直感的に操作できます。「情報」「編集」「削除」の操作体系が統一され、ノードではMACアドレス登録時のみ「Wake On Lan」が表示されるなど、状態に応じたスマートなメニュー構成になっています。

![](./images/ja/map_context_menu.png)

---

## 4. マップ画面

### ノードとネットワーク（SW-HUB ポートパネル）

- **ノード**: サーバ、ルーター、PC などの機器を表します。状態カラー（緑:正常、黄:注意、赤:障害、灰:停止）で発光・点滅します。
- **ネットワーク（SW-HUB コンテナ & 実機パネル表示モード）**: スイッチングハブの物理ポートをクラシック表示（RJ45ポート・LED・折り返し）または**実機パネル表示モード**で再現します。実機パネル表示モードでは、12ベンダー35機種以上（Cisco, Yamaha, Allied Telesis, Aruba, Buffalo, Fortinet, Juniper, MikroTik, NEC, TP-Link, Ubiquiti, Arista）の組み込みカタログ、SNMP `sysObjectID` による自動モデル判定、リアルタイムポート LED 表示、およびユーザー独自のカスタム筐体キャリブレーションに対応します。また、SNMP 非対応・IP 未設定の**アンマネージドネットワーク**では、TWSNMP FC/FK と同様に各ポートが接続先ノード（紐づけポーリングまたはノード状態）の状態を自動継承します（アンマネージド同士の接続は `up`、未接続ポートは `unknown`）。

![](./images/ja/map_network_ports.png)

![](./images/ja/map_device_panel.png)

ネットワーク（SW-HUB）を右クリックすると専用メニューが開き、情報確認、PING、MIBブラウザー、接続先トポロジー探索、ネットワーク自体の編集、および接続ポートの「ライン編集」を直接実行できます。また、ネットワークをダブルクリック（または「情報」を選択）すると、左サイドバータブ式の **ネットワークレポートモーダル**（概要、ライブポートメトリクス付き VPanel、FDB トポロジーグラフ/テーブル＋AI解説）が開きます。ライン編集ダイアログも検索・ソート・アイコンボタン化により操作性が向上しています：

![](./images/ja/network_context_menu.png)

![](./images/ja/network_report.png)

![](./images/ja/network_report_fdb.png)

登録されているスイッチングハブやネットワークは専用のインベントリ一覧でも管理できます：

![](./images/ja/network_list.png)

### ライン接続とトラフィックフロー

マップ上で2点（ノード・ネットワークの任意の組み合わせ）を Shift+クリックすると、常に新規ライン作成ダイアログが開き、ノード間の複数ラインやネットワークとノード間の複数ポート接続を柔軟に作成できます。ネットワーク上のポートを直接クリックした場合はそのポートが事前選択され、既に使用中のポートも明示されます。既存ラインの編集・切断は、ライン右クリックメニュー、ダブルクリック、ネットワークライン編集ダイアログ、またはライン一覧画面から行えます。ライン編集ダイアログの情報ポーリング選択ではソートとインクリメンタル検索に対応しており、トラフィックポーリングと連動させると送受信トラフィック量に応じた**線の太さ**や**パケットフローアニメーション**が動的に変化します。

![](./images/ja/line_dialog.png)

ライン一覧画面では、接続元・接続先、線幅、検出理由（LLDP/FDB-Edge等）、接続健全性をテーブル形式で確認・編集できます：

![](./images/ja/line_list.png)

### 描画アイテム（全11種類）

マップ上には監視対象機器だけでなく、自由なレイアウト要素（描画アイテム）を配置できます：

![](./images/ja/map_drawitems.png)

1. **矩形 / 楕円**: エリアのグループ化やゾーン分け
2. **テキスト / ラベル**: ネットワーク名や説明文
3. **静的画像**: フロアマップやラック図
4. **クラシックゲージ**: アナログ風の針メーター
5. **円形ラジアルゲージ**: CPU/メモリ使用率等のドーナツ表示
6. **横棒グラフ**: ストレージ残量や帯域利用率
7. **折れ線スパークライン**: トラフィックやレスポンス推移
8. **リアルタイム KPI カード**: ポーリング値（温度、Ping応答時間、パケット数）の巨大数値表示

配置したすべての描画アイテムは、描画アイテム一覧テーブルでも一元管理・編集できます：

![](./images/ja/drawitem_list.png)

### 3D 仮想ハードウェアパネル（vpanel）

スイッチやルーターのノードを右クリックして「仮想パネル」を開くと、WebGL による 3D 筐体が表示されます。

![](./images/ja/map_vpanel_3d.png)

- マウスドラッグで 3D 空間を自在に回転（Orbit Controls）。
- 各ポートの RJ45 コネクタ、Link UP/DOWN 緑 LED、1Gbps+ 通信橙 LED、POWER 青 LED がリアルタイムに点灯します。

### マップキャンバスメニューと自動レイアウト

マップの余白（背景）を右クリックすると、キャンバス操作メニューが開きます：
- **ノード・ネットワーク・描画アイテム・ラインの即時追加**: マップ上の任意の位置に各種要素を追加。
- **全て確認 / 自動発見**: 一括状態更新や自動探索の起動。
- **自動レイアウト**: 複雑に配置されたノード群を、ライン交差最小化アルゴリズムに基づいてワンクリックで自動整列（階層型、マルチティア、クラスター型、VLAN クラスタ、分類型、グリッド整列）。

![](./images/ja/map_auto_layout_menu.png)

### マップ設定と背景画像

マップ設定からマップの全体外観を細かくカスタマイズできます：
- **マップ名 & キャンバスサイズ**: 自動リサイズまたは固定キャンバス解像度の設定。
- **ノードアイコンサイズ**: 1（最小）〜 5（最大）のスライダー調整。
- **背景画像設定**: オフィスレイアウト図や地図画像をアップロードし、座標オフセット（X, Y）やサイズを指定して下敷きに設定。
- **マップデータインポート**: TWSNMP FC / FK / NEO のエクスポートデータや標準 **NetJSON (`NetworkGraph`)** 形式の取り込み・復元。
- **NetJSON / PlantUML エクスポート & トポロジースナップショット**: 現在のトポロジーを NetJSON 形式（`GET /api/topology?format=netjson`）や PlantUML `nwdiag` 形式でダウンロード、プッシュ受信（`POST /api/topology/receive`）、スナップショット保存および構造・状態の差分比較（`Diff`）が可能。
- **管理者専用マップ一括クリア（Danger Zone）**: 管理者ユーザーは現在の要素件数を確認した上で、厳格な確認手順（`CLEAR MAP` 入力＋確認チェックボックス）によりマップ要素（ノード・ネットワーク・描画アイテム・ライン・ポーリング、任意でポーリングログ）を一括クリアできます。

![](./images/ja/settings_map.png)

### 位置情報マップ（GIS / MapLibre）

MapLibre GL を採用し、ノードの緯度・経度情報をもとに実際の地理空間上にノードを配置・監視できる本格的な GIS マップビューを提供します。拠点間ネットワークや物理拠点の配置状況を一目で把握できます。

![](./images/ja/location_map.png)

- **多彩な地図タイルプリセット**: 国土地理院（淡色地図、標準地図、写真）、OpenFreeMap（Dark / Positron）、OSM Bright、MIERUNE Mono、OSM Standard、およびカスタムタイルURL/スタイルJSONに対応。
- **直感的な配置操作**: 未配置ノードのドロップダウン選択配置、地図余白の右クリックによるノード配置ダイアログ、マーカーのドラッグ＆ドロップによる位置変更（即時保存）。
- **初期表示保存 (Save Default View)**: 現在の中心座標とズームレベルを、次回起動時のデフォルト表示位置としてワンクリック保存。
- **位置ロック機能**: 意図しないマーカードラッグを防止する位置ロック / 編集モード切替。
- **ノード状態カラー連動**: ノードの障害レベル（正常、注意、警告、重大）に応じたカラーとアイコン、ラベルを地図上にリアルタイム反映。
- **トポロジーリンク表示**: `Show Links` トグルにより、地理座標が設定されたノード間の接続ライン（`LineEnt`）を状態に応じた色の GeoJSON ラインとして地図上にオーバーレイ表示。

![](./images/ja/location_config.png)

---

## 5. 自動発見とトポロジー探索

### IPレンジ & Seed ベース BFS 自動発見

指定したサブネット（例: `192.168.1.1/24`）に対して高速に Ping/SNMP/ARP スキャンを実行するほか、CIDR 検証付きの **Seed ベース ストリーミング BFS 自動発見** により起点機器からホップ単位で自動探索してマップに登録できます。

![](./images/ja/discover_dialog.png)

実行中はプログレスバー（フェーズ・ホップ数・上限インジケータ、即時停止ボタン）とともに、検出されたポート・サービス種別（SNMP、Web、SSH、Mail、File、RDP、LDAP）の内訳がリアルタイムに表示されます：

![](./images/ja/discover_running.png)

### マルチプロトコル接続先トポロジー探索（Find Neighbor）

スイッチの ARP テーブル、Bridge / Q-BRIDGE MIB FDB テーブル（Cisco VLAN インデックスおよびアンマネージドスイッチ仮想化に対応）、LLDP / CDP / STP、LAG（`dot3ad` / `ifStackTable`）、IPv6 NDP、L3 ルーティング（OSPF/BGP/ISIS/NextHop）、**gNMI OpenConfig**、**読み取り専用 SSH CLI**、およびパッシブ情報（Flow / `twagentneo` / `twpcap` / OTel / Wi-Fi）を統合解析し、ネットワーク（SW-HUB）および通常ノードの双方に対してマルチレイヤー結線候補を提示します。
探索中は **SSE**（`/api/topology/neighbors/:id/stream`）でリアルタイムに進捗とプロトコル別診断結果がストリーミング表示されます。ワイドなダイアログで接続候補の検索・ソート・レイヤー絞り込み（`l2_physical`, `l3_logical`, `flow`, `otel`, `wireless`）・「確実のみ表示」フィルターが可能で、判定理由・融合確信度スコア・根拠（`確実` / `推測`）を確認しながら必要なラインを選択・承認して接続できます（初期状態では誤接続を防ぐため未選択となっています）：

- **判定理由と確信度の見方**:
  - **`LLDP` / `CDP` / `STP`（確実）**: LLDP・Cisco CDP・STP 情報により、対向機器とポートを直接特定できた接続候補です。
  - **`FDB`（確実） / `FDB (N)`（推測）**: スイッチの FDB（MAC アドレステーブル）から検出された接続候補です。該当ポートの MAC アドレス数が 2 件以下の場合は `FDB`（確実）、3 件以上の場合は括弧内に件数を表示して `FDB (N)`（推測：ハブやアップリンク経由で複数端末が存在する可能性あり）となります。
  - **`ARP`（確実） / `ARP (N)`（推測）**: ARP テーブルから検出された接続候補です。該当インターフェース上の ARP エントリ数が 2 件以下の場合は `ARP`（確実）、3 件以上の場合は括弧内に件数を表示して `ARP (N)`（推測）となります。
  - **`Subnet`（推測）**: SNMP で直接の接続情報が得られない場合に、同一サブネットのノードから推測された接続候補です。

![](./images/ja/find_neighbor_dialog.png)

---

## 6. ノード & ポーリング管理

### ノードリストとノード詳細

監視対象ノードの一覧、IP/MACアドレス、ベンダー情報、稼働状態をインベントリリストでリアルタイムに検索・管理できます：

![](./images/ja/node_list.png)

ノードを右クリックして「情報」を選択すると、ホストリソースやシステム稼働状況に加え、そのノードに**設定されているポーリング一覧**が直接確認できます。一覧から直接新規ポーリングを追加したり、各ポーリングの履歴チャートや編集へダイレクトにアクセスでき、上部ボタンからノードプロパティの即時編集も可能です。

![](./images/ja/node_detail.png)

また、右上の「AIノード総合診断」ボタンを押すと、ノードの稼働状態や各種ポーリングの警告内容を LLM が自動的に読み解き、原因と推奨対処アクションを Markdown 形式で分かりやすく提示します（日英言語切替対応）：

![](./images/ja/node_health_ai.png)

### 統合ノード & ネットワークプロパティ編集（2カラム & プロトコル別認証分離）

ノード編集画面とネットワーク編集画面は共通の見通しの良いワイドな2カラムレイアウトに統一され、プロトコル別の認証設定が独立して管理できます：
- **左カラム（基本情報）**: ノード名、IPアドレス、MACアドレス、アドレスモード、アイコン種別（MDI/カスタム画像）または実機パネルモデル選択（ネットワーク）、グループ/タグ（カンマ区切り）、説明、復帰時自動確認チェック。
- **右カラム（プロトコル別通信設定 & 認証情報）**: **SNMP**（v1/v2c/v3・`None`）、**SSH**（ホスト公開鍵検証 TOFU / 固定鍵・共通認証プロファイル適用）、**gNMI**、および Web 監視用の複数 URL 登録をプロトコルごとに分離して設定でき、認証情報の競合を防ぎます。

![](./images/ja/node_dialog.png)

![](./images/ja/network_dialog.png)

### 多彩なポーリングプロトコル

TWSNMP NEO は以下のプロトコル・方式による死活・性能監視に対応しています：
- **PING (ICMP / UDP / Smokeping / MTR)**
- **SNMP (v1 / v2c / v3 - Get / Walk / 表形式)**: Cisco Wi-Fi や 4G/5G モバイル通信向け MIB テンプレートも標準搭載
- **HTTP / HTTPS (ステータスコード / レスポンスタイム / キーワード照合 / SSL証明書 / JSONメトリクス)**
- **AI/LLM エンドポイント監視 (`http`)**: OpenAI互換 API（`/v1/models`）および Ollama（`/api/tags`）の死活・応答時間（`rtt_ms`）・利用可能モデル数（`models`）監視、認証トークン（Bearer / API Key）自動付与
- **OpenTelemetry APM (`otel`)**: OTel メトリック集計（Gauge/Sumの直接集計、min/max/count/elapsed）、分散トレース評価（エラー率、P95所要時間、HTTP 4xx/5xx・gRPCエラー検知）、ハートビート途絶検知
- **TCP / TLS**: ポート開放確認、ハンドシェイク遅延、証明書検証、PQC（耐量子計算機暗号）対応確認（`pqc` モードによるハイブリッド鍵交換や ML-DSA 証明書の検証）
- **RADIUS (`radius`)**: アクティブな RADIUS 認証（`Access-Request` / `Status-Server`）監視および 802.1X アカウンティングセッション監視
- **DNS / NTP クエリ**
- **gNMI (gRPC ネットワーク管理)**
- **STUN (グローバルIP変動・NATタイプ監視)**
- **MQTT (トピック購読 / メトリックポーリング)**
- **Env (`env` - 地球環境・災害・宇宙天気オープンAPI監視)**: 地震、落雷、太陽フレア/Kp指数、Open-Meteo 気象データ等の監視
- **フラッピング防止（許容時間設定）**: ポーリングごとに障害許容時間（`Fail tolerance`）と復旧許容時間（`Repair tolerance`）を設定し、一時的なスパイクによる誤報を抑制。
- **ポーリング一括編集**: ポーリング一覧から複数のポーリングを選択し、重要度（レベル）・ログモード・各種パラメータを一括で変更可能。

![](./images/ja/polling_list.png)

![](./images/ja/polling_bulk_edit.png)

### ポーリング詳細 & 時系列統計分析

ポーリング一覧、ノード詳細、またはポーリングレポートから詳細を開くと、9タブ構成の横長 **ポーリング詳細モーダル** で深掘り分析が行えます：
- **基本情報 & ダウンタイム / SLA**: 設定概要、最新結果、SLA達成率、障害回数、MTBF / MTTR、ダウンタイム推移。
- **ポーリングログ & 時系列**: `dataZoom` 連動の状態別積み上げヒストグラムとログ検索テーブル、Raw / 時間別統計チャート、線形回帰による将来予測。
- **統計 & スペクトル解析**: ヒストグラムと基本統計量、正規 QQ プロット、4パネル LOESS STL 分解（観測値・トレンド・季節性・残差）、`gonum` FFT 周波数スペクトル解析、AI 異常検知タイムライン、および CSV / CSV (Data) エクスポート。

![](./images/ja/polling_detail.png)

![](./images/ja/polling_detail_stl_fft.png)

システム設定内のポーリング設定画面から、標準ポーリング間隔、タイムアウト、リトライ回数、デフォルトSNMPモード、コミュニティ名などの全体デフォルト値および**メンテナンスウィンドウ**（対象ノード・グループに対する計画メンテナンス中のアラート・アクション抑止）を設定できます：

![](./images/ja/settings_polling.png)

### AIポーリング設定アシスタント

自然言語（日本語）で「WebサーバーのCPU使用率が80%を超えたら警告にするポーリングを作って」と入力するだけで、LLM が適切な SNMP OID や閾値判定スクリプトを自動生成する機能です。（※現在は実験的機能として準備中）

---

## 7. 診断・運用ツール

### Ping / Smokeping / MTR / 3D 解析

- **リアルタイム Ping**: 連続送信、応答時間推移グラフ、ヒストグラム分布、音声フィードバック。
- **Smokeping**: パケットロスの分布と中央値・レイテンシの揺らぎを可視化。
- **MTR**: 経路上の各ホップの応答状況を 1:1 のチャート/テーブル分割レイアウトで表示。
- **3D 解析 & AI**: レイテンシ・ホップ推移の 3D 可視化と AI 診断サマリー。

![](./images/ja/ping_tool.png)

![](./images/ja/ping_smokeping.png)

![](./images/ja/ping_mtr.png)

![](./images/ja/ping_3d.png)

### MIBブラウザ & MIBツリー

標準 MIB (RFC1213, Host Resources, IF-MIB 等) およびベンダー拡張 MIB のツリーを探索できます。
SNMP Get / GetNext / Walk / Table 取得をワンクリックで実行し、表形式データのソートや CSV エクスポートが可能です。

![](./images/ja/mib_browser.png)

![](./images/ja/mib_tree.png)

### gNMI ツール

次世代ネットワーク機器（gRPC Network Management Interface）の Telemetry 取得や Config 参照を行えます。テーブル列幅のドラッグ調整、リアルタイムインライン検索、10〜100件のページネーション、およびキーボードショートカット（EnterでGet実行、Escapeで閉じる）に対応しています。

![](./images/ja/gnmi_tool.png)

### Wake-on-LAN (WOL)

マップ上のノード右クリックメニュー、またはノード詳細画面の上部にある「WOL」ボタンから実行できます。
対象ノードの MAC アドレスに対して Magic Packet を送信し、リモートから端末の電源投入（起動）を行います。

---

## 8. 分析 & レポートスイート

10系統の強力な分析エンジンを搭載しています：

![](./images/ja/report_device_lan.png)

### ネットワーク構成図（`nwdiag`）レポート & PlantUML エクスポート
稼働中のトポロジー情報から、`nwdiag` 形式の論理ネットワーク構成図を自動生成する専用レポート画面（3タブ構成）を提供します：
- **構成図 (Diagram)**: パン・ズーム対応のインタラクティブ SVG キャンバス。サブネットバスバー、VLAN グルーピング、マルチホームルーター/ゲートウェイの橋渡し表現、リーフノードの範囲集約、リアルタイム状態ドット表示、およびワンクリックの **SVG / PNG エクスポート** に対応。
- **PlantUML**: 自動生成された PlantUML `nwdiag` ソースコードのプレビュー、ワンクリックコピー、および `.puml` ファイルダウンロード。
- **サブネット設定 (Subnets)**: 各サブネットの表示名・カラープリセット・表示順・表示/非表示をカスタマイズし、設計書や運用資料向けに構成図を仕上げられます。

![](./images/ja/report_nwdiag.png)

![](./images/ja/report_nwdiag_plantuml.png)

### デバイス分析（LAN / Wi-Fi / Bluetooth / FDB）
MAC OUI ベンダー分析、電波強度、新規接続機器の検出。

### IPAM（IPアドレス管理ヒートマップ & 階層型サブネット管理）
サブネットごとの空き状況・使用率ヒートマップ、ARP/ノード情報と照合した不正・重複IP検出に加え、永続的な階層型 IPv4/IPv6 サブネット管理（VLAN ID・ゲートウェイ・アラート閾値）、空きIPの自動払い出し、CSV インポート/エクスポートに対応。また OpenWISP/OpenWrt 互換の **NetJSON `DeviceMonitoring`** ペイロード受信（`POST /api/monitoring/netjson`）もサポートしています。

![](./images/ja/report_ipam_heatmap.png)

### フロー & トラフィック（NetFlow / sFlow / Fumble）
Topトーカー、Topプロトコル、スキャンや未応答SYN（Fumble）等の異常通信分析。

### ホスト分析（Windowsイベント / プロセス等）
Windowsイベントログオン監査、特権昇格、プロセス・サービス稼働分析。

### IoT & センサー（環境センサー / 電力 / 地球環境・宇宙天気）
温度・湿度・気圧・電力（Wh）の推移グラフと閾値監視に加え、地震・落雷・太陽フレア/Kp指数・Open-Meteo気象などのオープンAPI監視データ（`earthEnv`）を統合表示します。

![](./images/ja/report_sensor_env.png)

### MQTT レポート
IoT/スマートデバイス向け MQTT のトピック別メッセージ頻度・サイズ統計、クライアント接続状況の集計および AI による傾向分析。

![](./images/ja/report_mqtt.png)

### OpenTelemetry (OTel) レポート
分散トレーシングや OTel メトリクスのサービス別集計、レイテンシ傾向、および AI によるボトルネック分析。上部アクションバーから再読み込みや一括削除が行えるほか、メトリック一覧やトレース一覧から対象ノード（IP/ホスト名自動照合）への**ワンクリックポーリング作成**に対応し、OTel APM 監視体制を即座に構築できます。

![](./images/ja/report_opentelemetry.png)

### TWAgent & AI セキュリティ監査 (`twagentneo`)
クロスプラットフォーム監視エージェント `twagentneo` からのテレメトリ、アラート、FIM、SCA 情報を事前設定なしで自動集約し、5つのタブで詳細に分析・監査します：
- **エージェント一覧 & テレメトリ (`twAgentInfo`)**: エージェントID、ホスト名、IP、OS、バージョン、オンライン/オフライン状態、CPU/メモリ/ディスク使用率、送受信ネットワークレート。未登録エージェントのノードおよび推奨ポーリングをワンクリックでトポロジーマップに追加可能。
- **AI セキュリティ & コンプライアンスアラート (`twAgentAlert`)**: Sigma ルールとローカル LLM (`tensai`) のハイブリッド判定による脅威アラート（真の脅威判定 `IsThreat: YES/NO`、重要度、日本語サマリー、推奨是正措置）。
- **ファイル整合性監視 (`twAgentFIM`)**: 重要ファイルやディレクトリの作成・更新・削除・パーミッション変更（SHA256ハッシュ付き）のイベント履歴。
- **セキュリティ設定診断 (`twAgentSCA`)**: CIS ベンチマークに準拠したパーミッション、不要ファイル、平文クレデンシャル、サービス設定の診断結果とマスク済みエビデンス、AIによる原因・対策サマリー。
- **プロセス別外向きTCP接続 (`twAgentTCP`)**: プロセスごとの接続先IP、宛先ポート・サービス名、GeoIP 国別情報と偏差スコア（平均50、標準偏差10）による異常通信検知。

### セキュリティ & 証明書監視
TLS/SSL 証明書の有効期限残日数追跡、検証状態チェック、および PQC（耐量子計算機暗号）対応状況の可視化（`X25519MLKEM768` 等のハイブリッド鍵交換や `ML-DSA` 証明書の対応状況を `Full` / `KEX` / `Cert` / `Classic` で表示）。

![](./images/ja/report_cert_monitor.png)

### AI 異常検知スコア
各ノード・ポーリングの統計的異常スコアランキング。

### ポーリング相関分析 (`tensai` ML)
独立レポート画面またはモーダルから、ノード・ポーリング間の隠れた相関関係を自動発見・詳細比較できます：
- **自動発見 (Auto Discovery)**: $N:N$ または $1:N$ 基準ポーリングによる一括スキャン、力学モデル相関ネットワーク図、相関スコア順のペア一覧。
- **ペア比較 (Pair Comparison)**: 統計5手法（Pearson, Spearman, Kendall, ラグ付き相互相関, 距離相関 dCor）と `tensai` 機械学習3手法（Permutation Feature Importance 付き MLP、順次 LSTM、混同行列付き kNN レジーム分類）による2軸重ね合わせ・散布図＋回帰線・ラグ棒グラフ・AI 解説。

![](./images/ja/report_correlation_discover.png)

![](./images/ja/report_correlation_pair.png)

### 各種レポートでのワンクリック「AI診断」
各レポート画面（Syslog、TRAP、NetFlow、IP、ARP、Sensor、MQTT、OTel 等）のツールバーにある「AI診断」ボタンをクリックすると、現在の集計・統計データを AI が即座に読み込み、ボトルネックや異常兆候の分析結果、推奨される対処手順を Markdown 形式で分かりやすく提示します。

![](./images/ja/ai_cause_diagnosis.png)

![](./images/ja/report_polling_sla.png)

![](./images/ja/report_event_analytics.png)

---

## 9. 高速ログ管理 (Apache Parquet)

TWSNMP NEO は、ログストレージに **Apache Parquet** 列指向圧縮フォーマットを採用しています。
従来の数倍の圧縮率と、1万件を瞬時に取得する圧倒的な検索速度を実現しています。

![](./images/ja/log_event.png)

![](./images/ja/log_syslog.png)

### 対応ログ一覧
- **イベントログ**: システムアラート、ポーリング状態変化、ダウンタイム/SLA・AI診断レポート、AI原因調査ボタン
- **Syslog**: UDP/TCP/TLS 受信、ファシリティ・プライオリティ別集計、パターン正規化、3Dホスト表示、FFT周期分析に加え、専用レポートモーダルで **ML 異常検知**（TF-IDF/単語数ベクトル化 + `tensai` Isolation Forest / LOF / kNN / Z-Score）および **Sigma ルール検知**（組み込み11カテゴリ・Linux/Windows/Network/Web/Wazuh互換パックによる脅威・コンプライアンス自動判定＆相関評価）を実行可能
- **SNMP TRAP**: v1/v2c/v3 受信、OID自動名前解決、種別/送信元別集計、3D送信元分析
- **NetFlow / IPFIX & sFlow**: フローサンプリング（ヒストグラム・トラフィック・Topリスト・3D・通信フロー図・FFT・GeoIPマップ）、sFlow カウンターサンプリング（I/F・CPU・メモリ・ディスク・ネットワーク推移）
- **ARP Watch**: IPとMACアドレスのペア変更履歴・不正接続検知・IP別/3D分析
- **OpenTelemetry**: 分散トレース & OTel ログ（行アクション・ワンクリックポーリング作成対応）
- **MQTT ログ**: IoT トピック受信履歴
- **WAF ログ & レポート**: Pure-Go 版 **OWASP Coraza v3** + **CRS v4** の検知ログを送信元 IP の GeoIP 位置情報（`src_loc`）付きで Apache Parquet に保存し、統合ログビューの **WAF タブ**（アクション・送信元IP・URI・ルールIDフィルタ）および専用 **WAF レポートモーダル**（時系列検知チャート、ブロック上位ルールと1クリック無効化、攻撃元 IP ランキング、**国別集計 (GeoIP)**・**GeoIP マップ** タブ、AI診断）で分析できます。内蔵 `waf` ポーリング（`stats` / `log` モード）にも対応。詳細は **[組み込み WAF ガイド](./waf_ja.html)** をご参照ください。

![](./images/ja/log_report_syslog_ml.png)

![](./images/ja/log_report_syslog_sigma.png)

![](./images/ja/log_waf.png)

![](./images/ja/log_report_waf.png)

![](./images/ja/log_report_waf_country.png)

![](./images/ja/log_report_waf_map.png)

![](./images/ja/log_arp.png)

### レシーバー & デーモン設定
各ログ・パケット受信デーモン（Syslog UDP/TCP:514、SNMP TRAP UDP:162、NetFlow UDP:2055、sFlow UDP:6343、ARP Watch 監視CIDR範囲、OpenTelemetry OTLP gRPC/HTTP:4318、MQTT ブローカー）の有効化・待受ポートは、システム設定内の「レシーバー & デーモン設定」から個別に制御できます。
セキュリティ強化のため、OpenTelemetry (OTel) レシーバーはデフォルトで無効（`EnableOTel: false`）となっており、利用時に本画面から有効化します。
設定変更時はアプリケーション全体を再起動することなく、対象レシーバーのみを安全に動的リロードします。また、SNMPv3 TRAP の暗号化デコードおよび MIB OID 名前解決にも標準対応しています。

![](./images/ja/settings_receivers.png)

### 独立したログ保持期間ポリシー & Parquet コンパクション
データベース内のイベントログ（bbolt）と大量の受信ストリーミングログ（Parquet）は、それぞれ独立した保持日数を設定できます。10分ごとのバックグラウンドクリーンアップ処理により、期限切れのイベントログ削除とParquetログファイルの自動ローテーション（日数および最大容量制限）が確実に実行されます。
さらに、bbolt のインメモリキャッシュ（`sync.Map`）と遅延フラッシュ、Parquet フラッシュ実行中の並行クエリ・集計でも一時的なログ欠損や重複を防ぐ一貫読み取り、タイムスタンプ範囲によるログ検索の高速化、および断片化した Parquet ファイルを自動結合・最適化するコンパクション（Compact）により、長期間の運用でも安定した高速パフォーマンスを維持します。

### プローブタグ自動解析 & DNS 逆引きキャッシュ
各種 Syslog プローブ（`twpcap`, `twWifiScan`, `twBlueScan`, `twwinlog`, `twagentneo` 等）から送信されたログにおいて、リレーやヘッダ構成によりタグがホスト名やメッセージ本文に混在した場合でも、自動的にプローブタグを検知して `type=` のKey-Valueを正規化パースします。また、レポート集計時にマップ未登録のIPアドレスについて DNS 逆引き（Reverse Lookup）を行い、TTL 1時間のキャッシュにより高速かつ低負荷にホスト名を自動解決・表示します。

### AI原因調査
重大アラートが発生した際、ワンクリックで関連する前後ログを LLM が瞬時に要約・分析し、推定原因と推奨対処手順を Markdown 形式で分かりやすく提示します。

![](./images/ja/ai_cause_diagnosis.png)

---

## 10. 内蔵 PKI (認証局) & TLS 管理

TWSNMP NEO は、外部の証明書管理ツールなしで動作する完全なプライベート PKI 機能を内蔵しています。Webサーバー版（TWSNMP FC）互換の堅牢なアーキテクチャを採用し、左側サイドバーによる直感的な操作が可能です。

![](./images/ja/pki_root_ca.png)

### Root CA 構築 & 証明書管理
画面から安全に秘密鍵と Root CA 証明書を生成し初期化（RSA / ECDSA 各種鍵長に対応）。期限切れ・間近の証明書アラートバナー表示、発行済み証明書の一覧表示、失効証明書数の把握、横断キーワード検索、カラムソート、ページネーション、CSVエクスポート、PEM証明書の個別ダウンロード、失効操作、および任意の再読み込みコマンド（SSH ホワイトリスト検証付き）を指定したワンクリック **SSH 証明書/CA デプロイ**（管理者専用）に対応しています。

![](./images/ja/pki_deploy_ssh.png)

### SSH 一括運用・設定バックアップ & 共通認証プロファイル
リスト画面や PKI 画面から **SSH Ops**（`SSHBatchModal`）を起動し（管理者専用）、複数ノードへの SSH 一括コマンド実行、行単位の差分ドリフト検知付き設定バックアップ、再利用可能な**共通認証プロファイル**管理、およびバックエンドで自動生成される Ed25519 SSH クライアント鍵ペア（公開鍵コピー・鍵再生成）の運用が行えます。
- **読み取り専用コマンドホワイトリスト**: セキュリティ保護のため、SSH 一括実行・設定バックアップ・PKI 再読み込みコマンド・`ssh` ポーリングでは、組み込みの読み取り専用コマンドまたはサーバー上の `<datadir>/ssh_allowed_commands.txt` に記載されたコマンドのみ実行を許可します（シェルメタ文字は読み込み時に拒否され、Web UI の「設定 > SSH 認証情報」では編集不可の参照専用として一覧表示されます）。
- **RBAC・同時実行数制御 & 監査ログ**: SSH 一括実行、認証プロファイル管理、鍵ペア再生成、PKI SSH デプロイは `admin` ロール限定で許可され、同時実行数の上限制御（最大 50）・ファイル転送時のリモートパスおよび8進数パーミッション検証を行うとともに、実行ユーザー・接続元 IP・コマンドおよびブロック履歴が監査イベントログに記録されます。

![](./images/ja/ssh_batch_modal.png)

### ブラウザ内 CSR 作成
秘密鍵と CSR を同時に生成し、ZIP形式でまとめて即時ダウンロード。また、アップロードした CSR ファイルに対して CA による署名を行い、PEM 形式の証明書を発行・ダウンロードできます。

### CRL / OCSP / SCEP / ACME サーバー運用
- **プレーン HTTP サーバー (ポート 8082)**: Root CA 証明書 (`/ca.pem`)、SCEP CA 証明書 (`/scepca.pem`)、CRL (`/crl`)、OCSP (`/ocsp`)、SCEP (`/scep`) を配信（メインサーバーの TLS 化時にもブートストラップ問題や循環依存を回避）。
- **ACME サーバー (ポート 8083)**: RFC 8555 準拠の自動証明書管理プロトコル（Let's Encrypt 互換）。
- 稼働状態のリアルタイム確認（稼働状態に応じた背景色表示）およびポート・有効期間・更新間隔の即時設定変更。

![](./images/ja/pki_server_control.png)

### ACME 自動更新クライアント & サーバー証明書
TWSNMP NEO 自体の Web UI を HTTPS (TLS) で運用する際、Let's Encrypt などのパブリック ACME サーバーや内蔵 ACME サーバーから証明書を自動取得・自動更新する ACME クライアント機能（lego 統合）を搭載。既存の PEM 証明書・秘密鍵ファイルの指定や、TWSNMP FC からの証明書インポートにも対応しています。

![](./images/ja/pki_cert_manager.png)

---

## 11. AI & MCP 統合

### LLM 設定（ローカル LLM / 各種クラウド AI）

設定メニューからお好みの AI プロバイダー（ローカル LLM `tensai`、Gemini、OpenAI、Claude、Ollama、および Base URL 指定可能なカスタム OpenAI 互換プロバイダー等）を柔軟に選択できます。
Gemini 連携はデフォルトモデルに `gemini-3.5-flash-lite` を採用し、一時的なエラー（429/5xx、`Retry-After` ヘッダ対応）に対する指数バックオフ自動リトライおよび思考パート除外に対応しています。定期日報レポートの AI 要約生成でも一時的な LLM エラー時に自動リトライを行います。

![](./images/ja/ai_settings.png)

#### ローカル LLM & WebGPU アクセラレーション
外部クラウドへの通信や API キー不要で、完全オフラインで動作する組み込み推論エンジン（`tensai` v0.0.37+）を搭載。Hugging Face からのワンクリックモデルダウンロード（Pure-Go ModernBERT テキスト埋め込みモデル `Ruri v3` 等を含む）や WebGPU による高速推論に対応しています。診断結果はリッチな Markdown 表示、言語切替、スムーズなローディングアニメーションを備えています。
また、外部/ローカル LLM へのリクエストタイムアウトは 15 分に拡張され、Ollama を経由した DeepSeek-R1 や Qwen などの思考モデル（Thinking models）による深い分析出力の自動パースにも標準対応しています。

![](./images/ja/ai_gpu_manager.png)

### 内蔵 MCP サーバー
Streamable HTTP (`/api/mcp`) による Model Context Protocol サーバーを標準搭載。セキュリティ強化のため初期状態では無効（`EnableMCP: false`）・JWT `auth` モードがデフォルトとなっており、外部 AI エージェント連携時に AI & MCP 設定画面から有効化できます。48種の運用・診断ツール（ノード/ライン/ポーリング CRUD、NetJSON トポロジー・差分取得、マルチレイヤー候補リンク探索・承認、即時チェック、Ping/SNMP/MIB、NetFlow/Syslog/TRAP/イベント検索、AI異常スコア、ポーリング相関分析、OTel APMメトリクス/トレース、各種レポート、センサー種別フィルタ等）と32種のプロンプトテンプレートを公開しています。Cursor、Claude Desktop、Antigravity などの AI エージェントから TWSNMP NEO に直接接続し、ネットワーク情報の問い合わせ、監視設定の管理、障害診断を自律的に実行させる連携が可能です。

詳細な構想やツール一覧は、**[MCP サーバー仕様・連携ガイド](mcp_ja.html)** および **[AI プロンプトガイド](prompt_ja.html)** をご覧ください。

---

## 12. 公開ダッシュボード (Public Dashboard)

TWSNMP NEO は、ログイン不要で外部共有できる安全な「公開ダッシュボード」機能を搭載しています。社内ポータルやサイネージ、監視ルームの大画面ディスプレイへの投影に最適です。

![](./images/ja/public_dashboard.png)

### 主な特徴と機能
- **セキュアなトークン公開アクセス (`/dashboard/:key`)**:
  ランダムなアクセスキーに基づく読み取り専用公開 URL。レスポンス返却時にノード IP アドレス、MAC アドレス、認証情報、LLM API キー等の機密情報を自動サニタイズ（マスキング）して配信します。
- **複数アイテムの登録 & 自動ローテーション**:
  ネットワークマップ全体や、重要サーバーの特定ポーリング（レスポンスタイム、トラフィック、CPU 負荷等）を複数アイテムとして登録可能。指定秒数ごとにタブを自動切り替え（ローテーション）しながら常時監視できます。
- **twFathom 風サマリー KPI カード**:
  画面上部に 5 段階状態（重度障害 HIGH、軽度障害 LOW、警告・注意 WARN、復旧 REPAIR、正常 NORMAL）の均等グリッドピルを配置。ノード状態、ポーリング状態、24時間受信ログ（Event/Syslog/Trap）、AI 異常検知スコア・件数を一目で俯瞰できます。
- **日英バイリンガル対応 (i18n)**:
  ヘッダー部の言語切替ボタンにより日本語と英語を即座にトグル可能。ブラウザストレージと連動して設定が保持され、KPI ラベルや日付書式、チャートのツールチップ、緊急警報オーバーレイのメッセージに至るまで完全多言語化されています。
- **滑らかな時系列チャート**:
  ポーリングアイテムでは、Apache ECharts による滑らかなグラデーション折れ線・エリアチャートを表示。過去の推移や異常スパイクを直感的に捉えられます。
- **TV ドラマ風の緊迫感ある緊急警報画面 (Drama Alert Overlay)**:
  アイテムごとに「緊急警報」のトリガー条件（注意以上、または重度障害のみ）を設定可能。障害が検知されると、黄色と黒のハザードストライプと赤点滅のパルス背景による大迫力のフルスクリーン警報オーバーレイが即座に起動します。障害対象、最新値、発生回数、初検・終検時刻が表示され、DISMISS ボタンで警報を確認・解除できます。

![](./images/ja/public_dashboard_drama.png)

- **Web Audio 電子警告音**:
  ブラウザの Web Audio API による合成電子警告音（ビープ音）の自動再生に対応（アイテムごとに有効/無効を設定可能、一定時間で自動停止）。
- **外部サイト埋め込み（iframe）対応**:
  `X-Frame-Options` および `Content-Security-Policy: frame-ancestors *` に対応しており、Wiki やグループウェア、社内ダッシュボードに自由なサイズで埋め込み可能です。`?embed=true` クエリパラメータを付与することで、上部ヘッダーを縮小したコンパクトモードで綺麗に収まります。

---

## 13. 設定 & システム管理

### システム状態 & リソースモニター（2タブ構成）

システム管理画面は、目的に応じて整理された 2 つのタブで構成されています：

![](./images/ja/system_monitor.png)

- **「システムステータス」タブ**:
  - **デーモン稼働状態**: Syslog、TRAP、NetFlow、sFlow、ARP Watch、OpenTelemetry、MQTT、MCPサーバー、PKI/ACMEサービスの稼働状況を一元把握。ポート競合や権限不足などによる受信デーモンのバインドエラーを検出し、個別カードおよびシステム全体のステータスとして即時表示します。

  ![](./images/ja/system_monitor_error.png)

  - **システム情報 & セルフアップデート**: OS、CPUコア数、アーキテクチャ、稼働時間、現在のバージョンを表示。新バージョンがリリースされると更新バナーが表示され、Web UI からワンクリックで安全にアップデートを適用可能。
  - **サイズ予測 & DBバックアップ**: ワンクリックでのバックアップ作成や容量増加予測機能。
- **「リソースモニター」タブ**:
  - プロセス別・システム全体の CPU 負荷、メモリヒープ、Goroutine 数、ディスク I/O 推移を高精度チャートでリアルタイム監視。

![](./images/ja/system_resource_monitor.png)

### 公開ダッシュボード設定

システム設定内の「ダッシュボード」タブから、公開ダッシュボードの全体有効化、アクセスキーの再生成、公開対象アイテム（マップ・ポーリング）の追加・編集・並べ替え、表示タイトル、ローテーション間隔、緊急警報（Drama Alert）条件、およびワンクリックでの URL / iframe 埋め込みタグのコピーが行えます：

![](./images/ja/settings_dashboard.png)

### 通知設定（Email / Webhook）

障害検知時や定期レポートの送信先として、以下の通知方式に対応しています：
- **Email** (SMTP / Google OAuth2 / Microsoft 365 OAuth2) - HTML 形式のサマリーメール（TWSNMP NEO への直接アクセスリンク付き）および毎朝の定期日報レポート（bbolt および Parquet ログストレージの容量集計情報、同一警告イベントの集約 `count=N` 付き）。保存済み SMTP パスワードは画面上でマスク表示され（変更しない場合は空欄のまま保存して既存値を維持）、非ASCII文字を含むホスト名環境でも ASCII 安全な SMTP HELO/EHLO へ自動フォールバックします。
- **Webhook** - 障害発生時のリアルタイムアラートおよび日報レポートの Webhook POST 送信（運用システムやWebhookレシーバーとの連携、ストレージ容量情報および警告イベント集約付き）
- **外部コマンド実行** - 障害レベル（重大/軽微/注意/復帰）の変化に連動した任意のOSスクリプト・コマンド実行

![](./images/ja/settings_notify.png)

### データベース設定 & 定期バックアップ

![](./images/ja/settings_backup.png)

- **ログ保存期間の分離**:
  - **イベントログ保存期間 (bbolt, 日)**: システム障害・ポーリング状態変化などのイベント履歴の保持日数（デフォルト30日）。
  - **受信ログ保存期間 (Parquet, 日)**: Syslog/TRAP/Flowなどの大容量ストリーミングログの保持日数（デフォルト14日）。
  - **最大Parquet容量 (GB)**: ディスク圧迫を防ぐための列指向ログファイル上限サイズ。
- **データベース定期バックアップ**:
  - **実行モード**: 無効 / 毎日 (`daily`) / 1回のみ (`once`) / 即時実行後毎日 (`once_daily`) から選択可能。
  - **実行時刻**: バックアップを実行する時刻（HH:MM形式）。
  - **保持世代数**: 1〜30世代まで自動ローテーション管理。
  - **設定のみバックアップ (`ConfigOnly`)**: 大容量のイベントログやOTelトレースを除外し、マップ設定・ノード・ポーリング定義等のトポロジー情報のみを高速・軽量にバックアップ。
- **マップデータのエクスポート & リセット**: マップデータやポーリング定義を JSON / ZIP 形式でダウンロード、またはデータベース初期化。

### バックアップ管理 & 復元運用

システムステータス画面の「バックアップ管理」ボタンから、専用モーダルを開いてバックアップアーカイブの統合管理が行えます。

![](./images/ja/backup_manager.png)

- **Web UI による管理**:
  - 作成済みバックアップファイル一覧の閲覧（ファイル名、容量、作成日時）。
  - 「フルバックアップ実行」「設定のみバックアップ実行」のワンクリック即時作成。
  - バックアップアーカイブのブラウザダウンロードおよび不要なバックアップの削除。
- **CLI によるオフライン復元 & メンテナンス**:
  - バックアップからの復元（`-restore`）: 復元実行時に現在の稼働中データベースをタイムスタンプ付きで自動退避するため安全です。
    ```bash
    twsnmpneo -datastore ./data -restore ./backups/twsnmpneo_backup_20261031_030000.db
    ```
  - データベース圧縮（`-compact`）: 長期運用による bbolt データベースの空き領域（フラグメンテーション）を回収しファイルサイズを最適化。
    ```bash
    twsnmpneo -datastore ./data -compact ./data/twsnmpneo_compacted.db
    ```

### 実機パネルカタログ & カスタムキャリブレーション

システム設定の「**実機パネル**」タブから、マップ上のネットワーク実機パネル表示に使用する機器モデルを管理できます：
- **組み込みカタログ（12ベンダー 35機種以上）**: Cisco、Yamaha、Allied Telesis、Aruba、Buffalo、Fortinet、Juniper、MikroTik、NEC、TP-Link、Ubiquiti、Arista などの標準キャリブレーション済みモデル一覧を確認できます。
- **カスタム機器キャリブレーションモーダル**: 任意の機器前面写真や図面画像をアップロードし、インタラクティブなキャンバス上で各ポートの矩形範囲や Link/Speed LED 位置を視覚的にキャリブレーションして保存・適用できます。

![](./images/ja/settings_device_panel.png)

![](./images/ja/device_calibration_modal.png)

### アイコン管理

標準の Material Design Icons（MDI）に加えて、オリジナルの PNG/JPEG/SVG 画像アイコンの追加・インポート/エクスポートが可能です。

![](./images/ja/settings_icon.png)

### 高可用性設定（Active-Standby HA）

![冗長化 (HA) 設定画面](./images/ja/settings_ha.png)

システム設定の「**冗長化 (HA)**」タブ（管理者専用）または起動時フラグ / 環境変数（`-ha-enable`, `TWSNMP_HA_ENABLE`）から、OS 非依存の **Active-Standby 冗長化** を構成できます：
- **自律フェイルオーバー & Witness 監視**: Standby ノードは HMAC-SHA256 署名付きハートビートで Active を監視し、Witness IP への疎通確認を行った上で昇格するためスプリットブレインを防止します。
- **データレプリケーション**: `bbolt` スナップショット、Parquet ログ、カスタム `images/`、`extmibs/` を Standby へ自動同期します。
- **計画切り替え & ステータス監視**: ヘッダーの `HA ACTIVE` / `STANDBY` バッジやシステム状態・HA設定画面からピア疎通状態・同期ラグ・ピア認証/ハートビートエラーの詳細診断を確認でき、データ欠損なしの計画切り替え（Switchover）や即時同期を実行できます。

クラウド（AWS / GCP / Azure）およびオンプレミス（Docker Compose + HAProxy、Keepalived、Windows/macOS）の構築手順は **[冗長化ガイド](./ha_ja.html)** をご参照ください。

### 組み込み WAF 設定（Coraza WAF）

![組み込み WAF (Coraza WAF) 設定画面](./images/ja/settings_waf.png)

システム設定の「**WAF (セキュリティ)**」タブ（管理者専用）から、内蔵 **OWASP Coraza v3** + **CRS v4** Web Application Firewall を設定できます：
- **3つの動作モード**: `off`（オーバーヘッドゼロ）、`detection`（検知ログ記録のみ）、`on`（アノマリースコア閾値超過時に `403` ブロック）を無停止で動的切り替え可能です。
- **誤検知抑制とスプーフィング対策**: `TWSNMP Preset` により認証済み運用 API のボディ検査スキップや IP `Host` ヘッダ・REST メソッド（`PUT`/`DELETE`/`PATCH`）を許可できるほか、`TrustedProxies`、`AllowedIPs`、`ExcludedPaths`、`DisabledRuleIDs` を柔軟に設定できます。

詳細なチューニング手順、起動オプション、Parquet ログ分析・ポーリング連携については **[組み込み WAF ガイド](./waf_ja.html)** をご参照ください。

### SSH 共通認証 & 許可コマンド

![SSH 共通認証設定画面](./images/ja/settings_ssh.png)

システム設定の「**SSH 共通認証**」タブ（管理者専用）から、SSH 一括運用や自動監視に利用する認証情報と許可コマンドを確認・管理できます：
- **システム SSH 公開鍵**: バックエンドで自動生成された Ed25519 SSH クライアント鍵ペアの公開鍵コピーおよび鍵再生成を行います（秘密鍵をアップロードすることなく対象サーバーの `~/.ssh/authorized_keys` へ登録可能）。
- **共通認証プロファイル**: SSH 一括実行・設定バックアップ・PKI 証明書デプロイで再利用できる SSH ユーザー・パスワード・システム公開鍵認証プロファイルを登録・管理します。
- **許可された SSH コマンド一覧（読み取り専用）**: 組み込みコマンドおよびサーバー上の `<datadir>/ssh_allowed_commands.txt` で許可されたコマンド一覧を参照専用で表示します（Web UI からの編集不可、シェルメタ文字は読み込み時に拒否）。

### ユーザー管理 & アクセス権限

役割ベースの権限（`ADMINISTRATOR` / `OPERATOR` / `READ-ONLY`）によるマルチユーザー管理と、安全なパスワード設定・運用に対応しています。

![](./images/ja/settings_user.png)

#### URL パラメータによる自動ログイン & クリーンアップ (`twsnmpmw` 連携)

外部ポータルやマルチウィンドウ管理ツール `twsnmpmw` 等からのシングルサインオン・直接画面遷移に対応しています：
- **パラメータ指定**:
  - トークン認証: `?token=<JWTトークン>`
  - パスワード認証: `?user=<ユーザー名>&password=<パスワード>`（または `UserID`, `Password`）
  - 表示画面指定: `?view=map`（`location`, `list`, `logs`, `otel`, `mqtt`, `reports`, `system`, `pki` など）
- **セキュリティクリーンアップ**: 自動ログイン処理完了後、ブラウザのアドレスバー履歴から認証パラメータを即座に自動除去（`cleanAuthParams`）するため、URL共有やブラウザ履歴によるクレデンシャル漏洩の心配がありません。

---

## まとめ

TWSNMP NEO により、軽量・高速でありながら、3D 可視化・大容量ログ分析・AI 支援を兼ね備えた最新のネットワーク運用が手軽にスタートできます。
ぜひ Docker やバイナリでお試しください。

