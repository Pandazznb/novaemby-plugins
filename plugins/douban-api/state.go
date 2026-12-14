package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"time"
)

type counters struct {
	HTTPRequests         uint64 `json:"httpRequests"`
	UpstreamRequests     uint64 `json:"upstreamRequests"`
	UpstreamOK           uint64 `json:"upstreamOk"`
	UpstreamNotFound     uint64 `json:"upstreamNotFound"`
	UpstreamFailed       uint64 `json:"upstreamFailed"`
	CacheHits            uint64 `json:"cacheHits"`
	CacheMisses          uint64 `json:"cacheMisses"`
	StaleHits            uint64 `json:"staleHits"`
	MetadataCalls        uint64 `json:"metadataCalls"`
	MetadataFound        uint64 `json:"metadataFound"`
	MetadataUnmatched    uint64 `json:"metadataUnmatched"`
	MetadataUnrecognized uint64 `json:"metadataUnrecognized"`
	MetadataFailed       uint64 `json:"metadataFailed"`
	MetadataErrors       uint64 `json:"metadataErrors,omitempty"`
}

type legacyUpstreamCounters struct {
	Requests uint64 `json:"requests"`
	OK       uint64 `json:"ok"`
	Failed   uint64 `json:"failed"`
}

type recentRequest struct {
	At         int64  `json:"at"`
	Action     string `json:"action,omitempty"`
	Detail     string `json:"detail,omitempty"`
	Source     string `json:"source,omitempty"`
	Method     string `json:"method"`
	Path       string `json:"path"`
	Status     int    `json:"status"`
	DurationMS int64  `json:"durationMs"`
	Cache      string `json:"cache,omitempty"`
	Outcome    string `json:"outcome,omitempty"`
	Error      string `json:"error,omitempty"`
}

type requestLog struct {
	Action string
	Detail string
	Source string
}

type persistedState struct {
	StatsVersion   int                     `json:"statsVersion,omitempty"`
	LegacyUpstream *legacyUpstreamCounters `json:"legacyUpstream,omitempty"`
	BlockedUntil   int64                   `json:"blockedUntil"`
	BlockReason    string                  `json:"blockReason"`
	BlockCount     int                     `json:"blockCount"`
	BlockDuration  int64                   `json:"blockDurationMs"`
	BlockedAt      string                  `json:"blockedAt,omitempty"`
	Counters       counters                `json:"counters"`
	RecentRequests []recentRequest         `json:"recentRequests"`
}

const currentStatsVersion = 2

type stateStore struct {
	mu      sync.Mutex
	path    string
	data    persistedState
	timer   *time.Timer
	dirty   bool
	lastErr error
}

func openState(path string) (*stateStore, error) {
	s := &stateStore{path: path, data: persistedState{RecentRequests: []recentRequest{}}}
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, &s.data); err != nil {
		return nil, err
	}
	if s.data.RecentRequests == nil {
		s.data.RecentRequests = []recentRequest{}
	}
	if s.data.StatsVersion < currentStatsVersion {
		if s.data.Counters.UpstreamRequests > 0 || s.data.Counters.UpstreamOK > 0 || s.data.Counters.UpstreamFailed > 0 {
			s.data.LegacyUpstream = &legacyUpstreamCounters{
				Requests: s.data.Counters.UpstreamRequests,
				OK:       s.data.Counters.UpstreamOK,
				Failed:   s.data.Counters.UpstreamFailed,
			}
		}
		s.data.Counters.UpstreamRequests = 0
		s.data.Counters.UpstreamOK = 0
		s.data.Counters.UpstreamNotFound = 0
		s.data.Counters.UpstreamFailed = 0
		s.data.StatsVersion = currentStatsVersion
		s.markDirtyLocked()
	}
	return s, nil
}

func (s *stateStore) snapshot() persistedState {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.data
	out.RecentRequests = append([]recentRequest(nil), s.data.RecentRequests...)
	return out
}

func (s *stateStore) cooldown() (time.Time, string, int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.data.BlockedUntil <= time.Now().UnixMilli() {
		return time.Time{}, "", s.data.BlockCount
	}
	return time.UnixMilli(s.data.BlockedUntil), s.data.BlockReason, s.data.BlockCount
}

