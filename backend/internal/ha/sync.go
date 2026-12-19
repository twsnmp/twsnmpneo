package ha

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/twsnmp/twsnmpneo/backend/internal/datastore"
	"github.com/twsnmp/twsnmpneo/backend/internal/mib"
	"go.etcd.io/bbolt"
)

// FileManifestItem describes a single replicable asset or Parquet log file.
type FileManifestItem struct {
	Category string `json:"category"` // "images", "extmibs", "geoip", "logs"
	Path     string `json:"path"`     // slash-normalized relative path inside category
	Size     int64  `json:"size"`
	ModTime  int64  `json:"mod_time"` // UnixNano
}

// ManifestResponse lists replicable files currently available on the Active node.
type ManifestResponse struct {
	Epoch          uint64             `json:"epoch"`
	IncludeParquet bool               `json:"include_parquet"`
	Files          []FileManifestItem `json:"files"`
}

func validateCategoryAndRelPath(category, relPath string) (string, error) {
	if relPath == "" {
		return "", fmt.Errorf("empty relative path")
	}
	// Reject backslashes, traversal, absolute paths, and hidden temp files
	if strings.Contains(relPath, "\\") || strings.HasPrefix(relPath, "/") {
		return "", fmt.Errorf("invalid path separator in %q", relPath)
	}
	cleaned := filepath.ToSlash(filepath.Clean(filepath.FromSlash(relPath)))
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") || strings.Contains(cleaned, "/../") {
		return "", fmt.Errorf("path traversal rejected: %q", relPath)
	}
	base := filepath.Base(cleaned)
	if strings.HasSuffix(base, ".tmp") || strings.HasPrefix(base, ".") {
		return "", fmt.Errorf("temporary or hidden file rejected: %q", relPath)
	}

	switch category {
	case "geoip":
		if cleaned != "geoip.mmdb" {
			return "", fmt.Errorf("invalid geoip filename: %q", relPath)
		}
	case "images", "extmibs":
		if strings.Contains(cleaned, "/") {
			return "", fmt.Errorf("nested path not allowed in %s: %q", category, relPath)
		}
	case "logs":
		parts := strings.Split(cleaned, "/")
		if len(parts) != 2 || !strings.HasSuffix(parts[1], ".parquet") {
			return "", fmt.Errorf("invalid parquet log path: %q", relPath)
		}
	default:
		return "", fmt.Errorf("unsupported sync category: %q", category)
	}

	return cleaned, nil
}

func resolveCategoryTargetPath(dataDir, logDir, category, relPath string) (string, error) {
	cleaned, err := validateCategoryAndRelPath(category, relPath)
	if err != nil {
		return "", err
	}

	var baseDir string
	switch category {
	case "geoip":
		baseDir = dataDir
	case "images":
		baseDir = filepath.Join(dataDir, "images")
	case "extmibs":
		baseDir = filepath.Join(dataDir, "extmibs")
	case "logs":
		if logDir != "" {
			baseDir = logDir
		} else {
			baseDir = filepath.Join(dataDir, "logs")
		}
	default:
		return "", fmt.Errorf("unsupported category: %s", category)
	}

	absBase, err := filepath.Abs(baseDir)
	if err != nil {
		return "", err
	}
	target := filepath.Join(absBase, filepath.FromSlash(cleaned))
	if !strings.HasPrefix(target, absBase+string(filepath.Separator)) {
		return "", fmt.Errorf("resolved path escapes base directory")
	}
	return target, nil
}

