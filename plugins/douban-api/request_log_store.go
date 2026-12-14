package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

const (
	recentRequestLimit = 50
	requestLogCapacity = 5000
	defaultLogPageSize = 100
	maxLogPageSize     = 200
)

type requestLogFilter struct {
	Query  string
	Source string
	Status string
	Offset int
	Limit  int
}

type requestLogPage struct {
	Items       []recentRequest `json:"items"`
	Total       int             `json:"total"`
	Offset      int             `json:"offset"`
	Limit       int             `json:"limit"`
	Capacity    int             `json:"capacity"`
	WriteFailed bool            `json:"writeFailed,omitempty"`
}

type requestLogStore struct {
	mu       sync.RWMutex
	path     string
	capacity int
	entries  []recentRequest
}

func openRequestLog(path string, capacity int) (*requestLogStore, error) {
	store := &requestLogStore{
		path:     path,
		capacity: max(1, capacity),
		entries:  []recentRequest{},
	}
	if err := store.reload(); err != nil {
		return nil, err
	}
	return store, nil
}

func (s *requestLogStore) reload() error {
	f, err := os.Open(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer f.Close()

	entries := make([]recentRequest, 0, s.capacity)
	corrupt := false
	scan := bufio.NewScanner(f)
	scan.Buffer(make([]byte, 64<<10), 1<<20)
	for scan.Scan() {
		line := strings.TrimSpace(scan.Text())
		if line == "" {
			continue
		}
		var entry recentRequest
		if err := json.Unmarshal([]byte(line), &entry); err != nil || entry.At <= 0 {
			corrupt = true
			continue
		}
		entries = append(entries, entry)
		if len(entries) >= s.capacity*2 {
			entries = append([]recentRequest(nil), entries[len(entries)-s.capacity:]...)
		}
	}
	if err := scan.Err(); err != nil {
		return err
	}
	if len(entries) > s.capacity {
		entries = append([]recentRequest(nil), entries[len(entries)-s.capacity:]...)
	}
	persist := false
	if corrupt && s.capacity > 2 {
		entries = compactRequestLogCapacity(entries)
		persist = true
	}
	s.mu.Lock()
	s.entries = entries
	s.mu.Unlock()
	if persist {
		return s.rewrite(entries)
	}
	return nil
}

func (s *requestLogStore) append(entry recentRequest) error {
	line, err := json.Marshal(entry)
	if err != nil {
		return err
	}
	line = append(line, '\n')
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(s.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	if _, err = f.Write(line); err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	s.entries = append(s.entries, entry)
	if len(s.entries) <= s.capacity {
		return nil
	}
	s.entries = compactRequestLogCapacity(s.entries)
	return s.rewriteLocked()
}

func compactRequestLogCapacity(entries []recentRequest) []recentRequest {
	keep := max(2, (len(entries)+2)/3)
	keep = min(keep, len(entries))
	return append([]recentRequest(nil), entries[len(entries)-keep:]...)
}

func (s *requestLogStore) rewrite(entries []recentRequest) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.rewriteLockedWith(entries)
}

func (s *requestLogStore) rewriteLocked() error {
	return s.rewriteLockedWith(s.entries)
}

func (s *requestLogStore) rewriteLockedWith(entries []recentRequest) error {
	var builder strings.Builder
	builder.Grow(len(entries) * 220)
	for _, entry := range entries {
		line, err := json.Marshal(entry)
		if err != nil {
			return err
		}
		builder.Write(line)
		builder.WriteByte('\n')
	}
	return writeFileAtomic(s.path, []byte(builder.String()), 0o644)
}

func (s *requestLogStore) after(at int64) []recentRequest {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var out []recentRequest
	for _, entry := range s.entries {
		if entry.At >= at {
			out = append(out, entry)
		}
	}
	return out
}

func requestLogKey(entry recentRequest) string {
	return fmt.Sprintf("%d|%s|%s|%d|%d", entry.At, entry.Method, entry.Path, entry.Status, entry.DurationMS)
}

func (s *requestLogStore) query(filter requestLogFilter) (requestLogPage, error) {
	s.mu.RLock()
	entries := append([]recentRequest(nil), s.entries...)
	capacity := s.capacity
	s.mu.RUnlock()
	items, total := filterRequests(entries, filter)
	return requestLogPage{
		Items:    items,
		Total:    total,
		Offset:   filter.Offset,
		Limit:    filter.Limit,
		Capacity: capacity,
	}, nil
}

func filterRequests(entries []recentRequest, filter requestLogFilter) ([]recentRequest, int) {
	query := strings.ToLower(strings.TrimSpace(filter.Query))
	source := strings.TrimSpace(filter.Source)
	status := strings.ToLower(strings.TrimSpace(filter.Status))
	matches := make([]recentRequest, 0)
	for index := len(entries) - 1; index >= 0; index-- {
		entry := entries[index]
		if source != "" && entry.Source != source {
			continue
		}
		if status != "" && !matchesStatus(entry, status) {
			continue
		}
		if query != "" && !strings.Contains(strings.ToLower(entry.Action+" "+entry.Detail+" "+entry.Path+" "+entry.Error), query) {
			continue
		}
		matches = append(matches, entry)
	}
	total := len(matches)
	start := min(filter.Offset, total)
	end := min(start+filter.Limit, total)
	return append([]recentRequest{}, matches[start:end]...), total
}

func matchesStatus(entry recentRequest, status string) bool {
	code := fmt.Sprint(entry.Status)
	switch status {
	case code, entry.Outcome, entry.Cache:
		return true
	case "ok":
		return entry.Status >= 200 && entry.Status < 400
	case "error":
		return entry.Status >= 400 || entry.Outcome == string(metadataFailed)
	case "warning":
		return entry.Outcome == string(metadataUnmatched) || entry.Outcome == string(metadataUnrecognized)
	default:
		return false
	}
}

func normalizeRequestLogFilter(filter requestLogFilter) (requestLogFilter, error) {
	filter.Query = strings.TrimSpace(filter.Query)
	filter.Source = strings.TrimSpace(filter.Source)
	filter.Status = strings.TrimSpace(filter.Status)
	if filter.Limit == 0 {
		filter.Limit = defaultLogPageSize
	}
	if filter.Limit < 1 || filter.Limit > maxLogPageSize {
		return filter, newHTTPError(400, "limit 必须在 1 到 200 之间")
	}
	if filter.Offset < 0 {
		return filter, newHTTPError(400, "offset 不能小于 0")
	}
	return filter, nil
}

func (s *requestLogStore) status() (int, int, uint64) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.entries), s.capacity, 0
}

func (s *requestLogStore) loadedEntries() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.entries)
}

func (s *requestLogStore) clear() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	err := os.Remove(s.path)
	if errors.Is(err, os.ErrNotExist) {
		err = nil
	}
	if err == nil {
		s.entries = []recentRequest{}
	}
	return err
}

func (s *requestLogStore) close() error {
	return nil
}
