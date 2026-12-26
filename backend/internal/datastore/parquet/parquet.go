package parquet

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/parquet-go/parquet-go"
	"github.com/twsnmp/twsnmpneo/backend/internal/datastore"
)

// ParquetLogRecord defines the schema for columnar log persistence.
type ParquetLogRecord struct {
	Time      int64  `parquet:"time,snappy" json:"time"`
	Timestamp int64  `parquet:"timestamp,timestamp(nanosecond),snappy" json:"timestamp"`
	Type      string `parquet:"type,dict,snappy" json:"type"`
	Src       string `parquet:"src,dict,snappy" json:"src"`
	Log       string `parquet:"log,zstd" json:"log"`
}

// LogFilter defines query search options across Parquet files.
type LogFilter struct {
	StartTime int64  // UnixNano
	EndTime   int64  // UnixNano
	Type      string // Log type (syslog, trap, netflow, etc.)
	Src       string // Source filter
	Filter    string // Text search keyword
	Limit     int
	Level     string // Severity/level filter (e.g. warn, low, high, 0..7)
	Tag       string // Tag / Type filter
}

// Config holds configuration for the Parquet store.
type Config struct {
	Dir            string
	BufferSize     int
	BufferInterval time.Duration
}

type cachedPollingEntry struct {
	logs      []*datastore.PollingLogEnt
	limit     int
	expiresAt time.Time
}

type cachedDiskCountEntry struct {
	count     int
	expiresAt time.Time
}

type flushingBatch struct {
	fileName string
	records  []*ParquetLogRecord
}

const maxCompactedRecordsPerFile = 500000
const maxCompactedFileSizeBytes = 16 * 1024 * 1024

// Store manages buffered log writes, Parquet file generation, and queries.
type Store struct {
	dir            string
	bufferSize     int
	bufferInterval time.Duration

	mu              sync.Mutex
	typeBuffers     map[string][]*ParquetLogRecord
	flushingBuffers map[string]flushingBatch
	flushSeq        uint64
	flushedFileSeq  map[string]uint64
	bufferCount     int

	compactMu sync.Mutex
	scanMu    sync.Mutex

	cacheMu          sync.RWMutex
	pollingLogCache  map[string]cachedPollingEntry
	diskCountCache   map[string]cachedDiskCountEntry
	fileRowsCache    map[string]int64
	totalCountCache  map[string]int64
	totalCountLoaded bool

	stopCh chan struct{}
	doneCh chan struct{}
	closed bool
}

// New creates and initializes a Parquet log store.
func New(cfg Config) (*Store, error) {
	if cfg.Dir == "" {
		return nil, fmt.Errorf("empty parquet directory path")
	}
	if err := os.MkdirAll(cfg.Dir, 0755); err != nil {
		return nil, fmt.Errorf("create parquet directory: %w", err)
	}

	bufSize := cfg.BufferSize
	if bufSize <= 0 {
		bufSize = 10000
	}
	bufInterval := cfg.BufferInterval
	if bufInterval <= 0 {
		bufInterval = 60 * time.Second
	}

	s := &Store{
		dir:             cfg.Dir,
		bufferSize:      bufSize,
		bufferInterval:  bufInterval,
		typeBuffers:     make(map[string][]*ParquetLogRecord),
		flushingBuffers: make(map[string]flushingBatch),
		flushedFileSeq:  make(map[string]uint64),
		pollingLogCache: make(map[string]cachedPollingEntry),
		diskCountCache:  make(map[string]cachedDiskCountEntry),
		fileRowsCache:   make(map[string]int64),
		totalCountCache: make(map[string]int64),
		stopCh:          make(chan struct{}),
		doneCh:          make(chan struct{}),
	}

	go s.flushLoop()
	go s.warmupTotalCounts()
	slog.Info("Initialized Parquet log store", "dir", s.dir)
	return s, nil
}

func (s *Store) flushLoop() {
	defer close(s.doneCh)
	ticker := time.NewTicker(s.bufferInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			_ = s.Flush()
		case <-s.stopCh:
			return
		}
	}
}

// WriteLog buffers a log record. If buffer exceeds limit, a flush is triggered.
func (s *Store) WriteLog(record *ParquetLogRecord) error {
	if record == nil {
		return fmt.Errorf("nil record")
	}
	if record.Time == 0 {
		record.Time = time.Now().UnixNano()
	}
	if record.Timestamp == 0 {
		record.Timestamp = record.Time
	}
	if record.Src == "" {
		record.Src = extractSrc(record.Log)
	}

	s.mu.Lock()
	s.typeBuffers[record.Type] = append(s.typeBuffers[record.Type], record)
	s.bufferCount++
	needsFlush := s.bufferCount >= s.bufferSize
	s.mu.Unlock()

	if record.Type == "polling" && record.Src != "" {
		ent := parsePollingLogRecord(record)
		s.cacheMu.Lock()
		if cached, ok := s.pollingLogCache[record.Src]; ok {
			cached.logs = append(cached.logs, ent)
			maxKeep := cached.limit
			if maxKeep < 200 {
				maxKeep = 200
			}
			if len(cached.logs) > maxKeep {
				cached.logs = cached.logs[len(cached.logs)-maxKeep:]
			}
			s.pollingLogCache[record.Src] = cached
		}
		s.cacheMu.Unlock()
	}

	if needsFlush {
		return s.Flush()
	}
	return nil
}

// Flush writes all in-memory buffered records to Parquet files on disk.
func (s *Store) Flush() error {
	// Serialize with scanTotalCounts so a background warmup scan cannot overwrite
	// totalCountCache with a pre-flush snapshot after Flush has skipped updating it.
	s.scanMu.Lock()
	defer s.scanMu.Unlock()

	st := time.Now()
	type flushTarget struct {
		logType  string
		fileName string
		records  []*ParquetLogRecord
	}

	s.mu.Lock()
	if s.bufferCount == 0 {
		s.mu.Unlock()
		return nil
	}
	toFlush := s.typeBuffers
	s.typeBuffers = make(map[string][]*ParquetLogRecord)
	s.bufferCount = 0

	var targets []flushTarget
	now := time.Now()
	s.flushSeq++
	seq := s.flushSeq
	for logType, records := range toFlush {
		if len(records) == 0 {
			continue
		}
		fileName := newParquetFileName(logType, now)
		s.flushingBuffers[logType] = flushingBatch{
			fileName: fileName,
			records:  records,
		}
		s.flushedFileSeq[fileName] = seq
		targets = append(targets, flushTarget{
			logType:  logType,
			fileName: fileName,
			records:  records,
		})
	}
	if len(s.flushedFileSeq) > 2048 {
		for fname, fseq := range s.flushedFileSeq {
			if fseq+1024 < seq {
				delete(s.flushedFileSeq, fname)
			}
		}
	}
	s.mu.Unlock()

	sc := 0
	nfc := 0
	tc := 0
	ac := 0
	sf := 0
	wc := 0
	oc := 0

	for _, tgt := range targets {
		count := len(tgt.records)
		switch tgt.logType {
		case "syslog":
			sc += count
		case "netflow":
			nfc += count
		case "trap", "snmptrap":
			tc += count
		case "arplog", "arp":
			ac += count
		case "sflow", "sflowCounter":
			sf += count
		case "waf":
			wc += count
		default:
			oc += count
		}
	}

	var wg sync.WaitGroup
	var errMu sync.Mutex
	var firstErr error

	for _, tgt := range targets {
		wg.Add(1)
		go func(t flushTarget) {
			defer wg.Done()
			if err := s.writeParquetFile(t.logType, t.fileName, t.records); err != nil {
				slog.Error("Failed to flush parquet file", "type", t.logType, "error", err)
				s.mu.Lock()
				delete(s.flushingBuffers, t.logType)
				s.mu.Unlock()
				errMu.Lock()
				if firstErr == nil {
					firstErr = err
				}
				errMu.Unlock()
			} else {
				count := len(t.records)
				s.mu.Lock()
				s.cacheMu.Lock()
				delete(s.flushingBuffers, t.logType)
				if s.totalCountLoaded {
					s.totalCountCache[t.logType] += int64(count)
				}
				for k, entry := range s.diskCountCache {
					if strings.HasPrefix(k, t.logType+":") {
						entry.count += count
						s.diskCountCache[k] = entry
					}
				}
				s.cacheMu.Unlock()
				s.mu.Unlock()
			}
		}(tgt)
	}
	wg.Wait()

	slog.Info("Flush completed", "syslog", sc, "netflow", nfc, "trap", tc, "arplog", ac, "sflow", sf, "waf", wc, "other", oc, "duration", time.Since(st))
	return firstErr
}

