package service

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"privacy-mask/internal/model"
	"privacy-mask/internal/store"
	"privacy-mask/pkg/logger"
	"privacy-mask/pkg/masker"
)

type RowData struct {
	Headers []string
	Values  map[string]string
}

type MaskService struct {
	mu          sync.RWMutex
	masker      masker.Masker
	ruleStore   store.MaskRuleStore
	logStore    store.LogStore
	customRules map[string]*store.MaskRuleConfig
	logger      *logger.Logger
}

func NewMaskService(
	m masker.Masker,
	rs store.MaskRuleStore,
	ls store.LogStore,
	log *logger.Logger,
) *MaskService {
	return &MaskService{
		masker:      m,
		ruleStore:   rs,
		logStore:    ls,
		customRules: make(map[string]*store.MaskRuleConfig),
		logger:      log,
	}
}

func (s *MaskService) MaskFields(ctx context.Context, data []RowData, configs []model.MaskColumnConfig) (model.MaskResponse, error) {
	startTime := time.Now()
	opLog := model.NewOperationLog("system", "system", model.OperationMask)
	defer s.logOperation(opLog, startTime)

	if err := ctx.Err(); err != nil {
		opLog.Complete(0, err)
		return model.MaskResponse{}, fmt.Errorf("context cancelled: %w", err)
	}

	if len(data) == 0 {
		opLog.Complete(0, fmt.Errorf("no data to mask"))
		return model.MaskResponse{}, fmt.Errorf("no data to mask")
	}

	if len(configs) == 0 {
		opLog.Complete(0, fmt.Errorf("no mask configurations provided"))
		return model.MaskResponse{}, fmt.Errorf("no mask configurations provided")
	}

	configMap := make(map[string]model.MaskColumnConfig)
	for _, cfg := range configs {
		if cfg.Column != "" {
			configMap[cfg.Column] = cfg
		}
	}

	results := make([]model.MaskResult, 0, len(data))
	successCount := 0
	failureCount := 0

	for idx, row := range data {
		select {
		case <-ctx.Done():
			opLog.Complete(successCount+failureCount, ctx.Err())
			return model.MaskResponse{}, ctx.Err()
		default:
		}

		original := make(map[string]string, len(row.Values))
		for k, v := range row.Values {
			original[k] = v
		}

		masked := make(map[string]string, len(row.Values))
		rowSuccess := true
		var rowErr string

		for col, val := range row.Values {
			cfg, exists := configMap[col]
			if !exists {
				masked[col] = val
				continue
			}

			maskedVal, err := s.applyMask(val, cfg)
			if err != nil {
				rowSuccess = false
				rowErr = fmt.Sprintf("column %s: %v", col, err)
				masked[col] = val
			} else {
				masked[col] = maskedVal
			}
		}

		result := model.MaskResult{
			RowIndex: idx,
			Original: original,
			Masked:   masked,
			Success:  rowSuccess,
			Error:    rowErr,
		}
		results = append(results, result)

		if rowSuccess {
			successCount++
		} else {
			failureCount++
		}
	}

	resp := model.MaskResponse{
		Results:      results,
		SuccessCount: successCount,
		FailureCount: failureCount,
		TotalCount:   len(data),
		DurationMs:   time.Since(startTime).Milliseconds(),
		ProcessedAt:  time.Now(),
	}

	opLog.CompletePartial(successCount, failureCount, nil)
	return resp, nil
}

