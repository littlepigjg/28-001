package service

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"privacy-mask/internal/model"
	"privacy-mask/internal/store"
	"privacy-mask/pkg/logger"
)

type LogService struct {
	logStore store.LogStore
	logger   *logger.Logger
}

func NewLogService(ls store.LogStore, log *logger.Logger) *LogService {
	return &LogService{
		logStore: ls,
		logger:   log,
	}
}

func (s *LogService) CreateLog(ctx context.Context, operation *model.OperationLog) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("context cancelled: %w", err)
	}

	if operation == nil {
		return fmt.Errorf("operation log cannot be nil")
	}

	if operation.ID == "" {
		return fmt.Errorf("operation log ID cannot be empty")
	}

	if operation.Timestamp.IsZero() {
		operation.Timestamp = time.Now()
	}

	if err := s.logStore.Save(operation); err != nil {
		s.logger.Errorf("failed to create log: %v", err)
		return fmt.Errorf("failed to create log: %w", err)
	}

	s.logger.Debugf("log created: %s (operation: %s, status: %s)", operation.ID, operation.OperationType, operation.Status)
	return nil
}

func (s *LogService) QueryLogs(ctx context.Context, filter model.LogFilter) ([]*model.OperationLog, int64, error) {
	if err := ctx.Err(); err != nil {
		return nil, 0, fmt.Errorf("context cancelled: %w", err)
	}

	page := 1
	pageSize := 20

	logs, total, err := s.logStore.List(filter, page, pageSize)
	if err != nil {
		s.logger.Errorf("failed to query logs: %v", err)
		return nil, 0, fmt.Errorf("failed to query logs: %w", err)
	}

	result := make([]*model.OperationLog, len(logs))
	for i := range logs {
		logCopy := logs[i]
		result[i] = &logCopy
	}

	return result, total, nil
}

func (s *LogService) GetLog(ctx context.Context, id string) (*model.OperationLog, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("context cancelled: %w", err)
	}

	if id == "" {
		return nil, fmt.Errorf("log id cannot be empty")
	}

	log, err := s.logStore.GetByID(id)
	if err != nil {
		if err.Error() == "not found" {
			return nil, fmt.Errorf("log not found: %s", id)
		}
		s.logger.Errorf("failed to get log: %v", err)
		return nil, fmt.Errorf("failed to get log: %w", err)
	}

	return log, nil
}

func (s *LogService) DeleteLog(ctx context.Context, id string) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("context cancelled: %w", err)
	}

	if id == "" {
		return fmt.Errorf("log id cannot be empty")
	}

	if err := s.logStore.Delete(id); err != nil {
		if err.Error() == "not found" {
			return fmt.Errorf("log not found: %s", id)
		}
		s.logger.Errorf("failed to delete log: %v", err)
		return fmt.Errorf("failed to delete log: %w", err)
	}

	s.logger.Infof("log deleted: %s", id)
	return nil
}

func (s *LogService) GetStatistics(ctx context.Context, start, end time.Time) (*model.LogStatistics, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("context cancelled: %w", err)
	}

	if start.IsZero() && end.IsZero() {
		now := time.Now()
		start = now.Add(-24 * time.Hour)
		end = now
	}

	stats, err := s.logStore.GetStatistics(start, end)
	if err != nil {
		s.logger.Errorf("failed to get statistics: %v", err)
		return nil, fmt.Errorf("failed to get statistics: %w", err)
	}

	return stats, nil
}

func (s *LogService) ExportLogs(ctx context.Context, filter model.LogFilter) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("context cancelled: %w", err)
	}

	logs, err := s.logStore.Export(filter)
	if err != nil {
		s.logger.Errorf("failed to export logs: %v", err)
		return nil, fmt.Errorf("failed to export logs: %w", err)
	}

	data, err := json.MarshalIndent(logs, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("failed to marshal logs: %w", err)
	}

	s.logger.Infof("logs exported: %d records", len(logs))
	return data, nil
}

func (s *LogService) CleanupOldLogs(ctx context.Context, before time.Time) (int64, error) {
	if err := ctx.Err(); err != nil {
		return 0, fmt.Errorf("context cancelled: %w", err)
	}

	count, err := s.logStore.Cleanup(before)
	if err != nil {
		s.logger.Errorf("failed to cleanup logs: %v", err)
		return 0, fmt.Errorf("failed to cleanup logs: %w", err)
	}

	s.logger.Infof("old logs cleaned up: %d records before %s", count, before.Format(time.RFC3339))
	return count, nil
}

func (s *LogService) GetLogsByUser(ctx context.Context, userID string, page, pageSize int) ([]*model.OperationLog, int64, error) {
	if err := ctx.Err(); err != nil {
		return nil, 0, fmt.Errorf("context cancelled: %w", err)
	}

	if userID == "" {
		return nil, 0, fmt.Errorf("user id cannot be empty")
	}

	if page < 1 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 20
	}

	filter := model.LogFilter{
		UserID: userID,
	}

	logs, total, err := s.logStore.List(filter, page, pageSize)
	if err != nil {
		s.logger.Errorf("failed to query user logs: %v", err)
		return nil, 0, fmt.Errorf("failed to query user logs: %w", err)
	}

	result := make([]*model.OperationLog, len(logs))
	for i := range logs {
		logCopy := logs[i]
		result[i] = &logCopy
	}

	return result, total, nil
}

func (s *LogService) GetLogsByOperationType(ctx context.Context, operationType string, page, pageSize int) ([]*model.OperationLog, int64, error) {
	if err := ctx.Err(); err != nil {
		return nil, 0, fmt.Errorf("context cancelled: %w", err)
	}

	if operationType == "" {
		return nil, 0, fmt.Errorf("operation type cannot be empty")
	}

	if page < 1 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 20
	}

	filter := model.LogFilter{
		OperationType: operationType,
	}

	logs, total, err := s.logStore.List(filter, page, pageSize)
	if err != nil {
		s.logger.Errorf("failed to query operation logs: %v", err)
		return nil, 0, fmt.Errorf("failed to query operation logs: %w", err)
	}

	result := make([]*model.OperationLog, len(logs))
	for i := range logs {
		logCopy := logs[i]
		result[i] = &logCopy
	}

	return result, total, nil
}

func (s *LogService) CountLogs(ctx context.Context) (int64, error) {
	if err := ctx.Err(); err != nil {
		return 0, fmt.Errorf("context cancelled: %w", err)
	}

	return s.logStore.Count(), nil
}