func newParquetFileName(logType string, now time.Time) string {
	randBytes := make([]byte, 4)
	_, _ = rand.Read(randBytes)
	return fmt.Sprintf("%s_%s_%s.parquet",
		logType,
		now.Format("20060102150405"),
		hex.EncodeToString(randBytes),
	)
}

// isFlushedAfterLocked reports whether fileName belongs to a flush batch that
// was already captured in the caller's in-memory snapshot (either in flushingBuffers
// or flushed after snapshotSeq). Caller must hold s.mu.
func (s *Store) isFlushedAfterLocked(fileName string, snapshotSeq uint64, skipFiles map[string]bool) bool {
	if skipFiles != nil && skipFiles[fileName] {
		return true
	}
	if fseq, ok := s.flushedFileSeq[fileName]; ok && fseq > snapshotSeq {
		return true
	}
	return false
}

func (s *Store) writeParquetFile(logType, fileName string, records []*ParquetLogRecord) error {
	typeDir := filepath.Join(s.dir, logType)
	if err := os.MkdirAll(typeDir, 0755); err != nil {
		return fmt.Errorf("create type dir: %w", err)
	}

	filePath := filepath.Join(typeDir, fileName)
	tmpPath := filePath + ".tmp"

	f, err := os.OpenFile(tmpPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0644)
	if err != nil {
		return fmt.Errorf("create parquet file: %w", err)
	}

	writer := parquet.NewGenericWriter[ParquetLogRecord](f)

	valRecords := make([]ParquetLogRecord, len(records))
	for i, r := range records {
		valRecords[i] = *r
	}

	_, err = writer.Write(valRecords)
	if err != nil {
		_ = writer.Close()
		_ = f.Close()
		_ = os.Remove(tmpPath)
		return fmt.Errorf("write parquet data: %w", err)
	}
	if err := writer.Close(); err != nil {
		_ = f.Close()
		_ = os.Remove(tmpPath)
		return fmt.Errorf("close parquet writer: %w", err)
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("close parquet file: %w", err)
	}
	if err := os.Rename(tmpPath, filePath); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("rename parquet file: %w", err)
	}

	s.cacheMu.Lock()
	s.fileRowsCache[fileName] = int64(len(records))
	s.cacheMu.Unlock()

	return nil
}

func (s *Store) warmupTotalCounts() {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	_, _ = s.scanTotalCounts(ctx)
}

func (s *Store) scanTotalCounts(ctx context.Context) (map[string]int64, error) {
	return s.rescanTotalCounts(ctx, false)
}

func (s *Store) rescanTotalCounts(ctx context.Context, force bool) (map[string]int64, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	s.scanMu.Lock()
	defer s.scanMu.Unlock()

	s.cacheMu.RLock()
	if !force && s.totalCountLoaded {
		counts := make(map[string]int64, len(s.totalCountCache))
		for k, v := range s.totalCountCache {
			counts[k] = v
		}
		s.cacheMu.RUnlock()
		return counts, nil
	}
	s.cacheMu.RUnlock()

	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return make(map[string]int64), nil
	}

	type typeScanResult struct {
		logType string
		count   int64
		fileMap map[string]int64
	}

	var validEntries []os.DirEntry
	for _, e := range entries {
		if e.IsDir() {
			validEntries = append(validEntries, e)
		}
	}

	resChan := make(chan typeScanResult, len(validEntries))
	var wg sync.WaitGroup

	for _, e := range validEntries {
		wg.Add(1)
		go func(logType string) {
			defer wg.Done()
			if ctx.Err() != nil {
				return
			}
			typeDir := filepath.Join(s.dir, logType)
			fileEntries, err := os.ReadDir(typeDir)
			if err != nil {
				resChan <- typeScanResult{logType: logType, count: 0}
				return
			}

			s.cacheMu.RLock()
			cachedRows := make(map[string]int64)
			for _, fe := range fileEntries {
				if fe.IsDir() || !strings.HasSuffix(fe.Name(), ".parquet") {
					continue
				}
				if r, ok := s.fileRowsCache[fe.Name()]; ok {
					cachedRows[fe.Name()] = r
				}
			}
			s.cacheMu.RUnlock()

			var total int64
			newFileRows := make(map[string]int64)

			for _, fe := range fileEntries {
				if ctx.Err() != nil {
					return
				}
				if fe.IsDir() || !strings.HasSuffix(fe.Name(), ".parquet") {
					continue
				}
				name := fe.Name()
				if r, ok := cachedRows[name]; ok {
					total += r
					continue
				}

				filePath := filepath.Join(typeDir, name)
				f, err := os.Open(filePath)
				if err != nil {
					continue
				}
				stat, err := f.Stat()
				if err != nil || stat.Size() == 0 {
					_ = f.Close()
					continue
				}
				pf, err := parquet.OpenFile(f, stat.Size())
				if err != nil {
					_ = f.Close()
					continue
				}
				numRows := pf.NumRows()
				_ = f.Close()

				total += numRows
				newFileRows[name] = numRows
			}

			resChan <- typeScanResult{
				logType: logType,
				count:   total,
				fileMap: newFileRows,
			}
		}(e.Name())
	}

	wg.Wait()
	close(resChan)

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	diskCounts := make(map[string]int64)
	s.cacheMu.Lock()
	for res := range resChan {
		diskCounts[res.logType] = res.count
		for fName, num := range res.fileMap {
			s.fileRowsCache[fName] = num
		}
	}
	s.totalCountCache = diskCounts
	s.totalCountLoaded = true
	s.cacheMu.Unlock()

	return diskCounts, nil
}

// CountByType returns the number of records stored for each log type.
func (s *Store) CountByType(ctx context.Context) (map[string]int64, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	s.mu.Lock()
	s.cacheMu.RLock()
	loaded := s.totalCountLoaded
	if loaded {
		counts := make(map[string]int64, len(s.totalCountCache))
		for k, v := range s.totalCountCache {
			counts[k] = v
		}
		for logType, buf := range s.typeBuffers {
			if len(buf) > 0 {
				counts[logType] += int64(len(buf))
			}
		}
		for logType, batch := range s.flushingBuffers {
			if len(batch.records) > 0 {
				counts[logType] += int64(len(batch.records))
			}
		}
		s.cacheMu.RUnlock()
		s.mu.Unlock()
		return counts, nil
	}
	s.cacheMu.RUnlock()
	s.mu.Unlock()

	if _, err := s.scanTotalCounts(ctx); err != nil {
		return nil, err
	}

	s.mu.Lock()
	s.cacheMu.RLock()
	counts := make(map[string]int64, len(s.totalCountCache))
	for k, v := range s.totalCountCache {
		counts[k] = v
	}
	for logType, buf := range s.typeBuffers {
		if len(buf) > 0 {
			counts[logType] += int64(len(buf))
		}
	}
	for logType, batch := range s.flushingBuffers {
		if len(batch.records) > 0 {
			counts[logType] += int64(len(batch.records))
		}
	}
	s.cacheMu.RUnlock()
	s.mu.Unlock()

	return counts, nil
}

