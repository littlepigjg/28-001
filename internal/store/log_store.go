package store

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"privacy-mask/internal/model"
)

type memoryLogStore struct {
	mu       sync.RWMutex
	logs     map[string]*model.OperationLog
	capacity int
}

func NewMemoryLogStore(capacity int) LogStore {
	if capacity <= 0 {
		capacity = 10000
	}
	return &memoryLogStore{
		logs:     make(map[string]*model.OperationLog),
		capacity: capacity,
	}
}

func (s *memoryLogStore) Save(log *model.OperationLog) error {
	if log == nil {
		return fmt.Errorf("log cannot be nil")
	}
	if log.ID == "" {
		log.ID = generateID()
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if len(s.logs) >= s.capacity {
		s.cleanupLocked(time.Now().Add(-24 * time.Hour))
		if len(s.logs) >= s.capacity {
			s.evictOldestLocked()
		}
	}

	log.Timestamp = time.Now()
	s.logs[log.ID] = log
	return nil
}

func (s *memoryLogStore) GetByID(id string) (*model.OperationLog, error) {
	if id == "" {
		return nil, fmt.Errorf("log id cannot be empty")
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	log, ok := s.logs[id]
	if !ok {
		return nil, fmt.Errorf("log not found: %s", id)
	}

	result := *log
	return &result, nil
}

func (s *memoryLogStore) List(filter model.LogFilter, page, pageSize int) ([]model.OperationLog, int64, error) {
	if page < 1 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 20
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	var filtered []model.OperationLog
	for _, log := range s.logs {
		if matchLogFilter(log, &filter) {
			filtered = append(filtered, *log)
		}
	}

	total := int64(len(filtered))

	sort.Slice(filtered, func(i, j int) bool {
		return filtered[i].Timestamp.After(filtered[j].Timestamp)
	})

	start := (page - 1) * pageSize
	if start >= len(filtered) {
		return nil, total, nil
	}

	end := start + pageSize
	if end > len(filtered) {
		end = len(filtered)
	}

	return filtered[start:end], total, nil
}

func (s *memoryLogStore) Delete(id string) error {
	if id == "" {
		return fmt.Errorf("log id cannot be empty")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.logs[id]; !ok {
		return fmt.Errorf("log not found: %s", id)
	}

	delete(s.logs, id)
	return nil
}

func (s *memoryLogStore) Cleanup(before time.Time) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	count := int64(0)
	for id, log := range s.logs {
		if log.Timestamp.Before(before) {
			delete(s.logs, id)
			count++
		}
	}
	return count, nil
}

func (s *memoryLogStore) GetStatistics(startTime, endTime time.Time) (*model.LogStatistics, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	stats := &model.LogStatistics{
		OperationBreakdown: make(map[string]int64),
	}

	for _, log := range s.logs {
		if !startTime.IsZero() && log.Timestamp.Before(startTime) {
			continue
		}
		if !endTime.IsZero() && log.Timestamp.After(endTime) {
			continue
		}

		stats.TotalCount++
		switch log.Status {
		case model.LogStatusSuccess, model.LogStatusPartial:
			stats.SuccessCount++
		case model.LogStatusFailed:
			stats.FailureCount++
		}

		stats.TotalDuration += log.Duration.Milliseconds()
		stats.TotalRecords += int64(log.RecordCount)

		if log.OperationType != "" {
			stats.OperationBreakdown[log.OperationType]++
		}
	}

	if stats.TotalCount > 0 {
		stats.AvgDuration = stats.TotalDuration / stats.TotalCount
	}

	return stats, nil
}

func (s *memoryLogStore) Export(filter model.LogFilter) ([]model.OperationLog, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var logs []model.OperationLog
	for _, log := range s.logs {
		if matchLogFilter(log, &filter) {
			logs = append(logs, *log)
		}
	}

	sort.Slice(logs, func(i, j int) bool {
		return logs[i].Timestamp.After(logs[j].Timestamp)
	})

	return logs, nil
}

func (s *memoryLogStore) Count() int64 {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return int64(len(s.logs))
}

func (s *memoryLogStore) cleanupLocked(before time.Time) {
	for id, log := range s.logs {
		if log.Timestamp.Before(before) {
			delete(s.logs, id)
		}
	}
}

func (s *memoryLogStore) evictOldestLocked() {
	var oldestID string
	var oldestTime time.Time
	first := true

	for id, log := range s.logs {
		if first || log.Timestamp.Before(oldestTime) {
			oldestID = id
			oldestTime = log.Timestamp
			first = false
		}
	}

	if oldestID != "" {
		delete(s.logs, oldestID)
	}
}

func matchLogFilter(log *model.OperationLog, filter *model.LogFilter) bool {
	if log == nil || filter == nil {
		return true
	}

	if filter.UserID != "" && log.UserID != filter.UserID {
		return false
	}

	if filter.OperationType != "" && log.OperationType != filter.OperationType {
		return false
	}

	if filter.Status != "" && log.Status != filter.Status {
		return false
	}

	if !filter.StartTime.IsZero() && log.Timestamp.Before(filter.StartTime) {
		return false
	}

	if !filter.EndTime.IsZero() && log.Timestamp.After(filter.EndTime) {
		return false
	}

	if filter.MinRecordCount > 0 && log.RecordCount < filter.MinRecordCount {
		return false
	}

	if filter.MaxRecordCount > 0 && log.RecordCount > filter.MaxRecordCount {
		return false
	}

	if filter.Keyword != "" {
		keyword := strings.ToLower(filter.Keyword)
		found := false
		if strings.Contains(strings.ToLower(log.UserID), keyword) ||
			strings.Contains(strings.ToLower(log.Username), keyword) ||
			strings.Contains(strings.ToLower(log.OperationType), keyword) ||
			strings.Contains(strings.ToLower(log.OperationName), keyword) ||
			strings.Contains(strings.ToLower(log.ErrorMessage), keyword) {
			found = true
		}
		if !found && log.Details != nil {
			if data, err := json.Marshal(log.Details); err == nil {
				if strings.Contains(strings.ToLower(string(data)), keyword) {
					found = true
				}
			}
		}
		if !found {
			return false
		}
	}

	return true
}