// BuildManifest scans replicable assets and (optionally) Parquet logs on Active.
func (m *Manager) BuildManifest(includeParquet, flushFirst bool) (*ManifestResponse, error) {
	if flushFirst && includeParquet && m.logStore != nil {
		_ = m.logStore.Flush()
	}

	var items []FileManifestItem

	// 1. geoip.mmdb
	geoPath := filepath.Join(m.dataDir, "geoip.mmdb")
	if st, err := os.Lstat(geoPath); err == nil && st.Mode().IsRegular() {
		items = append(items, FileManifestItem{
			Category: "geoip",
			Path:     "geoip.mmdb",
			Size:     st.Size(),
			ModTime:  st.ModTime().UnixNano(),
		})
	}

	// 2. images/ and extmibs/
	for _, cat := range []string{"images", "extmibs"} {
		dir := filepath.Join(m.dataDir, cat)
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() || (e.Type()&os.ModeSymlink) != 0 {
				continue
			}
			name := e.Name()
			if strings.HasPrefix(name, ".") || strings.HasSuffix(name, ".tmp") {
				continue
			}
			info, err := e.Info()
			if err != nil || !info.Mode().IsRegular() {
				continue
			}
			items = append(items, FileManifestItem{
				Category: cat,
				Path:     name,
				Size:     info.Size(),
				ModTime:  info.ModTime().UnixNano(),
			})
		}
	}

	// 3. logs/<type>/*.parquet
	if includeParquet {
		logRoot := filepath.Join(m.dataDir, "logs")
		if m.logStore != nil && m.logStore.Dir() != "" {
			logRoot = m.logStore.Dir()
		}
		typeDirs, err := os.ReadDir(logRoot)
		if err == nil {
			for _, td := range typeDirs {
				if !td.IsDir() || strings.HasPrefix(td.Name(), ".") {
					continue
				}
				subDir := filepath.Join(logRoot, td.Name())
				files, err := os.ReadDir(subDir)
				if err != nil {
					continue
				}
				for _, f := range files {
					if f.IsDir() || (f.Type()&os.ModeSymlink) != 0 {
						continue
					}
					fname := f.Name()
					if !strings.HasSuffix(fname, ".parquet") || strings.HasPrefix(fname, ".") {
						continue
					}
					info, err := f.Info()
					if err != nil || !info.Mode().IsRegular() {
						continue
					}
					items = append(items, FileManifestItem{
						Category: "logs",
						Path:     td.Name() + "/" + fname,
						Size:     info.Size(),
						ModTime:  info.ModTime().UnixNano(),
					})
				}
			}
		}
	}

	sort.Slice(items, func(i, j int) bool {
		if items[i].Category != items[j].Category {
			return items[i].Category < items[j].Category
		}
		return items[i].Path < items[j].Path
	})

	return &ManifestResponse{
		Epoch:          m.GetEpoch(),
		IncludeParquet: includeParquet,
		Files:          items,
	}, nil
}

// WriteSnapshotStream creates a transaction-safe bbolt snapshot and writes it gzip-compressed to w.
func (m *Manager) WriteSnapshotStream(ctx context.Context, w io.Writer) error {
	if m.store == nil {
		return fmt.Errorf("datastore not available")
	}
	tmpSnap := filepath.Join(m.dataDir, fmt.Sprintf(".ha_export_%d.db.tmp", os.Getpid()))
	defer os.Remove(tmpSnap)

	if _, err := m.store.BackupDB(ctx, tmpSnap, false); err != nil {
		return fmt.Errorf("create bbolt snapshot: %w", err)
	}

	f, err := os.Open(tmpSnap)
	if err != nil {
		return fmt.Errorf("open snapshot file: %w", err)
	}
	defer f.Close()

	gz := gzip.NewWriter(w)
	defer gz.Close()

	if _, err := io.Copy(gz, f); err != nil {
		return fmt.Errorf("stream gzip snapshot: %w", err)
	}
	return gz.Close()
}

// OpenSyncFile opens a validated replicable file on Active for streaming to Standby.
func (m *Manager) OpenSyncFile(category, relPath string) (*os.File, os.FileInfo, error) {
	logRoot := ""
	if m.logStore != nil {
		logRoot = m.logStore.Dir()
	}
	target, err := resolveCategoryTargetPath(m.dataDir, logRoot, category, relPath)
	if err != nil {
		return nil, nil, err
	}
	st, err := os.Lstat(target)
	if err != nil {
		return nil, nil, err
	}
	if !st.Mode().IsRegular() {
		return nil, nil, fmt.Errorf("not a regular file")
	}
	f, err := os.Open(target)
	if err != nil {
		return nil, nil, err
	}
	return f, st, nil
}