// CountRecentLogs counts records generated within duration for specified log types.
// Optimized to only scan specified log directories in reverse chronological order and break on cutoff.
func (s *Store) CountRecentLogs(ctx context.Context, d time.Duration, targetTypes ...string) map[string]int {
	if d <= 0 {
		d = 24 * time.Hour
	}
	cutoff := time.Now().Add(-d)
	cutoffNano := cutoff.UnixNano()
	counts := make(map[string]int)

	targetSet := make(map[string]bool)
	for _, t := range targetTypes {
		targetSet[t] = true
	}

	// 1. Count from in-memory buffers (chronological, scan backwards)
	skipFiles := make(map[string]bool)
	s.mu.Lock()
	snapshotSeq := s.flushSeq
	for logType, buf := range s.typeBuffers {
		if len(targetSet) > 0 && !targetSet[logType] {
			continue
		}
		c := 0
		for i := len(buf) - 1; i >= 0; i-- {
			if buf[i].Time >= cutoffNano {
				c++
			} else {
				break
			}
		}
		if c > 0 {
			counts[logType] += c
		}
	}
	for logType, batch := range s.flushingBuffers {
		if len(targetSet) > 0 && !targetSet[logType] {
			continue
		}
		skipFiles[batch.fileName] = true
		c := 0
		for i := len(batch.records) - 1; i >= 0; i-- {
			if batch.records[i].Time >= cutoffNano {
				c++
			} else {
				break
			}
		}
		if c > 0 {
			counts[logType] += c
		}
	}
	s.mu.Unlock()

	if err := ctx.Err(); err != nil {
		return counts
	}

	// Determine types to inspect on disk
	inspectTypes := targetTypes
	if len(inspectTypes) == 0 {
		entries, err := os.ReadDir(s.dir)
		if err == nil {
			for _, e := range entries {
				if e.IsDir() {
					inspectTypes = append(inspectTypes, e.Name())
				}
			}
		}
	}

	// 2. Count from disk parquet files in reverse chronological order (with 10s TTL cache per type)
	now := time.Now()
	for _, logType := range inspectTypes {
		if err := ctx.Err(); err != nil {
			break
		}
		cacheKey := fmt.Sprintf("%s:%d", logType, int64(d.Seconds()))
		s.cacheMu.RLock()
		cached, ok := s.diskCountCache[cacheKey]
		s.cacheMu.RUnlock()
		if ok && now.Before(cached.expiresAt) {
			if cached.count > 0 {
				counts[logType] += cached.count
			}
			continue
		}

		typeDir := filepath.Join(s.dir, logType)
		fileEntries, err := os.ReadDir(typeDir)
		if err != nil {
			s.cacheMu.Lock()
			s.diskCountCache[cacheKey] = cachedDiskCountEntry{count: 0, expiresAt: now.Add(5 * time.Minute)}
			s.cacheMu.Unlock()
			continue
		}

		var files []string
		skippedFlushing := false
		s.mu.Lock()
		for _, fe := range fileEntries {
			if !fe.IsDir() && strings.HasSuffix(fe.Name(), ".parquet") {
				if s.isFlushedAfterLocked(fe.Name(), snapshotSeq, skipFiles) {
					skippedFlushing = true
					continue
				}
				files = append(files, fe.Name())
			}
		}
		s.mu.Unlock()
		if len(files) == 0 {
			if !skippedFlushing {
				s.cacheMu.Lock()
				s.diskCountCache[cacheKey] = cachedDiskCountEntry{count: 0, expiresAt: now.Add(5 * time.Minute)}
				s.cacheMu.Unlock()
			}
			continue
		}
		sort.Strings(files)

		diskCount := 0
		filesScanned := 0
		scanDeadline := time.Now().Add(80 * time.Millisecond)
		// Scan backwards from newest file
		for i := len(files) - 1; i >= 0; i-- {
			if err := ctx.Err(); err != nil || time.Now().After(scanDeadline) {
				break
			}
			if filesScanned >= 15 {
				break
			}

			fileName := files[i]
			filePath := filepath.Join(typeDir, fileName)
			f, err := os.Open(filePath)
			if err != nil {
				continue
			}
			stat, err := f.Stat()
			if err != nil || stat.Size() == 0 {
				_ = f.Close()
				continue
			}

			// If file modification time is older than cutoff, all earlier files are older!
			if stat.ModTime().Before(cutoff.Add(-5 * time.Minute)) {
				_ = f.Close()
				break // Stop scanning older files in this directory!
			}

			filesScanned++
			if pf, err := parquet.OpenFile(f, stat.Size()); err == nil {
				diskCount += int(pf.NumRows())
			}
			_ = f.Close()
		}
		if diskCount > 0 {
			counts[logType] += diskCount
		}
		if !skippedFlushing {
			s.cacheMu.Lock()
			s.diskCountCache[cacheKey] = cachedDiskCountEntry{count: diskCount, expiresAt: now.Add(5 * time.Minute)}
			s.cacheMu.Unlock()
		}
	}

	return counts
}

// CountLogs24h counts records generated within the given duration for each log type.
func (s *Store) CountLogs24h(ctx context.Context, d time.Duration) map[string]int {
	return s.CountRecentLogs(ctx, d)
}

func hasRegexMeta(s string) bool {
	return regexp.QuoteMeta(s) != s
}

func containsFold(s, substr string) bool {
	if substr == "" {
		return true
	}
	if len(substr) > len(s) {
		return false
	}
	n := len(substr)
	first := substr[0]
	if first >= 'A' && first <= 'Z' {
		first += 'a' - 'A'
	}
	limit := len(s) - n
	for i := 0; i <= limit; i++ {
		c := s[i]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		if c == first && strings.EqualFold(s[i:i+n], substr) {
			return true
		}
	}
	return false
}

