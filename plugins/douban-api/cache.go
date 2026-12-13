package main

import (
	"encoding/json"
	"errors"
	"os"
	"sync"
	"time"
)

type cacheEntry struct {
	CreatedAt   int64  `json:"createdAt"`
	ExpiresAt   int64  `json:"expiresAt"`
	StaleUntil  int64  `json:"staleUntil"`
	Body        string `json:"body"`
	ContentType string `json:"contentType,omitempty"`
	SubjectType string `json:"subjectType,omitempty"`
}

type cacheFile struct {
	Version int                   `json:"version"`
	Entries map[string]cacheEntry `json:"entries"`
}

type cacheStore struct {
	mu      sync.Mutex
	path    string
	entries map[string]cacheEntry
	lastErr error
}

func openCache(path string) (*cacheStore, error) {
	c := &cacheStore{path: path, entries: map[string]cacheEntry{}}
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return nil, err
	}
	var data cacheFile
	if err := json.Unmarshal(b, &data); err != nil {
		return nil, err
	}
	if data.Entries != nil {
		c.entries = data.Entries
	}
	c.pruneLocked(time.Now())
	return c, nil
}

func (c *cacheStore) get(key string) (cacheEntry, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.entries[key]
	if !ok || entry.StaleUntil <= time.Now().UnixMilli() {
		return cacheEntry{}, false
	}
	return entry, true
}

func (c *cacheStore) fresh(entry cacheEntry, now time.Time) bool {
	return entry.ExpiresAt > now.UnixMilli()
}

func (c *cacheStore) set(key string, value cacheEntry, ttl time.Duration) error {
	now := time.Now()
	value.CreatedAt = now.UnixMilli()
	value.ExpiresAt = now.Add(ttl).UnixMilli()
	value.StaleUntil = now.Add(staleTTL).UnixMilli()
	c.mu.Lock()
	c.entries[key] = value
	err := c.saveLocked()
	c.lastErr = err
	c.mu.Unlock()
	return err
}

func (c *cacheStore) size() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.entries)
}

func (c *cacheStore) clear() error {
	c.mu.Lock()
	c.entries = map[string]cacheEntry{}
	err := c.saveLocked()
	c.lastErr = err
	c.mu.Unlock()
	return err
}

func (c *cacheStore) flush() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.lastErr
}

func (c *cacheStore) pruneLocked(now time.Time) {
	cutoff := now.UnixMilli()
	for key, entry := range c.entries {
		if entry.StaleUntil <= cutoff {
			delete(c.entries, key)
		}
	}
}

func (c *cacheStore) saveLocked() error {
	b, err := json.Marshal(cacheFile{Version: 1, Entries: c.entries})
	if err != nil {
		return err
	}
	return writeFileAtomic(c.path, b, 0o644)
}