// SyncOnce pulls the latest bbolt snapshot and incremental file diffs from the Active peer.
func (m *Manager) SyncOnce(ctx context.Context, flushPeer bool) error {
	m.syncMu.Lock()
	defer m.syncMu.Unlock()

	cfg := m.GetConfig()
	if !cfg.Enable || cfg.PeerURL == "" || cfg.Secret == "" {
		return fmt.Errorf("HA peer is not configured")
	}

	// 1. Pull transaction-safe bbolt snapshot
	if m.store != nil {
		if err := m.pullAndApplySnapshot(ctx, cfg); err != nil {
			m.recordSyncError(err)
			return err
		}
	}

	// 2. Pull manifest and sync incremental files (assets + optional Parquet logs)
	if err := m.pullAndApplyFiles(ctx, cfg, flushPeer); err != nil {
		m.recordSyncError(err)
		return err
	}

	m.recordSyncSuccess()
	return nil
}

func (m *Manager) pullAndApplySnapshot(ctx context.Context, cfg Config) error {
	snapURL, err := buildPeerURL(cfg.PeerURL, "/api/ha/peer/snapshot", nil)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, snapURL, nil)
	if err != nil {
		return fmt.Errorf("build snapshot request: %w", err)
	}
	if err := SignRequest(req, nil, cfg.Secret); err != nil {
		return err
	}

	resp, err := m.httpClient(cfg.InsecureSkipVerify, true).Do(req)
	if err != nil {
		return fmt.Errorf("fetch snapshot: %w", err)
	}
	defer drainAndClose(resp.Body)

	if resp.StatusCode != http.StatusOK {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("peer snapshot returned HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(msg)))
	}

	tmpPath := filepath.Join(m.dataDir, ".ha_incoming_snapshot.db.tmp")
	_ = os.Remove(tmpPath)
	defer os.Remove(tmpPath)

	var reader io.Reader = resp.Body
	if strings.EqualFold(resp.Header.Get("Content-Encoding"), "gzip") {
		gz, err := gzip.NewReader(resp.Body)
		if err != nil {
			return fmt.Errorf("decompress snapshot: %w", err)
		}
		defer gz.Close()
		reader = gz
	}

	out, err := os.OpenFile(tmpPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
	if err != nil {
		return fmt.Errorf("create temp snapshot: %w", err)
	}
	n, copyErr := io.Copy(out, reader)
	closeErr := out.Close()
	if copyErr != nil {
		return fmt.Errorf("write temp snapshot: %w", copyErr)
	}
	if closeErr != nil {
		return fmt.Errorf("close temp snapshot: %w", closeErr)
	}
	if n == 0 {
		return fmt.Errorf("received empty snapshot")
	}

	// Sanity-check that the downloaded file is a valid bbolt database before replacing local DB
	testDB, err := bbolt.Open(tmpPath, 0600, &bbolt.Options{ReadOnly: true})
	if err != nil {
		return fmt.Errorf("validate downloaded bbolt snapshot: %w", err)
	}
	_ = testDB.Close()

	if err := m.store.SyncRestoreDB(tmpPath); err != nil {
		return fmt.Errorf("apply synced snapshot: %w", err)
	}
	return nil
}

func (m *Manager) pullAndApplyFiles(ctx context.Context, cfg Config, flushPeer bool) error {
	q := url.Values{}
	if cfg.SyncParquet {
		q.Set("parquet", "1")
	} else {
		q.Set("parquet", "0")
	}
	if flushPeer {
		q.Set("flush", "1")
	}
	manifestURL, err := buildPeerURL(cfg.PeerURL, "/api/ha/peer/manifest", q)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, manifestURL, nil)
	if err != nil {
		return fmt.Errorf("build manifest request: %w", err)
	}
	if err := SignRequest(req, nil, cfg.Secret); err != nil {
		return err
	}

	resp, err := m.httpClient(cfg.InsecureSkipVerify, false).Do(req)
	if err != nil {
		return fmt.Errorf("fetch manifest: %w", err)
	}
	defer drainAndClose(resp.Body)

	if resp.StatusCode != http.StatusOK {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("peer manifest returned HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(msg)))
	}

	var manifest ManifestResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, 32*1024*1024)).Decode(&manifest); err != nil {
		return fmt.Errorf("decode manifest: %w", err)
	}

	if manifest.Epoch > 0 {
		m.adoptEpochIfHigher(manifest.Epoch)
	}

	logRoot := filepath.Join(m.dataDir, "logs")
	if m.logStore != nil && m.logStore.Dir() != "" {
		logRoot = m.logStore.Dir()
	}

	var (
		logsChanged  bool
		mibsChanged  bool
		geoIPChanged bool
	)

	remoteParquetSet := make(map[string]bool)

	for _, item := range manifest.Files {
		targetPath, err := resolveCategoryTargetPath(m.dataDir, logRoot, item.Category, item.Path)
		if err != nil {
			continue
		}
		if item.Category == "logs" {
			remoteParquetSet[item.Path] = true
		}

		needDownload := true
		if st, err := os.Stat(targetPath); err == nil && st.Mode().IsRegular() {
			if item.Category == "logs" {
				// Parquet files are immutable once written; matching size means identical chunk
				if st.Size() == item.Size {
					needDownload = false
				}
			} else {
				if st.Size() == item.Size && st.ModTime().UnixNano() == item.ModTime {
					needDownload = false
				}
			}
		}

		if !needDownload {
			continue
		}

		if err := m.downloadSyncFile(ctx, cfg, item, targetPath); err != nil {
			return err
		}
		switch item.Category {
		case "logs":
			logsChanged = true
		case "extmibs":
			mibsChanged = true
		case "geoip":
			geoIPChanged = true
		}
	}

	// Prune rotated/compacted Parquet files on Standby so Standby disk matches Active
	if cfg.SyncParquet && manifest.IncludeParquet {
		if typeDirs, err := os.ReadDir(logRoot); err == nil {
			for _, td := range typeDirs {
				if !td.IsDir() || strings.HasPrefix(td.Name(), ".") {
					continue
				}
				subDir := filepath.Join(logRoot, td.Name())
				files, err := os.ReadDir(subDir)
				if err != nil {
					continue
				}
				for _, f := range files {
					if f.IsDir() || !strings.HasSuffix(f.Name(), ".parquet") {
						continue
					}
					rel := td.Name() + "/" + f.Name()
					if !remoteParquetSet[rel] {
						if err := os.Remove(filepath.Join(subDir, f.Name())); err == nil {
							logsChanged = true
						}
					}
				}
			}
		}
	}

	if logsChanged && m.logStore != nil {
		m.logStore.ReloadDiskCache()
	}
	if mibsChanged {
		_ = mib.Init(m.dataDir)
	}
	if geoIPChanged {
		_ = datastore.InitGeoIP(m.dataDir)
	}

	return nil
}