func (s *stateStore) block(reason string, duration time.Duration) {
	now := time.Now()
	s.mu.Lock()
	if s.data.BlockedUntil > now.UnixMilli() {
		s.data.BlockCount++
	} else {
		s.data.BlockCount = 1
	}
	s.data.BlockedUntil = now.Add(duration).UnixMilli()
	s.data.BlockReason = reason
	s.data.BlockDuration = duration.Milliseconds()
	s.data.BlockedAt = now.UTC().Format(time.RFC3339)
	s.markDirtyLocked()
	s.mu.Unlock()
}

func (s *stateStore) unblock() {
	s.mu.Lock()
	s.data.BlockedUntil = 0
	s.data.BlockReason = ""
	s.data.BlockDuration = 0
	s.data.BlockedAt = ""
	s.markDirtyLocked()
	s.mu.Unlock()
}

func (s *stateStore) recordRequest(method, path string, status int, duration time.Duration, cache, errText string, info requestLog, keepRecent bool) {
	s.mu.Lock()
	s.data.Counters.HTTPRequests++
	entry := recentRequest{
		At:         time.Now().UnixMilli(),
		Action:     info.Action,
		Detail:     info.Detail,
		Source:     info.Source,
		Method:     method,
		Path:       path,
		Status:     status,
		DurationMS: duration.Milliseconds(),
		Cache:      cache,
		Error:      errText,
	}
	if keepRecent {
		s.appendRecentLocked(entry)
	}
	s.markDirtyLocked()
	s.mu.Unlock()
}

func (s *stateStore) recordMetadata(detail string, outcome metadataOutcome, status int, duration time.Duration, errText string) {
	s.mu.Lock()
	switch outcome {
	case metadataFound:
		s.data.Counters.MetadataFound++
	case metadataUnmatched:
		s.data.Counters.MetadataUnmatched++
	case metadataUnrecognized:
		s.data.Counters.MetadataUnrecognized++
	case metadataFailed:
		s.data.Counters.MetadataFailed++
		s.data.Counters.MetadataErrors++
	}
	s.appendRecentLocked(recentRequest{
		At:         time.Now().UnixMilli(),
		Action:     "元数据补全",
		Detail:     detail,
		Source:     "Nova 刮削",
		Method:     "META",
		Path:       "metadata",
		Status:     status,
		DurationMS: duration.Milliseconds(),
		Outcome:    string(outcome),
		Error:      errText,
	})
	s.markDirtyLocked()
	s.mu.Unlock()
}

func (s *stateStore) appendRecentLocked(entry recentRequest) {
	s.data.RecentRequests = append(s.data.RecentRequests, entry)
	if len(s.data.RecentRequests) > 30 {
		s.data.RecentRequests = append([]recentRequest(nil), s.data.RecentRequests[len(s.data.RecentRequests)-30:]...)
	}
}

func (s *stateStore) addCounter(update func(*counters)) {
	s.mu.Lock()
	update(&s.data.Counters)
	s.markDirtyLocked()
	s.mu.Unlock()
}

func (s *stateStore) markDirtyLocked() {
	s.dirty = true
	if s.timer == nil {
		s.timer = time.AfterFunc(time.Second, func() {
			_ = s.flush()
		})
	}
}

func (s *stateStore) flush() error {
	s.mu.Lock()
	if !s.dirty {
		s.mu.Unlock()
		return s.lastErr
	}
	if s.timer != nil {
		s.timer.Stop()
		s.timer = nil
	}
	b, err := json.Marshal(s.data)
	if err == nil {
		err = writeFileAtomic(s.path, b, 0o644)
	}
	s.dirty = false
	s.lastErr = err
	s.mu.Unlock()
	return err
}

func (s *stateStore) close() error {
	s.mu.Lock()
	if s.timer != nil {
		s.timer.Stop()
		s.timer = nil
	}
	s.mu.Unlock()
	return s.flush()
}

func writeFileAtomic(path string, body []byte, mode os.FileMode) error {
	dir := filepath.Dir(path)
	f, err := os.CreateTemp(dir, "."+filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	temp := f.Name()
	defer os.Remove(temp)
	if _, err := f.Write(body); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Chmod(mode); err != nil {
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
	return os.Rename(temp, path)
}
