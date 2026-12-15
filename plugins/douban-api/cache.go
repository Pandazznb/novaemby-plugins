package main

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const (
	cacheFileVersion       = 2
	cacheIdleFlushDelay    = 20 * time.Second
	cacheMaxFlushDelay     = 2 * time.Minute
	cacheMinimumFlushDelay = 100 * time.Millisecond
)

type cacheEntry struct {
	CreatedAt   int64
	ExpiresAt   int64
	StaleUntil  int64
	Body        string
	ContentType string
	SubjectType string

	bodyGzip []byte
}

type cacheFile struct {
	Version int                   `json:"version"`
	Entries map[string]cacheEntry `json:"entries"`
}

type cacheStore struct {
	mu      sync.Mutex
	path    string
	entries map[string]cacheEntry
	timer   *time.Timer
	dirty   bool
	dirtyAt time.Time
	lastErr error

	idleDelay time.Duration
}

func openCache(path string) (*cacheStore, error) {
	c := &cacheStore{
		path:      path,
		entries:   map[string]cacheEntry{},
		idleDelay: cacheIdleFlushDelay,
	}
	c.removeStaleTempFiles()
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var data cacheFile
	if err := json.NewDecoder(bufio.NewReaderSize(f, 64<<10)).Decode(&data); err != nil {
		return nil, err
	}
	if data.Entries != nil {
		c.entries = data.Entries
	}
	pruned := c.pruneLocked(time.Now())
	if pruned || data.Version < cacheFileVersion {
		if err := c.saveLocked(); err != nil {
			return nil, err
		}
	}
	return c, nil
}

func (c *cacheStore) get(key string) (cacheEntry, bool) {
	c.mu.Lock()
	entry, ok := c.entries[key]
	if !ok || entry.StaleUntil <= time.Now().UnixMilli() {
		c.mu.Unlock()
		return cacheEntry{}, false
	}
	c.mu.Unlock()

	if len(entry.bodyGzip) > 0 {
		body, err := decompressCacheBody(entry.bodyGzip)
		if err != nil {
			return cacheEntry{}, false
		}
		entry.Body = body
		entry.bodyGzip = nil
	}
	return entry, true
}

func (c *cacheStore) fresh(entry cacheEntry, now time.Time) bool {
	return entry.ExpiresAt > now.UnixMilli()
}

func (c *cacheStore) set(key string, value cacheEntry, ttl time.Duration) error {
	bodyGzip, err := compressCacheBody(value.Body)
	if err != nil {
		return err
	}
	now := time.Now()
	value.CreatedAt = now.UnixMilli()
	value.ExpiresAt = now.Add(ttl).UnixMilli()
	value.StaleUntil = now.Add(staleTTL).UnixMilli()
	value.Body = ""
	value.bodyGzip = bodyGzip
	c.mu.Lock()
	c.entries[key] = value
	c.markDirtyLocked()
	c.mu.Unlock()
	return nil
}

func (c *cacheStore) size() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.entries)
}

func (c *cacheStore) clear() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.timer != nil {
		c.timer.Stop()
		c.timer = nil
	}
	c.entries = map[string]cacheEntry{}
	err := c.saveLocked()
	c.dirty = err != nil
	c.dirtyAt = time.Time{}
	c.lastErr = err
	return err
}

func (c *cacheStore) flush() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.dirty {
		return c.lastErr
	}
	return c.flushLocked()
}

func (c *cacheStore) flushLocked() error {
	if c.timer != nil {
		c.timer.Stop()
		c.timer = nil
	}
	err := c.saveLocked()
	c.lastErr = err
	if err == nil {
		c.dirty = false
		c.dirtyAt = time.Time{}
	}
	return err
}

func (c *cacheStore) pruneLocked(now time.Time) bool {
	cutoff := now.UnixMilli()
	pruned := false
	for key, entry := range c.entries {
		if entry.StaleUntil <= cutoff {
			delete(c.entries, key)
			pruned = true
		}
	}
	return pruned
}

func (c *cacheStore) saveLocked() error {
	dir := filepath.Dir(c.path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, "."+filepath.Base(c.path)+".*.tmp")
	if err != nil {
		return err
	}
	temp := f.Name()
	defer os.Remove(temp)

	writer := bufio.NewWriterSize(f, 64<<10)
	if err := json.NewEncoder(writer).Encode(cacheFile{Version: cacheFileVersion, Entries: c.entries}); err != nil {
		_ = f.Close()
		return err
	}
	if err := writer.Flush(); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Chmod(0o644); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(temp, c.path)
}