func (s *MaskService) BatchMask(ctx context.Context, data [][]string, columnConfigs map[string]string) (model.MaskResponse, error) {
	startTime := time.Now()
	opLog := model.NewOperationLog("system", "system", model.OperationMask)
	defer s.logOperation(opLog, startTime)

	if err := ctx.Err(); err != nil {
		opLog.Complete(0, err)
		return model.MaskResponse{}, fmt.Errorf("context cancelled: %w", err)
	}

	if len(data) == 0 {
		opLog.Complete(0, fmt.Errorf("no data to mask"))
		return model.MaskResponse{}, fmt.Errorf("no data to mask")
	}

	if len(columnConfigs) == 0 {
		opLog.Complete(0, fmt.Errorf("no column configurations provided"))
		return model.MaskResponse{}, fmt.Errorf("no column configurations provided")
	}

	headers := data[0]
	rows := data[1:]

	configs := make([]model.MaskColumnConfig, 0, len(columnConfigs))
	for col, maskType := range columnConfigs {
		configs = append(configs, model.MaskColumnConfig{
			Column:   col,
			MaskType: maskType,
		})
	}

	results := make([]model.MaskResult, 0, len(rows))
	successCount := 0
	failureCount := 0

	for idx, row := range rows {
		select {
		case <-ctx.Done():
			opLog.Complete(successCount+failureCount, ctx.Err())
			return model.MaskResponse{}, ctx.Err()
		default:
		}

		values := make(map[string]string, len(headers))
		original := make(map[string]string, len(headers))
		for i, h := range headers {
			if i < len(row) {
				values[h] = row[i]
				original[h] = row[i]
			}
		}

		masked := make(map[string]string, len(values))
		rowSuccess := true
		var rowErr string

		for col, val := range values {
			maskType, exists := columnConfigs[col]
			if !exists {
				masked[col] = val
				continue
			}

			maskedVal, err := s.masker.Mask(val, maskType)
			if err != nil {
				rowSuccess = false
				rowErr = fmt.Sprintf("column %s: %v", col, err)
				masked[col] = val
			} else {
				masked[col] = maskedVal
			}
		}

		result := model.MaskResult{
			RowIndex: idx,
			Original: original,
			Masked:   masked,
			Success:  rowSuccess,
			Error:    rowErr,
		}
		results = append(results, result)

		if rowSuccess {
			successCount++
		} else {
			failureCount++
		}
	}

	resp := model.MaskResponse{
		Results:      results,
		SuccessCount: successCount,
		FailureCount: failureCount,
		TotalCount:   len(rows),
		DurationMs:   time.Since(startTime).Milliseconds(),
		ProcessedAt:  time.Now(),
	}

	opLog.CompletePartial(successCount, failureCount, nil)
	return resp, nil
}

func (s *MaskService) AddCustomRule(ctx context.Context, rule *store.MaskRuleConfig) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("context cancelled: %w", err)
	}

	if rule == nil {
		return fmt.Errorf("rule cannot be nil")
	}

	if err := rule.Validate(); err != nil {
		return fmt.Errorf("rule validation failed: %w", err)
	}

	existing, err := s.ruleStore.GetRuleByMaskType(rule.MaskType)
	if err == nil && existing != nil {
		return fmt.Errorf("rule for mask type %s already exists with id %s", rule.MaskType, existing.ID)
	}

	if err := s.ruleStore.SaveRule(rule); err != nil {
		return fmt.Errorf("failed to save rule: %w", err)
	}

	s.mu.Lock()
	s.customRules[rule.MaskType] = rule
	s.mu.Unlock()

	s.masker.RegisterRule(rule.MaskType, func(value string) (string, error) {
		return applyCustomMask(value, rule)
	})

	s.logger.Infof("custom rule added: %s (type: %s)", rule.Name, rule.MaskType)
	return nil
}

func (s *MaskService) UpdateCustomRule(ctx context.Context, rule *store.MaskRuleConfig) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("context cancelled: %w", err)
	}

	if rule == nil || rule.ID == "" {
		return fmt.Errorf("rule id is required for update")
	}

	if err := s.ruleStore.UpdateRule(rule); err != nil {
		return fmt.Errorf("failed to update rule: %w", err)
	}

	s.mu.Lock()
	s.customRules[rule.MaskType] = rule
	s.mu.Unlock()

	return nil
}

