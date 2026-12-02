package bbolt

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/twsnmp/twsnmpneo/backend/internal/datastore"
	"go.etcd.io/bbolt"
)

// GetWAFConf retrieves the WAF configuration from the in-memory cache.
func (s *Store) GetWAFConf(_ context.Context) (*datastore.WAFConfEnt, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if s.closed || s.db == nil {
		return nil, datastore.ErrDBNotOpen
	}

	s.confMu.RLock()
	defer s.confMu.RUnlock()

	c := s.wafConf
	if c.Mode == "" {
		c = datastore.DefaultWAFConf()
	} else {
		c.TrustedProxies = append([]string{}, c.TrustedProxies...)
		c.AllowedIPs = append([]string{}, c.AllowedIPs...)
		c.ExcludedPaths = append([]string{}, c.ExcludedPaths...)
		c.DisabledRuleIDs = append([]int{}, c.DisabledRuleIDs...)
	}
	return &c, nil
}

// SaveWAFConf validates, persists to the config bucket, and updates the in-memory cache.
func (s *Store) SaveWAFConf(_ context.Context, conf *datastore.WAFConfEnt) error {
	if conf == nil {
		return datastore.ErrInvalidParams
	}
	normalized := *conf
	if err := datastore.NormalizeWAFConf(&normalized); err != nil {
		return err
	}

	data, err := json.Marshal(&normalized)
	if err != nil {
		return fmt.Errorf("marshal waf config: %w", err)
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	if s.closed || s.db == nil {
		return datastore.ErrDBNotOpen
	}

	if err := s.db.Update(func(tx *bbolt.Tx) error {
		b := tx.Bucket(bucketConfig)
		if b == nil {
			var err error
			b, err = tx.CreateBucketIfNotExists(bucketConfig)
			if err != nil {
				return err
			}
		}
		return b.Put(keyWAFConf, data)
	}); err != nil {
		return err
	}

	s.confMu.Lock()
	s.wafConf = normalized
	s.confMu.Unlock()
	*conf = normalized
	return nil
}