// Query searches across in-memory buffers and parquet files matching the filter.
func (s *Store) Query(ctx context.Context, filter LogFilter) ([]*ParquetLogRecord, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	limit := filter.Limit
	if limit <= 0 {
		limit = 10000
	}
	if limit > 20000 {
		limit = 20000
	}

	// Determine directories to scan
	dirs := make([]string, 0)
	var cleanFilterType string
	if filter.Type != "" {
		cleanType := filepath.Base(filepath.Clean(filter.Type))
		if cleanType != "." && cleanType != "/" && !strings.Contains(cleanType, "..") && filepath.IsLocal(cleanType) {
			cleanFilterType = cleanType
			targetDir := filepath.Clean(filepath.Join(s.dir, cleanType))
			rel, err := filepath.Rel(s.dir, targetDir)
			if err == nil && !strings.HasPrefix(rel, "..") {
				dirs = append(dirs, targetDir)
			}
		}
	} else {
		entries, err := os.ReadDir(s.dir)
		if err != nil {
			return nil, err
		}
		for _, e := range entries {
			if e.IsDir() {
				dirs = append(dirs, filepath.Join(s.dir, e.Name()))
			}
		}
	}

	var regexKeyword *regexp.Regexp
	if filter.Filter != "" && hasRegexMeta(filter.Filter) {
		regexKeyword, _ = regexp.Compile("(?i)" + filter.Filter)
	}
	var regexSrc *regexp.Regexp
	if filter.Src != "" && hasRegexMeta(filter.Src) {
		regexSrc, _ = regexp.Compile("(?i)" + filter.Src)
	}
	var regexTag *regexp.Regexp
	if filter.Tag != "" && hasRegexMeta(filter.Tag) {
		regexTag, _ = regexp.Compile("(?i)" + filter.Tag)
	}

	matchSyslogLevel := func(logStr string, targetLevel string) bool {
		targetLevel = strings.ToLower(targetLevel)
		if targetLevel == "" || targetLevel == "all" || targetLevel == "7" {
			return true
		}
		maxSev := -1
		switch targetLevel {
		case "high", "high+", "2":
			maxSev = 2
		case "low", "low+", "3":
			maxSev = 3
		case "warn", "warn+", "4":
			maxSev = 4
		case "info", "info+", "6":
			maxSev = 6
		}
		// Try finding "severity": N
		if idx := strings.Index(logStr, `"severity":`); idx != -1 {
			rest := strings.TrimSpace(logStr[idx+11:])
			if len(rest) > 0 && rest[0] >= '0' && rest[0] <= '7' {
				sev := int(rest[0] - '0')
				if maxSev >= 0 {
					return sev <= maxSev
				}
			}
		} else if idx := strings.Index(logStr, `"Severity":`); idx != -1 {
			rest := strings.TrimSpace(logStr[idx+11:])
			if len(rest) > 0 && rest[0] >= '0' && rest[0] <= '7' {
				sev := int(rest[0] - '0')
				if maxSev >= 0 {
					return sev <= maxSev
				}
			}
		}
		// String level check
		if maxSev == 2 {
			return containsFold(logStr, `"level":"high"`)
		} else if maxSev == 3 {
			return containsFold(logStr, `"level":"high"`) || containsFold(logStr, `"level":"low"`)
		} else if maxSev == 4 {
			return containsFold(logStr, `"level":"high"`) || containsFold(logStr, `"level":"low"`) || containsFold(logStr, `"level":"warn"`)
		}
		return true
	}

	matchRecord := func(rec *ParquetLogRecord) bool {
		if filter.StartTime > 0 && rec.Time < filter.StartTime {
			return false
		}
		if filter.EndTime > 0 && rec.Time > filter.EndTime {
			return false
		}
		if filter.Src != "" {
			if !containsFold(rec.Src, filter.Src) && (regexSrc == nil || !regexSrc.MatchString(rec.Src)) {
				return false
			}
		}
		if filter.Tag != "" {
			if regexTag != nil {
				if !regexTag.MatchString(rec.Log) {
					return false
				}
			} else if !containsFold(rec.Log, filter.Tag) {
				return false
			}
		}
		if filter.Level != "" && filter.Level != "all" {
			if !matchSyslogLevel(rec.Log, filter.Level) {
				return false
			}
		}
		if filter.Filter != "" {
			if regexKeyword != nil {
				if !regexKeyword.MatchString(rec.Log) && !regexKeyword.MatchString(rec.Src) {
					return false
				}
			} else {
				if !containsFold(rec.Log, filter.Filter) && !containsFold(rec.Src, filter.Filter) {
					return false
				}
			}
		}
		return true
	}

	results := make([]*ParquetLogRecord, 0, 256)

	// 1. Scan un-flushed in-memory buffers first (newest records, avoids synchronous disk Flush)
	var memSnapshot []*ParquetLogRecord
	skipFiles := make(map[string]bool)
	s.mu.Lock()
	snapshotSeq := s.flushSeq
	if cleanFilterType != "" {
		if batch, ok := s.flushingBuffers[cleanFilterType]; ok && len(batch.records) > 0 {
			skipFiles[batch.fileName] = true
			memSnapshot = append(memSnapshot, batch.records...)
		}
		if buf := s.typeBuffers[cleanFilterType]; len(buf) > 0 {
			memSnapshot = append(memSnapshot, buf...)
		}
	} else {
		for _, batch := range s.flushingBuffers {
			if len(batch.records) > 0 {
				skipFiles[batch.fileName] = true
				memSnapshot = append(memSnapshot, batch.records...)
			}
		}
		for _, buf := range s.typeBuffers {
			memSnapshot = append(memSnapshot, buf...)
		}
	}
	s.mu.Unlock()

	for i := len(memSnapshot) - 1; i >= 0 && len(results) < limit; i-- {
		rec := memSnapshot[i]
		if matchRecord(rec) {
			cp := *rec
			results = append(results, &cp)
		}
	}
	if len(results) >= limit {
		sort.Slice(results, func(i, j int) bool {
			return results[i].Time > results[j].Time
		})
		return results[:limit], nil
	}

	// 2. Collect parquet files on disk
	files := make([]string, 0)
	for _, d := range dirs {
		entries, err := os.ReadDir(d)
		if err != nil {
			continue
		}
		s.mu.Lock()
		for _, e := range entries {
			if !e.IsDir() && strings.HasSuffix(e.Name(), ".parquet") {
				if s.isFlushedAfterLocked(e.Name(), snapshotSeq, skipFiles) {
					continue
				}
				files = append(files, filepath.Join(d, e.Name()))
			}
		}
		s.mu.Unlock()
	}

	// Sort files newest first (reverse lexicographical based on timestamp naming)
	sort.Slice(files, func(i, j int) bool {
		return files[i] > files[j]
	})

	noContentFilter := filter.Filter == "" && filter.Src == "" && filter.Tag == "" && (filter.Level == "" || filter.Level == "all") && filter.EndTime == 0
	deadlineDur := 1500 * time.Millisecond
	if filter.StartTime > 0 || filter.Filter != "" || filter.Src != "" || filter.Tag != "" {
		deadlineDur = 3 * time.Second
	}
	queryDeadline := time.Now().Add(deadlineDur)

	if len(files) > 100 {
		// Trigger background compaction if directory is fragmented
		go func() {
			_, _ = s.Compact()
		}()
	}

	for _, file := range files {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if len(results) >= limit || time.Now().After(queryDeadline) {
			break
		}

		baseName := filepath.Base(file)
		if fts, ok := parseFilenameTime(baseName); ok {
			// Fast filename timestamp check for StartTime without os.Open/Stat
			if filter.StartTime > 0 && fts.Add(5*time.Minute).UnixNano() < filter.StartTime {
				if cleanFilterType != "" {
					// Files in a single type directory are sorted newest filename first;
					// all subsequent files have even older filename timestamps.
					break
				}
				continue
			}
			// Fast filename timestamp check for EndTime (if file was created > 24h after EndTime, skip)
			if filter.EndTime > 0 && fts.Add(-25*time.Hour).UnixNano() > filter.EndTime {
				continue
			}
		}

		f, err := os.Open(file)
		if err != nil {
			continue
		}

		stat, err := f.Stat()
		if err != nil {
			_ = f.Close()
			continue
		}

		// Skip files whose modification time (with 5-minute safety margin) is older than filter.StartTime
		if filter.StartTime > 0 && stat.ModTime().Add(5*time.Minute).UnixNano() < filter.StartTime {
			_ = f.Close()
			continue
		}

		pf, err := parquet.OpenFile(f, stat.Size())
		if err != nil {
			_ = f.Close()
			continue
		}

		reader := parquet.NewGenericReader[ParquetLogRecord](pf)
		needed := limit - len(results)
		if noContentFilter && filter.StartTime == 0 {
			if numRows := pf.NumRows(); numRows > int64(needed) {
				_ = reader.SeekToRow(numRows - int64(needed))
			}
		}

		buffer := make([]ParquetLogRecord, 512)
		var fileMatches []*ParquetLogRecord

		for {
			if ctx.Err() != nil || time.Now().After(queryDeadline) {
				break
			}
			n, err := reader.Read(buffer)
			if n > 0 {
				for i := 0; i < n; i++ {
					rec := buffer[i]
					if matchRecord(&rec) {
						cp := rec
						fileMatches = append(fileMatches, &cp)
					}
				}
			}
			if err != nil {
				break
			}
		}
		_ = reader.Close()
		_ = f.Close()

		// Append newest records from this file first
		for i := len(fileMatches) - 1; i >= 0 && len(results) < limit; i-- {
			results = append(results, fileMatches[i])
		}
	}

	// Sort descending by time
	sort.Slice(results, func(i, j int) bool {
		return results[i].Time > results[j].Time
	})
	if len(results) > limit {
		results = results[:limit]
	}

	return results, nil
}

func isAllDigits(s string) bool {
	if len(s) == 0 {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func parseFilenameTime(name string) (time.Time, bool) {
	idx := strings.IndexByte(name, '_')
	if idx < 0 || len(name) < idx+1+14 {
		return time.Time{}, false
	}
	tsStr := name[idx+1 : idx+1+14]
	if !isAllDigits(tsStr) {
		return time.Time{}, false
	}
	t, err := time.ParseInLocation("20060102150405", tsStr, time.Local)
	if err != nil {
		return time.Time{}, false
	}
	return t, true
}

func extractFileTimestamp14(logType, name string, modTime time.Time) string {
	prefix := logType + "_"
	if strings.HasPrefix(name, prefix) && len(name) >= len(prefix)+14 {
		ts := name[len(prefix) : len(prefix)+14]
		if isAllDigits(ts) {
			modStr := modTime.Format("20060102150405")
			if modStr[:8] < ts[:8] {
				return modStr
			}
			return ts
		}
	}
	return modTime.Format("20060102150405")
}

// Compact merges fragmented small parquet files in each log type directory into larger consolidated files.
// Past days are merged per day (YYYYMMDD), past hours of today are merged per hour (YYYYMMDDHH),
// and completed 10-minute windows of the current hour are merged per 10-minute window.
func (s *Store) Compact() (int, error) {
	s.compactMu.Lock()
	defer s.compactMu.Unlock()

	st := time.Now()
	slog.Info("Starting parquet log compaction", "dir", s.dir)

	_ = s.Flush()

	entries, err := os.ReadDir(s.dir)
	if err != nil {
		if os.IsNotExist(err) {
			slog.Info("Parquet log compaction skipped: directory does not exist", "dir", s.dir)
			return 0, nil
		}
		slog.Error("Failed to read parquet root directory for compaction", "dir", s.dir, "error", err)
		return 0, err
	}

	now := time.Now()
	totalMerged := 0
	totalCreated := 0
	totalRecords := 0
	var firstErr error

	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		logType := e.Name()
		typeDir := filepath.Join(s.dir, logType)
		merged, created, recs, err := s.compactTypeDir(typeDir, logType, now)
		totalMerged += merged
		totalCreated += created
		totalRecords += recs
		if err != nil && firstErr == nil {
			firstErr = err
		}
	}

	if totalMerged > 0 {
		s.cacheMu.Lock()
		s.diskCountCache = make(map[string]cachedDiskCountEntry)
		s.pollingLogCache = make(map[string]cachedPollingEntry)
		s.cacheMu.Unlock()

		slog.Info("Parquet log compaction finished",
			"mergedSourceFiles", totalMerged,
			"compactedFiles", totalCreated,
			"records", totalRecords,
			"reducedFiles", totalMerged-totalCreated,
			"duration", time.Since(st),
		)
	} else {
		slog.Info("Parquet log compaction completed: no small files to merge", "duration", time.Since(st))
	}

	return totalMerged, firstErr
}

type compactCandidate struct {
	path    string
	name    string
	ts14    string
	modTime time.Time
	size    int64
}

func (s *Store) compactTypeDir(typeDir, logType string, now time.Time) (int, int, int, error) {
	entries, err := os.ReadDir(typeDir)
	if err != nil {
		return 0, 0, 0, err
	}

	todayStr := now.Format("20060102")
	curHourStr := now.Format("2006010215")
	curTenMinStr := now.Format("200601021504")[:11]

	buckets := make(map[string][]compactCandidate)
	var bucketKeys []string

	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		// Clean up any leftover temporary compaction files
		if strings.HasPrefix(name, "compacting_") || strings.HasSuffix(name, ".tmp") {
			_ = os.Remove(filepath.Join(typeDir, name))
			continue
		}
		if !strings.HasSuffix(name, ".parquet") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		// Skip files that are already large enough
		if info.Size() >= maxCompactedFileSizeBytes {
			continue
		}

		ts14 := extractFileTimestamp14(logType, name, info.ModTime())
		var key string
		if ts14[:8] < todayStr {
			key = "day_" + ts14[:8]
		} else if ts14[:10] < curHourStr {
			key = "hour_" + ts14[:10]
		} else if ts14[:11] < curTenMinStr {
			key = "ten_" + ts14[:11]
		} else {
			continue
		}

		if _, exists := buckets[key]; !exists {
			bucketKeys = append(bucketKeys, key)
		}
		buckets[key] = append(buckets[key], compactCandidate{
			path:    filepath.Join(typeDir, name),
			name:    name,
			ts14:    ts14,
			modTime: info.ModTime(),
			size:    info.Size(),
		})
	}

	// Sort bucket keys descending so newest buckets (today's completed windows, yesterday, etc.) are compacted first
	sort.Slice(bucketKeys, func(i, j int) bool {
		return bucketKeys[i] > bucketKeys[j]
	})
	mergedFilesCount := 0
	createdFilesCount := 0
	recordsCount := 0

	for _, key := range bucketKeys {
		cands := buckets[key]
		if len(cands) < 2 {
			continue
		}
		// Sort oldest first so rows inside the compacted file stay in chronological order
		sort.Slice(cands, func(i, j int) bool {
			if cands[i].ts14 != cands[j].ts14 {
				return cands[i].ts14 < cands[j].ts14
			}
			return cands[i].name < cands[j].name
		})

		merged, created, recs, err := s.compactBucket(typeDir, logType, cands, key)
		if err != nil {
			return mergedFilesCount, createdFilesCount, recordsCount, err
		}
		mergedFilesCount += merged
		createdFilesCount += created
		recordsCount += recs
	}

	return mergedFilesCount, createdFilesCount, recordsCount, nil
}

