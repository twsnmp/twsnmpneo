package i18n

import (
	"strings"
	"sync"

	"github.com/jeandeaual/go-locale"
)

var (
	mu   sync.RWMutex
	lang = "en" // 取得失敗時・初期値としてのフォールバック言語
)

// 翻訳マップ
var transMap = map[string]map[string]string{
	"Add": {
		"ja": "追加",
	},
	"Update": {
		"ja": "更新",
	},
	"Added node %s (%s)": {
		"ja": "ノード %s (%s) を追加しました",
	},
	"Updated node %s (%s)": {
		"ja": "ノード %s (%s) を更新しました",
	},
	"TWSNMP NEO %s started (Web port: %d)": {
		"ja": "TWSNMP NEO %s サービスを起動しました (Webポート: %d)",
	},
	"re check polling:": {
		"ja": "ポーリング再確認:",
	},
	"re check polling: %s": {
		"ja": "ポーリング再確認: %s",
	},
	"Start polling node %s (%s)": {
		"ja": "ノード %s (%s) のポーリングを開始しました",
	},
	"Delete node %s": {
		"ja": "ノード %s を削除しました",
	},
	"Polling %s: %s -> %s (%s)": {
		"ja": "ポーリング %s: %s -> %s (%s)",
	},
	"Saved polling %s": {
		"ja": "ポーリング %s を保存しました",
	},
	"Delete polling %s": {
		"ja": "ポーリング %s を削除しました",
	},
	"Cleared polling logs %s": {
		"ja": "ポーリング %s のログを消去しました",
	},
	"Connected %d lines automatically": {
		"ja": "自動トポロジー探索により %d 本のラインを結線しました",
	},
	"Update line %s - %s": {
		"ja": "ラインを結線/更新しました (%s - %s)",
	},
	"Delete line %s": {
		"ja": "ラインを切断/削除しました (%s)",
	},
	"Added network %s (%s)": {
		"ja": "ネットワーク %s (%s) を追加しました",
	},
	"Updated network %s (%s)": {
		"ja": "ネットワーク %s (%s) を更新しました",
	},
	"Delete network %s": {
		"ja": "ネットワーク %s を削除しました",
	},
	"Added drawitem %s": {
		"ja": "描画アイテム %s を追加しました",
	},
	"Updated drawitem %s": {
		"ja": "描画アイテム %s を更新しました",
	},
	"Copy DrawItem %s": {
		"ja": "描画アイテム %s をコピーしました",
	},
	"Delete drawitem": {
		"ja": "描画アイテムを削除しました",
	},
	"Cleared all map elements by %s (nodes: %d, networks: %d, items: %d, lines: %d, pollings: %d)": {
		"ja": "ユーザー %s がすべてのマップ要素を一括削除しました (ノード: %d, ネットワーク: %d, 描画アイテム: %d, ライン: %d, ポーリング: %d)",
	},
	"Updated GeoIP database": {
		"ja": "IP位置情報DBを更新しました",
	},
	"Delete geoip database": {
		"ja": "IP位置情報DBを削除しました",
	},
	"Delete all event logs": {
		"ja": "すべてのイベントログを消去しました",
	},
	"Delete logs %s": {
		"ja": "%s ログを消去しました",
	},
	"Reset ARP table": {
		"ja": "ARP監視テーブルを全消去しました",
	},
	"Delete arp entry (IP: %s)": {
		"ja": "ARP監視エントリーを削除しました (IP: %s)",
	},
	"Delete mqtt stats (%d items)": {
		"ja": "MQTT統計を削除しました (%d件)",
	},
	"Delete all mqtt stats": {
		"ja": "すべてのMQTT統計を削除しました",
	},
	"Delete all OpenTelemetry data": {
		"ja": "全OpenTelemetryデータを消去しました",
	},
	"Memory usage warning (Host: %.1f%%, Process: %.1f%%)": {
		"ja": "メモリ使用量警告 (Host: %.1f%%, Process: %.1f%%)",
	},
	"Storage usage warning (Disk: %.1f%%)": {
		"ja": "ストレージ容量逼迫警告 (Disk: %.1f%%)",
	},
	"CPU high load warning (Load Avg: %.2f / CPU count: %d)": {
		"ja": "CPU高負荷警告 (Load Avg: %.2f / CPU数: %d)",
	},
	"Starting ARP Watch Engine...": {
		"ja": "ARP監視を開始しました",
	},
	"Stopping ARP Watch Engine...": {
		"ja": "ARP監視を停止しました",
	},
	"macOS Local Network Privacy may be blocking ARP table access. Run with sudo to enable ARP Watch.": {
		"ja": "macOSのローカルネットワーク制限によりARPテーブルを取得できない可能性があります。sudoで起動してください。",
	},
	"Started Syslog receiver": {
		"ja": "Syslog受信を開始しました",
	},
	"Stopped Syslog receiver": {
		"ja": "Syslog受信を停止しました",
	},
	"Started SNMP TRAP receiver": {
		"ja": "SNMP TRAP受信を開始しました",
	},
	"Stopped SNMP TRAP receiver": {
		"ja": "SNMP TRAP受信を停止しました",
	},
	"Started NetFlow receiver": {
		"ja": "NetFlow受信を開始しました",
	},
	"Stopped NetFlow receiver": {
		"ja": "NetFlow受信を停止しました",
	},
	"Started sFlow receiver": {
		"ja": "sFlow受信を開始しました",
	},
	"Stopped sFlow receiver": {
		"ja": "sFlow受信を停止しました",
	},
	"Started OpenTelemetry receiver": {
		"ja": "OpenTelemetry受信を開始しました",
	},
	"Stopped OpenTelemetry receiver": {
		"ja": "OpenTelemetry受信を停止しました",
	},
	"Started MQTT broker": {
		"ja": "MQTTブローカーを開始しました",
	},
	"Stopped MQTT broker": {
		"ja": "MQTTブローカーを停止しました",
	},
	"ARP monitoring range %s utilization: %d/%d (%.2f%%)": {
		"ja": "ARP監視範囲 %s 利用率: %d/%d (%.2f%%)",
	},
	"New MAC address detected %s (%s - %s)": {
		"ja": "新規MACアドレス検知 %s (%s - %s)",
	},
	"MAC address change detected %s (%s -> %s)": {
		"ja": "MACアドレス変更検知 %s (%s -> %s)",
	},
	"Node %s add MAC address %s (%s)": {
		"ja": "ノード %s のMACアドレスを自動登録しました: %s (%s)",
	},
	"Node %s change MAC address: %s -> %s": {
		"ja": "ノード %s のMACアドレス変更を検知・更新しました: %s -> %s",
	},
	"Send notify mail %s": {
		"ja": "通知メール送信 %s",
	},
	"Send repair mail %s": {
		"ja": "復帰通知メール送信 %s",
	},
	"(test mail)": {
		"ja": "(試験メール）",
	},
	"(Failure)": {
		"ja": "(障害)",
	},
	"(Repair)": {
		"ja": "(復帰)",
	},
	"High": {
		"ja": "重度",
	},
	"Low": {
		"ja": "軽度",
	},
	"Warning": {
		"ja": "注意",
	},
	"Normal": {
		"ja": "正常",
	},
	"Repair": {
		"ja": "復帰",
	},
	"Downtime": {
		"ja": "障害時間",
	},
	"Unknown": {
		"ja": "不明",
	},
	"High=%d,Low=%d,Warn=%d,Normal=%d,Other=%d": {
		"ja": "重度=%d,軽度=%d,注意=%d,正常=%d,その他=%d",
	},
	"High=%d,Low=%d,Warn=%d,Normal=%d,Repair=%d,Other=%d": {
		"ja": "重度=%d,軽度=%d,注意=%d,正常=%d,復帰=%d,その他=%d",
	},
	"MAP Name": {
		"ja": "マップ名",
	},
	"MAP State": {
		"ja": "マップの状態",
	},
	"Node count by state": {
		"ja": "状態別のノード数",
	},
	"CPU Usage": {
		"ja": "CPU使用率",
	},
	"Memory Usage": {
		"ja": "メモリ使用率",
	},
	"Disk Usage": {
		"ja": "ディスク使用率",
	},
	"System Load": {
		"ja": "システム負荷",
	},
	"Log count by level": {
		"ja": "状態別のログ数",
	},
	"%s(report) at %s": {
		"ja": "%s(定期レポート) at %s",
	},
	"Failed to send report mail err=%v": {
		"ja": "定期レポートメール送信失敗 err=%v",
	},
	"Send report mail": {
		"ja": "定期レポートメール送信",
	},
	"Min:%s%% Avg:%s%% Max:%s%%": {
		"ja": "最小:%s%% 平均:%s%% 最大:%s%%",
	},
	"Min:%s Avg:%s Max:%s": {
		"ja": "最小:%s 平均:%s 最大:%s",
	},
	"DB Size": {
		"ja": "DBサイズ",
	},
	"Log Size": {
		"ja": "ログ保存サイズ",
	},
	"Log Storage Size": {
		"ja": "ログ保存サイズ",
	},
	"LLM error err=%v": {
		"ja": "LLMエラー err=%v",
	},
	"Attached below is the event log with more than a warning": {
		"ja": "以下に警告以上のイベントログを添付します",
	},
	"Time,Level,Type,Node,Event": {
		"ja": "日時,レベル,種別,ノード名,イベント",
	},
	"... and %d other warning events omitted": {
		"ja": "…他 %d 件の警告イベントを省略",
	},
	"An error occurred when contacting AI. err=%v": {
		"ja": "AIの問い合わせでエラーが発生しました。 err=%v",
	},
	"No answer from AI.": {
		"ja": "AIから応答がありません。",
	},
	"Root Cause": {
		"ja": "主原因",
	},
	"Impacted by": {
		"ja": "影響元",
	},
	"other %d impacted": {
		"ja": "他%d台影響",
	},
	"Cause": {
		"ja": "原因",
	},
	"Impacted": {
		"ja": "影響",
	},
	"admin privilege required to create users": {
		"ja": "ユーザーの追加には管理者権限が必要です",
	},
	"admin privilege required to delete users": {
		"ja": "ユーザーの削除には管理者権限が必要です",
	},
	"forbidden: cannot modify other users": {
		"ja": "他のユーザーを変更する権限がありません",
	},
	"forbidden: only administrator can change roles": {
		"ja": "ロールの変更には管理者権限が必要です",
	},
	"cannot demote last administrator": {
		"ja": "最後の管理者を格下げすることはできません",
	},
	"cannot delete the only remaining user": {
		"ja": "唯一のユーザーを削除することはできません",
	},
	"cannot delete the last administrator": {
		"ja": "最後の管理者を削除することはできません",
	},
	"user already exists": {
		"ja": "このユーザー名は既に存在します",
	},
	"user not found": {
		"ja": "ユーザーが見つかりません",
	},
	"username and password are required": {
		"ja": "ユーザー名とパスワードは必須です",
	},
	"permission denied: read-only user cannot perform write operations": {
		"ja": "閲覧専用アカウントのため変更操作は許可されていません",
	},
	"invalid credentials": {
		"ja": "ユーザー名またはパスワードが正しくありません",
	},
	"unauthorized": {
		"ja": "認証が必要です",
	},
	"invalid or expired token": {
		"ja": "トークンが無効または期限切れです",
	},
	"HA initial election: promoted to ACTIVE": {
		"ja": "HA 初期選出により ACTIVE に昇格しました",
	},
	"HA startup: Primary node started as ACTIVE": {
		"ja": "HA 起動: プライマリノードとして ACTIVE 稼働を開始しました",
	},
	"HA split-brain resolved: demoted to STANDBY": {
		"ja": "HA スプリットブレイン解消: 優先度判定により STANDBY に降格しました",
	},
	"HA election: both nodes were STANDBY, promoted to ACTIVE": {
		"ja": "HA 選出: 両系待状態を検知したため ACTIVE に昇格しました",
	},
	"HA automatic failover: promoted to ACTIVE (peer unreachable)": {
		"ja": "HA 自動フェイルオーバー: 対向ノード応答断のため ACTIVE に昇格しました",
	},
	"HA Standby node is unreachable (redundancy degraded)": {
		"ja": "HA 待機系 (Standby) ノードと通信できません（冗長性が低下しています）",
	},
	"HA Standby synchronization is delayed": {
		"ja": "HA 待機系 (Standby) ノードのデータ同期が遅延しています",
	},
	"HA Standby node recovered and synchronized": {
		"ja": "HA 待機系 (Standby) ノードとの通信・同期が復旧しました",
	},
	"HA planned switchover: promoted to ACTIVE": {
		"ja": "HA 計画切替 (Switchover): ACTIVE に昇格しました",
	},
	"HA planned switchover: promoted to ACTIVE by administrator": {
		"ja": "HA 計画切替 (Switchover): 管理者操作により ACTIVE に昇格しました",
	},
	"HA planned switchover: yielded ACTIVE role to peer": {
		"ja": "HA 計画切替 (Switchover): 対向ノードへ ACTIVE を譲渡し STANDBY に移行しました",
	},
	"standby mode: write operations are disabled on the standby node": {
		"ja": "待機系 (STANDBY) モードのため書き込み操作は無効です",
	},
	"request blocked by WAF": {
		"ja": "WAF によりリクエストがブロックされました",
	},
}

func init() {
	if loc, err := locale.GetLocale(); err == nil {
		lang = parseLanguage(loc)
	}
}

// parseLanguage はロケール文字列（例: "ja-JP", "ja_JP", "ja"）から言語コード部（"ja"）を取り出します
func parseLanguage(loc string) string {
	loc = strings.ReplaceAll(loc, "_", "-")
	parts := strings.Split(loc, "-")
	if len(parts) > 0 && parts[0] != "" {
		return strings.ToLower(parts[0])
	}
	return "en"
}

// SetLang は使用する言語を設定します（スレッドセーフ）
func SetLang(l string) {
	mu.Lock()
	defer mu.Unlock()
	lang = strings.ToLower(l)
}

// GetLang は現在設定されている言語を返します（スレッドセーフ）
func GetLang() string {
	mu.RLock()
	defer mu.RUnlock()
	return lang
}

// Trans は指定された文字列の翻訳を返します。
// 登録がない場合や英語環境の場合はそのまま元の文字列を返します。
func Trans(s string) string {
	mu.RLock()
	currentLang := lang
	mu.RUnlock()

	if m, ok := transMap[s]; ok {
		if t, ok := m[currentLang]; ok {
			return t
		}
	}
	return s
}