func (m *Manager) downloadSyncFile(ctx context.Context, cfg Config, item FileManifestItem, targetPath string) error {
	q := url.Values{}
	q.Set("category", item.Category)
	q.Set("path", item.Path)
	fileURL, err := buildPeerURL(cfg.PeerURL, "/api/ha/peer/file", q)
	if err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fileURL, nil)
	if err != nil {
		return err
	}
	if err := SignRequest(req, nil, cfg.Secret); err != nil {
		return err
	}

	resp, err := m.httpClient(cfg.InsecureSkipVerify, true).Do(req)
	if err != nil {
		return fmt.Errorf("download %s/%s: %w", item.Category, item.Path, err)
	}
	defer drainAndClose(resp.Body)

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download %s/%s returned HTTP %d", item.Category, item.Path, resp.StatusCode)
	}

	if err := os.MkdirAll(filepath.Dir(targetPath), 0755); err != nil {
		return err
	}

	tmpPath := targetPath + ".ha_dl.tmp"
	_ = os.Remove(tmpPath)
	out, err := os.OpenFile(tmpPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0644)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(out, resp.Body)
	closeErr := out.Close()
	if copyErr != nil {
		_ = os.Remove(tmpPath)
		return copyErr
	}
	if closeErr != nil {
		_ = os.Remove(tmpPath)
		return closeErr
	}

	if item.ModTime > 0 {
		mt := unixNanoToTime(item.ModTime)
		_ = os.Chtimes(tmpPath, mt, mt)
	}

	if err := os.Rename(tmpPath, targetPath); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	return nil
}