func (s *Store) compactBucket(typeDir, logType string, cands []compactCandidate, bucketKey string) (int, int, int, error) {
	bucketStart := time.Now()
	maxTS14 := cands[len(cands)-1].ts14
	maxModTime := cands[len(cands)-1].modTime
	for _, c := range cands {
		if c.modTime.After(maxModTime) {
			maxModTime = c.modTime
		}
		if c.ts14 > maxTS14 {
			maxTS14 = c.ts14
		}
	}

	var createdTempFiles []string
	var createdFinalFiles []string

	var currentWriter *parquet.GenericWriter[ParquetLogRecord]
	var currentFile *os.File
	var currentCount int
	seq := 0

	closeCurrentWriter := func() error {
		if currentWriter != nil {
			if err := currentWriter.Close(); err != nil {
				_ = currentFile.Close()
				currentWriter = nil
				currentFile = nil
				return err
			}
			if err := currentFile.Close(); err != nil {
				currentWriter = nil
				currentFile = nil
				return err
			}
			currentWriter = nil
			currentFile = nil
		}
		return nil
	}

	cleanupTemps := func() {
		for _, tf := range createdTempFiles {
			_ = os.Remove(tf)
		}
	}

	openNewWriter := func() error {
		if err := closeCurrentWriter(); err != nil {
			return err
		}
		randBytes := make([]byte, 4)
		_, _ = rand.Read(randBytes)
		randHex := hex.EncodeToString(randBytes)

		tmpName := fmt.Sprintf("compacting_%s_%s_c%04d_%s.parquet.tmp", logType, maxTS14, seq, randHex)
		finalName := fmt.Sprintf("%s_%s_c%04d_%s.parquet", logType, maxTS14, seq, randHex)
		seq++

		tmpPath := filepath.Join(typeDir, tmpName)
		finalPath := filepath.Join(typeDir, finalName)

		outFile, err := os.OpenFile(tmpPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0644)
		if err != nil {
			return fmt.Errorf("create compacted parquet file: %w", err)
		}
		currentFile = outFile
		currentWriter = parquet.NewGenericWriter[ParquetLogRecord](outFile)
		currentCount = 0

		createdTempFiles = append(createdTempFiles, tmpPath)
		createdFinalFiles = append(createdFinalFiles, finalPath)
		return nil
	}

	defer func() {
		_ = closeCurrentWriter()
	}()

	buf := make([]ParquetLogRecord, 1024)
	totalProcessed := 0
	var validSourceFiles []string

	for _, cand := range cands {
		f, err := os.Open(cand.path)
		if err != nil {
			continue
		}
		fi, err := f.Stat()
		if err != nil || fi.Size() == 0 {
			_ = f.Close()
			if err == nil && fi.Size() == 0 {
				validSourceFiles = append(validSourceFiles, cand.path)
			}
			continue
		}
		pf, err := parquet.OpenFile(f, fi.Size())
		if err != nil {
			_ = f.Close()
			continue
		}

		reader := parquet.NewGenericReader[ParquetLogRecord](pf)
		fileReadOK := true
		for {
			n, rErr := reader.Read(buf)
			if n > 0 {
				if currentWriter == nil {
					if err := openNewWriter(); err != nil {
						_ = reader.Close()
						_ = f.Close()
						cleanupTemps()
						return 0, 0, 0, err
					}
				}
				if _, wErr := currentWriter.Write(buf[:n]); wErr != nil {
					_ = reader.Close()
					_ = f.Close()
					cleanupTemps()
					return 0, 0, 0, fmt.Errorf("write compacted parquet: %w", wErr)
				}
				currentCount += n
				totalProcessed += n

				if currentCount >= maxCompactedRecordsPerFile {
					if err := openNewWriter(); err != nil {
						_ = reader.Close()
						_ = f.Close()
						cleanupTemps()
						return 0, 0, 0, err
					}
				}
			}
			if rErr != nil {
				break
			}
		}
		_ = reader.Close()
		_ = f.Close()
		if fileReadOK {
			validSourceFiles = append(validSourceFiles, cand.path)
		}
	}

	if err := closeCurrentWriter(); err != nil {
		cleanupTemps()
		return 0, 0, 0, err
	}

	if totalProcessed == 0 || len(validSourceFiles) < 2 {
		cleanupTemps()
		return 0, 0, 0, nil
	}

	// Preserve maxModTime on compacted files and atomically rename into place
	for i := range createdTempFiles {
		_ = os.Chtimes(createdTempFiles[i], maxModTime, maxModTime)
		if err := os.Rename(createdTempFiles[i], createdFinalFiles[i]); err != nil {
			cleanupTemps()
			return 0, 0, 0, err
		}
	}

	// Remove the original small source files
	for _, srcPath := range validSourceFiles {
		_ = os.Remove(srcPath)
	}

	s.cacheMu.Lock()
	for _, srcPath := range validSourceFiles {
		delete(s.fileRowsCache, filepath.Base(srcPath))
	}
	if len(createdFinalFiles) == 1 {
		s.fileRowsCache[filepath.Base(createdFinalFiles[0])] = int64(totalProcessed)
	}
	s.cacheMu.Unlock()

	slog.Info("Compacted parquet bucket",
		"type", logType,
		"bucket", bucketKey,
		"sourceFiles", len(validSourceFiles),
		"compactedFiles", len(createdFinalFiles),
		"records", totalProcessed,
		"duration", time.Since(bucketStart),
	)

	return len(validSourceFiles), len(createdFinalFiles), totalProcessed, nil
}

// Rotate removes files older than retentionDays.
func (s *Store) Rotate(retentionDays int) (int, error) {
	if retentionDays <= 0 {
		return 0, nil
	}
	cutoff := time.Now().AddDate(0, 0, -retentionDays)
	deleted := 0
	var deletedFiles []string

	err := filepath.Walk(s.dir, func(path string, info os.FileInfo, err error) error {
		if err != nil || info == nil || info.IsDir() {
			return nil
		}
		if strings.HasSuffix(info.Name(), ".parquet") && info.ModTime().Before(cutoff) {
			if rmErr := os.Remove(path); rmErr == nil {
				deleted++
				deletedFiles = append(deletedFiles, info.Name())
			}
		}
		return nil
	})
	if deleted > 0 {
		s.cacheMu.Lock()
		for _, name := range deletedFiles {
			delete(s.fileRowsCache, name)
		}
		s.totalCountLoaded = false
		s.diskCountCache = make(map[string]cachedDiskCountEntry)
		s.pollingLogCache = make(map[string]cachedPollingEntry)
		s.cacheMu.Unlock()

		go func() {
			_, _ = s.rescanTotalCounts(context.Background(), true)
		}()
	}
	return deleted, err
}