func (s *MaskService) DeleteCustomRule(ctx context.Context, ruleID string) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("context cancelled: %w", err)
	}

	if ruleID == "" {
		return fmt.Errorf("rule id cannot be empty")
	}

	rule, err := s.ruleStore.GetRule(ruleID)
	if err != nil {
		return fmt.Errorf("rule not found: %w", err)
	}

	if err := s.ruleStore.DeleteRule(ruleID); err != nil {
		return fmt.Errorf("failed to delete rule: %w", err)
	}

	s.mu.Lock()
	delete(s.customRules, rule.MaskType)
	s.mu.Unlock()

	return nil
}

func (s *MaskService) ListCustomRules(ctx context.Context, page, pageSize int) ([]store.MaskRuleConfig, int64, error) {
	if err := ctx.Err(); err != nil {
		return nil, 0, fmt.Errorf("context cancelled: %w", err)
	}

	if page < 1 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 20
	}

	rules, total, err := s.ruleStore.ListRules(page, pageSize, nil)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to list rules: %w", err)
	}

	return rules, total, nil
}

func (s *MaskService) GetRuleByType(ctx context.Context, maskType string) (*store.MaskRuleConfig, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("context cancelled: %w", err)
	}

	if maskType == "" {
		return nil, fmt.Errorf("mask type cannot be empty")
	}

	rule, err := s.ruleStore.GetRuleByMaskType(maskType)
	if err != nil {
		return nil, fmt.Errorf("failed to get rule for type %s: %w", maskType, err)
	}

	return rule, nil
}

func (s *MaskService) applyMask(value string, cfg model.MaskColumnConfig) (string, error) {
	if value == "" {
		return value, nil
	}

	maskType := cfg.MaskType
	if cfg.MaskType == model.MaskCustom {
		ruleConfig := s.resolveCustomRule(cfg)
		if ruleConfig != nil {
			return applyCustomMask(value, ruleConfig)
		}
		return s.masker.Mask(value, masker.MaskTypeGeneric)
	}

	if strings.Contains(maskType, "custom_") {
		ruleConfig := s.resolveCustomRule(cfg)
		if ruleConfig != nil {
			return applyCustomMask(value, ruleConfig)
		}
	}

	if cfg.Pattern != "" || cfg.KeepStart > 0 || cfg.KeepEnd > 0 {
		rule := &masker.MaskRule{
			MaskType:  maskType,
			MaskChar:  "*",
			KeepHead:  cfg.KeepStart,
			KeepTail:  cfg.KeepEnd,
			MaskCount: 0,
		}
		if cfg.Pattern != "" {
			rule.MaskType = masker.MaskTypeGeneric
		}
		return s.masker.MaskWithRule(value, rule)
	}

	return s.masker.Mask(value, maskType)
}

func (s *MaskService) resolveCustomRule(cfg model.MaskColumnConfig) *store.MaskRuleConfig {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if cfg.MaskType == model.MaskCustom {
		for _, rule := range s.customRules {
			if rule != nil && rule.Status == store.RuleStatusActive {
				return rule
			}
		}
	}

	return nil
}

func (s *MaskService) logOperation(opLog *model.OperationLog, startTime time.Time) {
	elapsed := time.Since(startTime)
	opLog.Duration = elapsed

	if err := s.logStore.Save(opLog); err != nil {
		s.logger.Errorf("failed to save operation log: %v", err)
	}
}

func applyCustomMask(value string, rule *store.MaskRuleConfig) (string, error) {
	if value == "" {
		return value, nil
	}

	if rule.MaskType == "" {
		return value, fmt.Errorf("rule mask type cannot be empty")
	}

	runes := []rune(value)
	total := len(runes)

	keepHead := rule.KeepHead
	keepTail := rule.KeepTail

	if keepHead+keepTail >= total {
		return value, nil
	}

	maskCount := rule.MaskCount
	if maskCount <= 0 {
		maskCount = total - keepHead - keepTail
	}

	if maskCount <= 0 {
		return value, nil
	}

	maskChar := rule.MaskChar
	if maskChar == "" {
		maskChar = "*"
	}

	var sb strings.Builder
	sb.WriteString(string(runes[:keepHead]))
	sb.WriteString(strings.Repeat(maskChar, maskCount))
	sb.WriteString(string(runes[total-keepTail:]))

	return sb.String(), nil
}