package ai

import (
	"crypto/md5"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/twsnmp/tfidf"
	"github.com/twsnmp/tfidf/seg"
)

// SyslogAnomalyInput represents a single normalized syslog record for anomaly scoring.
type SyslogAnomalyInput struct {
	Time     int64  `json:"Time"`
	Host     string `json:"Host"`
	Tag      string `json:"Tag"`
	Severity int    `json:"Severity"`
	Facility int    `json:"Facility"`
	Message  string `json:"Message"`
}

// SyslogAnomalyItem represents a syslog record with its computed anomaly score.
type SyslogAnomalyItem struct {
	Time     int64   `json:"Time"`
	Host     string  `json:"Host"`
	Tag      string  `json:"Tag"`
	Severity int     `json:"Severity"`
	Facility int     `json:"Facility"`
	Message  string  `json:"Message"`
	Score    float64 `json:"Score"`
}

// SyslogAnomalyResponse is returned by CalculateSyslogAnomaly.
type SyslogAnomalyResponse struct {
	DurationMs int64                `json:"DurationMs"`
	Logs       []*SyslogAnomalyItem `json:"Logs"`
}

var (
	oscmdKeys = []string{
		"rm%20", "cat%20", "wget%20", "curl%20", "sudo%20", "ssh%20",
		"usermod%20", "useradd%20", "grep%20", "ls%20", ";", "|", "&",
		"/bin", "/dev", "/home", "/lib", "/misc", "/opt", "/root",
		"/tftpboot", "/usr", "/boot", "/etc", "/initrd", "/lost+found",
		"/mnt", "/proc", "/sbin", "/tmp", "/var",
	}
	dirTraversalKeys = []string{
		"../", "..\\", ":\\", "/bin", "/dev", "/home", "/lib", "/misc",
		"/opt", "/root", "/tftpboot", "/usr", "/boot", "/etc/", "/initrd",
		"/lost+found", "/mnt", "/proc", "/sbin", "/tmp", "/var",
	}
	sqlKeys = []string{
		"&#039", "*", ";", "%20", "--", "select", "delete", "create", "drop",
		"alter", "insert", "update", "set", "from", "where", "union", "all",
		"like", "and", "&", "or", "|", "user", "username", "passwd", "id",
		"admin", "information_schema",
	}
)

func strToFloat(s string) float64 {
	var r int64
	h := md5.Sum([]byte(s))
	for i := 0; i < 8 && i < len(h); i++ {
		r *= 256
		r += int64(h[i])
	}
	return float64(r)
}

func getKeywordsVector(s string, keys []string) []float64 {
	lower := strings.ToLower(s)
	vector := make([]float64, len(keys))
	for i, k := range keys {
		vector[i] = float64(strings.Count(lower, k))
	}
	return vector
}

func extractSyslogVectors(logs []SyslogAnomalyInput, vmode string) [][]float64 {
	n := len(logs)
	switch vmode {
	case "tfidf":
		lines := make([]string, n)
		for i, l := range logs {
			lines[i] = l.Message
		}
		f := tfidf.NewTokenizer(seg.NewLogTokenizer(true))
		f.AddDocs(lines...)
		dim := 100
		if len(lines) < dim {
			dim = max(5, len(lines))
		}
		vectors := f.GetTFIDF(dim, lines...)
		if len(vectors) == n && len(vectors[0]) > 0 {
			return vectors
		}
		return extractNumSyslogVectors(logs, true)

	case "security":
		allKeys := make([]string, 0, len(sqlKeys)+len(oscmdKeys)+len(dirTraversalKeys))
		allKeys = append(allKeys, sqlKeys...)
		allKeys = append(allKeys, oscmdKeys...)
		allKeys = append(allKeys, dirTraversalKeys...)
		vectors := make([][]float64, n)
		for i, l := range logs {
			vectors[i] = getKeywordsVector(l.Message, allKeys)
		}
		return vectors

	case "time":
		vectors := make([][]float64, n)
		for i, l := range logs {
			ts := time.Unix(0, l.Time).Local()
			vectors[i] = []float64{
				float64(ts.Day()),
				float64(ts.Weekday()),
				float64(ts.Hour()),
				float64(ts.Minute()),
				float64(l.Severity),
				float64(l.Facility),
			}
		}
		return vectors

	case "alltime":
		vectors := make([][]float64, n)
		for i, l := range logs {
			ts := time.Unix(0, l.Time).Local()
			vectors[i] = []float64{
				strToFloat(l.Host),
				strToFloat(l.Tag),
				strToFloat(l.Message),
				float64(len(l.Message)),
				float64(l.Severity),
				float64(l.Facility),
				float64(ts.Weekday()),
				float64(ts.Hour()),
				float64(ts.Minute()),
			}
		}
		return vectors

	default: // "num"
		return extractNumSyslogVectors(logs, false)
	}
}

func extractNumSyslogVectors(logs []SyslogAnomalyInput, includeTime bool) [][]float64 {
	n := len(logs)
	vectors := make([][]float64, n)
	for i, l := range logs {
		v := []float64{
			float64(l.Severity),
			float64(l.Facility),
			float64(len(l.Message)),
			strToFloat(l.Host),
			strToFloat(l.Tag),
		}
		if includeTime {
			ts := time.Unix(0, l.Time).Local()
			v = append(v, float64(ts.Weekday()), float64(ts.Hour()))
		}
		vectors[i] = v
	}
	return vectors
}

// CalculateSyslogAnomaly calculates deviation-scaled anomaly scores for syslog entries.
func CalculateSyslogAnomaly(logs []SyslogAnomalyInput, algo, vmode string) *SyslogAnomalyResponse {
	st := time.Now()
	res := &SyslogAnomalyResponse{
		Logs: make([]*SyslogAnomalyItem, 0, len(logs)),
	}
	if len(logs) == 0 {
		return res
	}

	for _, l := range logs {
		res.Logs = append(res.Logs, &SyslogAnomalyItem{
			Time:     l.Time,
			Host:     l.Host,
			Tag:      l.Tag,
			Severity: l.Severity,
			Facility: l.Facility,
			Message:  l.Message,
			Score:    50.0,
		})
	}

	if len(logs) < 2 {
		res.DurationMs = time.Since(st).Milliseconds()
		return res
	}

	vectors := extractSyslogVectors(logs, vmode)
	if len(vectors) != len(logs) || len(vectors[0]) == 0 {
		res.DurationMs = time.Since(st).Milliseconds()
		return res
	}

	dim := len(vectors[0])
	df := AIDataFrame{
		Time: make([]int64, len(logs)),
		Data: make(map[string][]float64, dim),
	}
	for c := 0; c < dim; c++ {
		df.Data[fmt.Sprintf("f%03d", c)] = make([]float64, len(logs))
	}
	for i, l := range logs {
		df.Time[i] = l.Time
		for c := 0; c < dim && c < len(vectors[i]); c++ {
			v := vectors[i][c]
			if math.IsNaN(v) || math.IsInf(v, 0) {
				v = 0
			}
			df.Data[fmt.Sprintf("f%03d", c)][i] = v
		}
	}

	aiRes := CalcAIScore(&AIReq{PollingID: "syslog", Df: df}, algo)
	if aiRes != nil && len(aiRes.ScoreData) == len(logs) {
		for i, pt := range aiRes.ScoreData {
			res.Logs[i].Score = math.Round(pt[1]*100) / 100
		}
	}

	res.DurationMs = time.Since(st).Milliseconds()
	return res
}