// DeleteLogs removes all parquet files for the given logType, or all types if empty.
func (s *Store) DeleteLogs(_ context.Context, logType string) error {
	s.scanMu.Lock()
	defer s.scanMu.Unlock()

	s.mu.Lock()
	if logType != "" {
		delete(s.typeBuffers, logType)
	} else {
		s.typeBuffers = make(map[string][]*ParquetLogRecord)
		s.bufferCount = 0
	}
	s.mu.Unlock()

	s.cacheMu.Lock()
	s.diskCountCache = make(map[string]cachedDiskCountEntry)
	if logType != "" {
		s.totalCountCache[logType] = 0
		for k := range s.fileRowsCache {
			if strings.HasPrefix(k, logType+"_") {
				delete(s.fileRowsCache, k)
			}
		}
	} else {
		s.totalCountCache = make(map[string]int64)
		s.fileRowsCache = make(map[string]int64)
		s.totalCountLoaded = true
	}
	if logType == "" || logType == "polling" {
		s.pollingLogCache = make(map[string]cachedPollingEntry)
	}
	s.cacheMu.Unlock()

	if logType != "" {
		cleanType := filepath.Base(filepath.Clean(logType))
		if cleanType == "." || cleanType == "/" || strings.Contains(cleanType, "..") || !filepath.IsLocal(cleanType) {
			return fmt.Errorf("invalid log type: %s", logType)
		}
		typeDir := filepath.Clean(filepath.Join(s.dir, cleanType))
		rel, err := filepath.Rel(s.dir, typeDir)
		if err != nil || strings.HasPrefix(rel, "..") {
			return fmt.Errorf("invalid log type path: %s", logType)
		}
		return os.RemoveAll(typeDir)
	}

	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if e.IsDir() {
			_ = os.RemoveAll(filepath.Join(s.dir, e.Name()))
		}
	}
	return nil
}

func parsePollingLogRecord(rec *ParquetLogRecord) *datastore.PollingLogEnt {
	ent := &datastore.PollingLogEnt{
		Time:      rec.Time,
		PollingID: rec.Src,
	}
	var payload struct {
		State  string                 `json:"State"`
		Result map[string]interface{} `json:"Result"`
	}
	if err := json.Unmarshal([]byte(rec.Log), &payload); err == nil && payload.Result != nil {
		ent.State = payload.State
		ent.Result = payload.Result
	} else {
		var raw map[string]interface{}
		if err := json.Unmarshal([]byte(rec.Log), &raw); err == nil {
			ent.Result = raw
			if st, ok := raw["state"].(string); ok {
				ent.State = st
			}
		}
	}
	return ent
}

// GetRecentPollingLog retrieves up to `limit` most recent polling log entries in chronological order.
func (s *Store) GetRecentPollingLog(ctx context.Context, pollingID string, limit int) ([]*datastore.PollingLogEnt, error) {
	if limit <= 0 {
		limit = 100
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	s.cacheMu.RLock()
	cached, hasCached := s.pollingLogCache[pollingID]
	s.cacheMu.RUnlock()
	if hasCached && cached.limit >= limit {
		res := make([]*datastore.PollingLogEnt, len(cached.logs))
		copy(res, cached.logs)
		if len(res) > limit {
			res = res[len(res)-limit:]
		}
		return res, nil
	}

	var memResults []*datastore.PollingLogEnt
	var skipFiles map[string]bool

	// 1. Read un-flushed in-memory buffer (newest logs!)
	s.mu.Lock()
	snapshotSeq := s.flushSeq
	if buf, ok := s.typeBuffers["polling"]; ok && len(buf) > 0 {
		for i := len(buf) - 1; i >= 0; i-- {
			rec := buf[i]
			if rec.Src == pollingID {
				memResults = append(memResults, parsePollingLogRecord(rec))
				if len(memResults) >= limit {
					break
				}
			}
		}
	}
	if batch, ok := s.flushingBuffers["polling"]; ok && len(batch.records) > 0 {
		skipFiles = map[string]bool{batch.fileName: true}
		if len(memResults) < limit {
			for i := len(batch.records) - 1; i >= 0; i-- {
				rec := batch.records[i]
				if rec.Src == pollingID {
					memResults = append(memResults, parsePollingLogRecord(rec))
					if len(memResults) >= limit {
						break
					}
				}
			}
		}
	}
	s.mu.Unlock()

	// Reverse memory results to chronological order (oldest first)
	for i, j := 0, len(memResults)-1; i < j; i, j = i+1, j-1 {
		memResults[i], memResults[j] = memResults[j], memResults[i]
	}

	if len(memResults) >= limit {
		s.cacheMu.Lock()
		s.pollingLogCache[pollingID] = cachedPollingEntry{logs: memResults, limit: limit}
		s.cacheMu.Unlock()
		return memResults, nil
	}

	pollingDir := filepath.Join(s.dir, "polling")
	entries, err := os.ReadDir(pollingDir)
	if err != nil {
		if os.IsNotExist(err) {
			return memResults, nil
		}
		return nil, err
	}

	files := make([]string, 0)
	s.mu.Lock()
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".parquet") {
			if s.isFlushedAfterLocked(e.Name(), snapshotSeq, skipFiles) {
				continue
			}
			files = append(files, filepath.Join(pollingDir, e.Name()))
		}
	}
	s.mu.Unlock()
	if len(files) == 0 {
		s.cacheMu.Lock()
		s.pollingLogCache[pollingID] = cachedPollingEntry{logs: memResults, limit: limit}
		s.cacheMu.Unlock()
		return memResults, nil
	}

	// Sort files oldest first
	sort.Strings(files)

	var diskResults []*datastore.PollingLogEnt
	filesChecked := 0
	scanDeadline := time.Now().Add(200 * time.Millisecond)
	// Scan at most 3 newest files with strict wall-clock deadline to guarantee fast response
	for i := len(files) - 1; i >= 0; i-- {
		if err := ctx.Err(); err != nil || time.Now().After(scanDeadline) {
			break
		}
		if filesChecked >= 3 {
			break
		}
		filesChecked++

		filePath := files[i]
		f, err := os.Open(filePath)
		if err != nil {
			continue
		}
		stat, err := f.Stat()
		if err != nil || stat.Size() == 0 {
			_ = f.Close()
			continue
		}

		pf, err := parquet.OpenFile(f, stat.Size())
		if err != nil {
			_ = f.Close()
			continue
		}

		reader := parquet.NewGenericReader[ParquetLogRecord](pf)
		buf := make([]ParquetLogRecord, 256)
		var fileLogs []*datastore.PollingLogEnt
		rowsRead := 0
		for {
			if err := ctx.Err(); err != nil || time.Now().After(scanDeadline) {
				break
			}
			n, rErr := reader.Read(buf)
			rowsRead += n
			for j := 0; j < n; j++ {
				rec := &buf[j]
				if rec.Src != pollingID {
					continue
				}
				fileLogs = append(fileLogs, parsePollingLogRecord(rec))
			}
			if rErr != nil || rowsRead >= 2000 {
				break
			}
		}
		_ = reader.Close()
		_ = f.Close()

		diskResults = append(fileLogs, diskResults...)
		if len(diskResults)+len(memResults) >= limit {
			break
		}
	}

	allResults := make([]*datastore.PollingLogEnt, 0, len(diskResults)+len(memResults))
	allResults = append(allResults, diskResults...)
	allResults = append(allResults, memResults...)
	if len(allResults) > limit {
		allResults = allResults[len(allResults)-limit:]
	}

	s.cacheMu.Lock()
	s.pollingLogCache[pollingID] = cachedPollingEntry{
		logs:  allResults,
		limit: limit,
	}
	s.cacheMu.Unlock()

	return allResults, nil
}

// GetAllPollingLog retrieves all polling log entries for a given polling ID in chronological order.
func (s *Store) GetAllPollingLog(ctx context.Context, pollingID string) ([]*datastore.PollingLogEnt, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	_ = s.Flush()

	pollingDir := filepath.Join(s.dir, "polling")
	entries, err := os.ReadDir(pollingDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}

	files := make([]string, 0)
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".parquet") {
			files = append(files, filepath.Join(pollingDir, e.Name()))
		}
	}
	// Sort files oldest first (chronological order)
	sort.Strings(files)

	var results []*datastore.PollingLogEnt
	for _, filePath := range files {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		f, err := os.Open(filePath)
		if err != nil {
			continue
		}
		stat, err := f.Stat()
		if err != nil || stat.Size() == 0 {
			_ = f.Close()
			continue
		}

		pf, err := parquet.OpenFile(f, stat.Size())
		if err != nil {
			_ = f.Close()
			continue
		}

		reader := parquet.NewGenericReader[ParquetLogRecord](pf)
		buf := make([]ParquetLogRecord, 256)
		for {
			n, rErr := reader.Read(buf)
			for i := 0; i < n; i++ {
				rec := &buf[i]
				if rec.Src != pollingID {
					continue
				}
				var payload struct {
					State  string                 `json:"State"`
					Result map[string]interface{} `json:"Result"`
				}
				ent := &datastore.PollingLogEnt{
					Time:      rec.Time,
					PollingID: rec.Src,
				}
				if err := json.Unmarshal([]byte(rec.Log), &payload); err == nil && payload.Result != nil {
					ent.State = payload.State
					ent.Result = payload.Result
				} else {
					var raw map[string]interface{}
					if err := json.Unmarshal([]byte(rec.Log), &raw); err == nil {
						ent.Result = raw
						if st, ok := raw["state"].(string); ok {
							ent.State = st
						}
					}
				}
				results = append(results, ent)
			}
			if rErr != nil {
				break
			}
		}
		_ = reader.Close()
		_ = f.Close()
	}

	return results, nil
}