func (c *cacheStore) markDirtyLocked() {
	now := time.Now()
	c.dirty = true
	if c.dirtyAt.IsZero() {
		c.dirtyAt = now
	}
	delay := c.idleDelay
	if delay <= 0 {
		delay = cacheIdleFlushDelay
	}
	remaining := cacheMaxFlushDelay - now.Sub(c.dirtyAt)
	if remaining < delay {
		delay = remaining
	}
	if delay < cacheMinimumFlushDelay {
		delay = cacheMinimumFlushDelay
	}
	if c.timer == nil {
		c.timer = time.AfterFunc(delay, c.flushTimer)
		return
	}
	c.timer.Reset(delay)
}

func (c *cacheStore) flushTimer() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.timer = nil
	if !c.dirty {
		return
	}
	c.lastErr = c.saveLocked()
	if c.lastErr == nil {
		c.dirty = false
		c.dirtyAt = time.Time{}
		return
	}
	c.timer = time.AfterFunc(cacheIdleFlushDelay, c.flushTimer)
}

func compressCacheBody(body string) ([]byte, error) {
	if body == "" {
		return nil, nil
	}
	var buffer bytes.Buffer
	writer, err := gzip.NewWriterLevel(&buffer, gzip.DefaultCompression)
	if err != nil {
		return nil, err
	}
	if _, err := io.WriteString(writer, body); err != nil {
		_ = writer.Close()
		return nil, err
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}

func decompressCacheBody(body []byte) (string, error) {
	reader, err := gzip.NewReader(bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	defer reader.Close()
	decoded, err := io.ReadAll(io.LimitReader(reader, maxUpstreamBody+1))
	if err != nil {
		return "", err
	}
	if len(decoded) > maxUpstreamBody {
		return "", fmt.Errorf("缓存正文超过 %d 字节", maxUpstreamBody)
	}
	return string(decoded), nil
}

func (entry cacheEntry) MarshalJSON() ([]byte, error) {
	bodyGzip := entry.bodyGzip
	if len(bodyGzip) == 0 && entry.Body != "" {
		var err error
		bodyGzip, err = compressCacheBody(entry.Body)
		if err != nil {
			return nil, err
		}
	}
	return json.Marshal(struct {
		CreatedAt   int64  `json:"createdAt"`
		ExpiresAt   int64  `json:"expiresAt"`
		StaleUntil  int64  `json:"staleUntil"`
		BodyGzip    []byte `json:"bodyGzip,omitempty"`
		ContentType string `json:"contentType,omitempty"`
		SubjectType string `json:"subjectType,omitempty"`
	}{
		CreatedAt:   entry.CreatedAt,
		ExpiresAt:   entry.ExpiresAt,
		StaleUntil:  entry.StaleUntil,
		BodyGzip:    bodyGzip,
		ContentType: entry.ContentType,
		SubjectType: entry.SubjectType,
	})
}

func (entry *cacheEntry) UnmarshalJSON(data []byte) error {
	var wire struct {
		CreatedAt   int64  `json:"createdAt"`
		ExpiresAt   int64  `json:"expiresAt"`
		StaleUntil  int64  `json:"staleUntil"`
		Body        string `json:"body"`
		BodyGzip    []byte `json:"bodyGzip"`
		ContentType string `json:"contentType"`
		SubjectType string `json:"subjectType"`
	}
	if err := json.Unmarshal(data, &wire); err != nil {
		return err
	}
	*entry = cacheEntry{
		CreatedAt:   wire.CreatedAt,
		ExpiresAt:   wire.ExpiresAt,
		StaleUntil:  wire.StaleUntil,
		ContentType: wire.ContentType,
		SubjectType: wire.SubjectType,
	}
	if len(wire.BodyGzip) > 0 {
		entry.bodyGzip = wire.BodyGzip
		return nil
	}
	bodyGzip, err := compressCacheBody(wire.Body)
	if err != nil {
		return err
	}
	entry.bodyGzip = bodyGzip
	return nil
}

func (c *cacheStore) removeStaleTempFiles() {
	matches, err := filepath.Glob(filepath.Join(filepath.Dir(c.path), "."+filepath.Base(c.path)+".*.tmp"))
	if err != nil {
		return
	}
	for _, match := range matches {
		_ = os.Remove(match)
	}
}
