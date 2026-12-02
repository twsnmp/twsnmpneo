package waf

import (
	"errors"
	"io/fs"
)

// combinedFS merges multiple fs.FS instances in priority order for Coraza's WithRootFS.
type combinedFS struct {
	systems []fs.FS
}

func newCombinedFS(systems ...fs.FS) fs.FS {
	return &combinedFS{systems: systems}
}

func (c *combinedFS) Open(name string) (fs.File, error) {
	var lastErr error
	for _, s := range c.systems {
		f, err := s.Open(name)
		if err == nil {
			return f, nil
		}
		lastErr = err
	}
	if lastErr != nil {
		return nil, lastErr
	}
	return nil, fs.ErrNotExist
}

func (c *combinedFS) Stat(name string) (fs.FileInfo, error) {
	var lastErr error
	for _, s := range c.systems {
		if info, err := fs.Stat(s, name); err == nil {
			return info, nil
		} else {
			lastErr = err
		}
	}
	if lastErr != nil {
		return nil, lastErr
	}
	return nil, fs.ErrNotExist
}

func (c *combinedFS) ReadDir(name string) ([]fs.DirEntry, error) {
	seen := make(map[string]struct{})
	var merged []fs.DirEntry
	foundAny := false
	var lastErr error
	for _, s := range c.systems {
		entries, err := fs.ReadDir(s, name)
		if err != nil {
			if !errors.Is(err, fs.ErrNotExist) {
				lastErr = err
			}
			continue
		}
		foundAny = true
		for _, e := range entries {
			if _, ok := seen[e.Name()]; !ok {
				seen[e.Name()] = struct{}{}
				merged = append(merged, e)
			}
		}
	}
	if foundAny {
		return merged, nil
	}
	if lastErr != nil {
		return nil, lastErr
	}
	return nil, fs.ErrNotExist
}