// QueryPollingLogs retrieves polling logs for pollingID within [startTime, endTime] (UnixNano, 0 = unbounded),
// returning up to limit most recent records in chronological order along with a truncated flag.
func (s *Store) QueryPollingLogs(ctx context.Context, pollingID string, startTime, endTime int64, limit int) ([]*datastore.PollingLogEnt, bool, error) {
	if pollingID == "" {
		return nil, false, fmt.Errorf("polling ID is empty")
	}
	if err := ctx.Err(); err != nil {
		return nil, false, err
	}
	if limit <= 0 {
		limit = 10000
	}
	if limit > 50000 {
		limit = 50000
	}

	matchTime := func(t int64) bool {
		if startTime > 0 && t < startTime {
			return false
		}
		if endTime > 0 && t > endTime {
			return false
		}
		return true
	}

	// 1. Collect matching records from un-flushed in-memory buffer without flushing
	var memResults []*datastore.PollingLogEnt
	var skipFiles map[string]bool
	s.mu.Lock()
	snapshotSeq := s.flushSeq
	if batch, ok := s.flushingBuffers["polling"]; ok && len(batch.records) > 0 {
		skipFiles = map[string]bool{batch.fileName: true}
		for _, rec := range batch.records {
			if rec.Src == pollingID && matchTime(rec.Time) {
				memResults = append(memResults, parsePollingLogRecord(rec))
			}
		}
	}
	if buf, ok := s.typeBuffers["polling"]; ok && len(buf) > 0 {
		for _, rec := range buf {
			if rec.Src == pollingID && matchTime(rec.Time) {
				memResults = append(memResults, parsePollingLogRecord(rec))
			}
		}
	}
	s.mu.Unlock()

	// 2. Scan disk parquet files from newest to oldest
	var diskResults []*datastore.PollingLogEnt
	truncated := false

	pollingDir := filepath.Join(s.dir, "polling")
	entries, err := os.ReadDir(pollingDir)
	if err != nil {
		if !os.IsNotExist(err) {
			return nil, false, err
		}
	} else {
		files := make([]string, 0, len(entries))
		s.mu.Lock()
		for _, e := range entries {
			if !e.IsDir() && strings.HasSuffix(e.Name(), ".parquet") {
				if s.isFlushedAfterLocked(e.Name(), snapshotSeq, skipFiles) {
					continue
				}
				files = append(files, filepath.Join(pollingDir, e.Name()))
			}
		}
		s.mu.Unlock()
		// Sort descending by filename timestamp (newest first)
		sort.Slice(files, func(i, j int) bool {
			return files[i] > files[j]
		})

		scanDeadline := time.Now().Add(5 * time.Second)
		for idx, filePath := range files {
			if err := ctx.Err(); err != nil {
				return nil, false, err
			}
			if time.Now().After(scanDeadline) {
				truncated = true
				break
			}

			baseName := filepath.Base(filePath)
			curTs, curTsOk := parseFilenameTime(baseName)
			if curTsOk {
				if startTime > 0 && curTs.Add(5*time.Minute).UnixNano() < startTime {
					break
				}
				if endTime > 0 && curTs.Add(-25*time.Hour).UnixNano() > endTime {
					continue
				}
			}

			f, err := os.Open(filePath)
			if err != nil {
				continue
			}
			stat, err := f.Stat()
			if err != nil || stat.Size() == 0 {
				_ = f.Close()
				continue
			}
			if startTime > 0 && stat.ModTime().Add(5*time.Minute).UnixNano() < startTime {
				_ = f.Close()
				continue
			}

			pf, err := parquet.OpenFile(f, stat.Size())
			if err != nil {
				_ = f.Close()
				continue
			}

			reader := parquet.NewGenericReader[ParquetLogRecord](pf)
			buf := make([]ParquetLogRecord, 512)
			for {
				if err := ctx.Err(); err != nil {
					_ = reader.Close()
					_ = f.Close()
					return nil, false, err
				}
				n, rErr := reader.Read(buf)
				for j := 0; j < n; j++ {
					rec := &buf[j]
					if rec.Src == pollingID && matchTime(rec.Time) {
						diskResults = append(diskResults, parsePollingLogRecord(rec))
					}
				}
				if rErr != nil {
					break
				}
			}
			_ = reader.Close()
			_ = f.Close()

			// Stop once we have collected more than limit records from the newest files,
			// but finish scanning any files that share the same filename second prefix
			// because random hex suffixes do not preserve sub-second flush order.
			if len(diskResults)+len(memResults) > limit {
				if idx+1 < len(files) {
					nextTs, nextTsOk := parseFilenameTime(filepath.Base(files[idx+1]))
					if curTsOk && nextTsOk && curTs.Equal(nextTs) {
						continue
					}
					truncated = true
				}
				break
			}
		}
	}

	allResults := make([]*datastore.PollingLogEnt, 0, len(diskResults)+len(memResults))
	allResults = append(allResults, diskResults...)
	allResults = append(allResults, memResults...)

	sort.SliceStable(allResults, func(i, j int) bool {
		return allResults[i].Time < allResults[j].Time
	})

	if len(allResults) > limit {
		truncated = true
		allResults = allResults[len(allResults)-limit:]
	}

	return allResults, truncated, nil
}

// GetPollingLogsBatch retrieves polling logs for multiple pollingIDs within [startTime, endTime] (UnixNano, 0 = unbounded)
// in a single parallel pass across matching Parquet files plus un-flushed in-memory buffers.
func (s *Store) GetPollingLogsBatch(ctx context.Context, pollingIDs []string, startTime, endTime int64, progressCb func(done, total int)) map[string][]*datastore.PollingLogEnt {
	res := make(map[string][]*datastore.PollingLogEnt, len(pollingIDs))
	if len(pollingIDs) == 0 {
		return res
	}
	targetMap := make(map[string]bool, len(pollingIDs))
	for _, id := range pollingIDs {
		if id != "" {
			targetMap[id] = true
		}
	}
	if len(targetMap) == 0 {
		return res
	}

	matchTime := func(t int64) bool {
		if startTime > 0 && t < startTime {
			return false
		}
		if endTime > 0 && t > endTime {
			return false
		}
		return true
	}

	var mu sync.Mutex
	appendLog := func(id string, ent *datastore.PollingLogEnt) {
		mu.Lock()
		res[id] = append(res[id], ent)
		mu.Unlock()
	}

	// 1. Collect matching records from un-flushed in-memory buffer without flushing
	var skipFiles map[string]bool
	s.mu.Lock()
	snapshotSeq := s.flushSeq
	if batch, ok := s.flushingBuffers["polling"]; ok && len(batch.records) > 0 {
		skipFiles = map[string]bool{batch.fileName: true}
		for _, rec := range batch.records {
			if targetMap[rec.Src] && matchTime(rec.Time) {
				appendLog(rec.Src, parsePollingLogRecord(rec))
			}
		}
	}
	if buf, ok := s.typeBuffers["polling"]; ok && len(buf) > 0 {
		for _, rec := range buf {
			if targetMap[rec.Src] && matchTime(rec.Time) {
				appendLog(rec.Src, parsePollingLogRecord(rec))
			}
		}
	}
	s.mu.Unlock()

	// 2. Scan matching disk parquet files in parallel
	pollingDir := filepath.Join(s.dir, "polling")
	entries, err := os.ReadDir(pollingDir)
	if err == nil {
		var files []string
		s.mu.Lock()
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".parquet") {
				continue
			}
			if s.isFlushedAfterLocked(e.Name(), snapshotSeq, skipFiles) {
				continue
			}
			baseName := e.Name()
			curTs, curTsOk := parseFilenameTime(baseName)
			if curTsOk {
				if startTime > 0 && curTs.Add(5*time.Minute).UnixNano() < startTime {
					continue
				}
				if endTime > 0 && curTs.Add(-25*time.Hour).UnixNano() > endTime {
					continue
				}
			}
			files = append(files, filepath.Join(pollingDir, baseName))
		}
		s.mu.Unlock()

		totalFiles := len(files)
		if progressCb != nil && totalFiles > 0 {
			progressCb(0, totalFiles)
		}

		if totalFiles > 0 {
			workers := runtime.GOMAXPROCS(0)
			if workers > 4 {
				workers = 4
			}
			if workers < 1 {
				workers = 1
			}
			if totalFiles < workers {
				workers = totalFiles
			}

			fileCh := make(chan string, totalFiles)
			for _, f := range files {
				fileCh <- f
			}
			close(fileCh)

			var doneCount atomic.Int64
			var wg sync.WaitGroup
			for w := 0; w < workers; w++ {
				wg.Add(1)
				go func() {
					defer wg.Done()
					buf := make([]ParquetLogRecord, 512)
					for filePath := range fileCh {
						if ctx != nil && ctx.Err() != nil {
							return
						}
						f, openErr := os.Open(filePath)
						if openErr == nil {
							stat, statErr := f.Stat()
							if statErr == nil && stat.Size() > 0 && !(startTime > 0 && stat.ModTime().Add(5*time.Minute).UnixNano() < startTime) {
								if pf, pfErr := parquet.OpenFile(f, stat.Size()); pfErr == nil {
									reader := parquet.NewGenericReader[ParquetLogRecord](pf)
									local := make(map[string][]*datastore.PollingLogEnt)
									for {
										if ctx != nil && ctx.Err() != nil {
											break
										}
										n, rErr := reader.Read(buf)
										for j := 0; j < n; j++ {
											rec := &buf[j]
											if targetMap[rec.Src] && matchTime(rec.Time) {
												local[rec.Src] = append(local[rec.Src], parsePollingLogRecord(rec))
											}
										}
										if rErr != nil {
											break
										}
									}
									_ = reader.Close()
									if len(local) > 0 {
										mu.Lock()
										for k, v := range local {
											res[k] = append(res[k], v...)
										}
										mu.Unlock()
									}
								}
							}
							_ = f.Close()
						}
						done := int(doneCount.Add(1))
						if progressCb != nil {
							progressCb(done, totalFiles)
						}
					}
				}()
			}
			wg.Wait()
		}
	}

	// 3. Sort each polling's logs chronologically
	for _, list := range res {
		sort.SliceStable(list, func(i, j int) bool {
			return list[i].Time < list[j].Time
		})
	}
	return res
}

// DeletePollingLogs removes all stored polling log records matching pollingID
// from both the in-memory buffer and Parquet files on disk.
func (s *Store) DeletePollingLogs(ctx context.Context, pollingID string) error {
	if pollingID == "" {
		return fmt.Errorf("polling ID is empty")
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	s.scanMu.Lock()
	defer s.scanMu.Unlock()
	s.compactMu.Lock()
	defer s.compactMu.Unlock()

	// 1. Remove matching records from in-memory buffer
	s.mu.Lock()
	if buf, ok := s.typeBuffers["polling"]; ok && len(buf) > 0 {
		filtered := make([]*ParquetLogRecord, 0, len(buf))
		removed := 0
		for _, rec := range buf {
			if rec.Src == pollingID {
				removed++
				continue
			}
			filtered = append(filtered, rec)
		}
		if removed > 0 {
			if len(filtered) == 0 {
				delete(s.typeBuffers, "polling")
			} else {
				s.typeBuffers["polling"] = filtered
			}
			s.bufferCount -= removed
			if s.bufferCount < 0 {
				s.bufferCount = 0
			}
		}
	}
	s.mu.Unlock()

	// 2. Evict polling cache entry
	s.cacheMu.Lock()
	delete(s.pollingLogCache, pollingID)
	s.cacheMu.Unlock()

	pollingDir := filepath.Join(s.dir, "polling")
	entries, err := os.ReadDir(pollingDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}

	var removedTotal int64
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".parquet") {
			continue
		}
		if err := ctx.Err(); err != nil {
			return err
		}

		filePath := filepath.Join(pollingDir, e.Name())
		f, err := os.Open(filePath)
		if err != nil {
			continue
		}
		stat, err := f.Stat()
		if err != nil || stat.Size() == 0 {
			_ = f.Close()
			continue
		}
		modTime := stat.ModTime()

		pf, err := parquet.OpenFile(f, stat.Size())
		if err != nil {
			_ = f.Close()
			continue
		}

		reader := parquet.NewGenericReader[ParquetLogRecord](pf)
		buf := make([]ParquetLogRecord, 512)
		var kept []ParquetLogRecord
		var matchedCount int64
		for {
			n, rErr := reader.Read(buf)
			for i := 0; i < n; i++ {
				if buf[i].Src == pollingID {
					matchedCount++
				} else {
					kept = append(kept, buf[i])
				}
			}
			if rErr != nil {
				break
			}
		}
		_ = reader.Close()
		_ = f.Close()

		if matchedCount == 0 {
			continue
		}
		removedTotal += matchedCount

		if len(kept) == 0 {
			if rmErr := os.Remove(filePath); rmErr != nil {
				return rmErr
			}
			s.cacheMu.Lock()
			delete(s.fileRowsCache, e.Name())
			s.cacheMu.Unlock()
			continue
		}

		tmpPath := filePath + ".del.tmp"
		outFile, err := os.OpenFile(tmpPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0644)
		if err != nil {
			return err
		}
		writer := parquet.NewGenericWriter[ParquetLogRecord](outFile)
		if _, wErr := writer.Write(kept); wErr != nil {
			_ = writer.Close()
			_ = outFile.Close()
			_ = os.Remove(tmpPath)
			return wErr
		}
		if cErr := writer.Close(); cErr != nil {
			_ = outFile.Close()
			_ = os.Remove(tmpPath)
			return cErr
		}
		if cErr := outFile.Close(); cErr != nil {
			_ = os.Remove(tmpPath)
			return cErr
		}
		_ = os.Chtimes(tmpPath, modTime, modTime)
		if rErr := os.Rename(tmpPath, filePath); rErr != nil {
			_ = os.Remove(tmpPath)
			return rErr
		}

		s.cacheMu.Lock()
		s.fileRowsCache[e.Name()] = int64(len(kept))
		s.cacheMu.Unlock()
	}

	if removedTotal > 0 {
		s.cacheMu.Lock()
		s.diskCountCache = make(map[string]cachedDiskCountEntry)
		if s.totalCountLoaded {
			if s.totalCountCache["polling"] > removedTotal {
				s.totalCountCache["polling"] -= removedTotal
			} else {
				s.totalCountCache["polling"] = 0
			}
		}
		s.cacheMu.Unlock()
	}

	return nil
}

// Close flushes all data and terminates background threads.
func (s *Store) Close() error {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil
	}
	s.closed = true
	s.mu.Unlock()

	close(s.stopCh)
	<-s.doneCh
	return s.Flush()
}

// Dir returns the root directory path of the Parquet log store.
func (s *Store) Dir() string {
	if s == nil {
		return ""
	}
	return s.dir
}

// ReloadDiskCache invalidates in-memory row/count/polling caches after HA file synchronization
// and triggers an asynchronous recount of disk Parquet files.
func (s *Store) ReloadDiskCache() {
	if s == nil {
		return
	}
	s.cacheMu.Lock()
	s.pollingLogCache = make(map[string]cachedPollingEntry)
	s.diskCountCache = make(map[string]cachedDiskCountEntry)
	s.fileRowsCache = make(map[string]int64)
	s.totalCountCache = make(map[string]int64)
	s.totalCountLoaded = false
	s.cacheMu.Unlock()

	go s.warmupTotalCounts()
}

// GetTotalSize returns the total size in bytes of all files stored in the parquet log directory.
func (s *Store) GetTotalSize() int64 {
	if s == nil || s.dir == "" {
		return 0
	}
	var total int64
	_ = filepath.WalkDir(s.dir, func(_ string, d os.DirEntry, err error) error {
		if err == nil && d != nil && !d.IsDir() {
			if info, err := d.Info(); err == nil {
				total += info.Size()
			}
		}
		return nil
	})
	return total
}

func extractSrc(logStr string) string {
	if logStr == "" {
		return ""
	}
	var m map[string]interface{}
	if err := json.Unmarshal([]byte(logStr), &m); err == nil {
		for _, key := range []string{"src", "Src", "host", "Host", "ip", "IP", "From", "from"} {
			if v, ok := m[key]; ok {
				return fmt.Sprintf("%v", v)
			}
		}
	}
	return ""
}
