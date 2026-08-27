package store

import (
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
)

type memoryMaskRuleStore struct {
	mu     sync.RWMutex
	rules  map[string]*MaskRuleConfig
	byType map[string]string
}

func NewMemoryMaskRuleStore() MaskRuleStore {
	return &memoryMaskRuleStore{
		rules:  make(map[string]*MaskRuleConfig),
		byType: make(map[string]string),
	}
}

func (s *memoryMaskRuleStore) SaveRule(rule *MaskRuleConfig) error {
	if rule == nil {
		return fmt.Errorf("rule cannot be nil")
	}

	if err := rule.Validate(); err != nil {
		return fmt.Errorf("rule validation failed: %w", err)
	}

	if rule.ID == "" {
		rule.ID = generateID()
	}

	now := time.Now()
	if rule.CreatedAt.IsZero() {
		rule.CreatedAt = now
	}
	rule.UpdatedAt = now

	s.mu.Lock()
	defer s.mu.Unlock()

	existing, exists := s.rules[rule.ID]
	if exists {
		rule.Version = existing.Version + 1
		rule.CreatedAt = existing.CreatedAt
	}

		s.rules[rule.ID] = rule

	if rule.MaskType != "" {
		if !exists || rule.Status == RuleStatusActive {
			s.byType[rule.MaskType] = rule.ID
		}
	}

	return nil
}

func (s *memoryMaskRuleStore) GetRule(id string) (*MaskRuleConfig, error) {
	if id == "" {
		return nil, fmt.Errorf("rule id cannot be empty")
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	rule, ok := s.rules[id]
	if !ok {
		return nil, fmt.Errorf("rule not found: %s", id)
	}

	result := *rule
	if rule.Tags != nil {
		result.Tags = make([]string, len(rule.Tags))
		copy(result.Tags, rule.Tags)
	}
	if rule.Params != nil {
		result.Params = make(map[string]interface{})
		for k, v := range rule.Params {
			result.Params[k] = v
		}
	}

	return &result, nil
}

func (s *memoryMaskRuleStore) ListRules(page, pageSize int, filters map[string]string) ([]MaskRuleConfig, int64, error) {
	if page < 1 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 20
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	var filtered []MaskRuleConfig
	for _, rule := range s.rules {
		if matchRuleFilters(rule, filters) {
			filtered = append(filtered, *rule)
		}
	}

	total := int64(len(filtered))

	sort.Slice(filtered, func(i, j int) bool {
		return filtered[i].UpdatedAt.After(filtered[j].UpdatedAt)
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

func (s *memoryMaskRuleStore) UpdateRule(rule *MaskRuleConfig) error {
	if rule == nil || rule.ID == "" {
		return fmt.Errorf("rule id cannot be empty")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	existing, ok := s.rules[rule.ID]
	if !ok {
		return fmt.Errorf("rule not found: %s", rule.ID)
	}

	if rule.Name != "" {
		existing.Name = rule.Name
	}
	if rule.Description != "" {
		existing.Description = rule.Description
	}
	if rule.MaskType != "" {
		existing.MaskType = rule.MaskType
	}
	if rule.MaskChar != "" {
		existing.MaskChar = rule.MaskChar
	}
	if rule.KeepHead > 0 {
		existing.KeepHead = rule.KeepHead
	}
	if rule.KeepTail > 0 {
		existing.KeepTail = rule.KeepTail
	}
	if rule.MaskCount > 0 {
		existing.MaskCount = rule.MaskCount
	}
	if rule.Status != "" {
		existing.Status = rule.Status
	}
	if rule.Tags != nil {
		existing.Tags = make([]string, len(rule.Tags))
		copy(existing.Tags, rule.Tags)
	}
	if rule.Params != nil {
		existing.Params = make(map[string]interface{})
		for k, v := range rule.Params {
			existing.Params[k] = v
		}
	}
	if rule.UpdatedBy != "" {
		existing.UpdatedBy = rule.UpdatedBy
	}

	existing.Version++
	existing.UpdatedAt = time.Now()

	if existing.MaskType != "" && existing.Status == RuleStatusActive {
		s.byType[existing.MaskType] = existing.ID
	}

	return nil
}

func (s *memoryMaskRuleStore) DeleteRule(id string) error {
	if id == "" {
		return fmt.Errorf("rule id cannot be empty")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	rule, ok := s.rules[id]
	if !ok {
		return fmt.Errorf("rule not found: %s", id)
	}

	if rule.MaskType != "" {
		currentTypeID, exists := s.byType[rule.MaskType]
		if exists && currentTypeID == id {
			delete(s.byType, rule.MaskType)
			for _, r := range s.rules {
				if r.MaskType == rule.MaskType && r.Status == RuleStatusActive && r.ID != id {
					s.byType[rule.MaskType] = r.ID
					break
				}
			}
		}
	}

	delete(s.rules, id)
	return nil
}

func (s *memoryMaskRuleStore) ActivateRule(id string) error {
	if id == "" {
		return fmt.Errorf("rule id cannot be empty")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	rule, ok := s.rules[id]
	if !ok {
		return fmt.Errorf("rule not found: %s", id)
	}

	rule.Status = RuleStatusActive
	rule.Version++
	rule.UpdatedAt = time.Now()

	if rule.MaskType != "" {
		s.byType[rule.MaskType] = rule.ID
	}

	return nil
}

func (s *memoryMaskRuleStore) DeactivateRule(id string) error {
	if id == "" {
		return fmt.Errorf("rule id cannot be empty")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	rule, ok := s.rules[id]
	if !ok {
		return fmt.Errorf("rule not found: %s", id)
	}

	rule.Status = RuleStatusInactive
	rule.Version++
	rule.UpdatedAt = time.Now()

	if rule.MaskType != "" {
		currentTypeID, exists := s.byType[rule.MaskType]
		if exists && currentTypeID == id {
			delete(s.byType, rule.MaskType)
			for _, r := range s.rules {
				if r.MaskType == rule.MaskType && r.Status == RuleStatusActive && r.ID != id {
					s.byType[rule.MaskType] = r.ID
					break
				}
			}
		}
	}

	return nil
}

func (s *memoryMaskRuleStore) GetDefaultRules() ([]MaskRuleConfig, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var defaults []MaskRuleConfig
	for _, rule := range s.rules {
		if rule.IsDefault {
			defaults = append(defaults, *rule)
		}
	}

	sort.Slice(defaults, func(i, j int) bool {
		return defaults[i].MaskType < defaults[j].MaskType
	})

	return defaults, nil
}

func (s *memoryMaskRuleStore) ImportRules(rules []MaskRuleConfig) error {
	if len(rules) == 0 {
		return fmt.Errorf("rules list cannot be empty")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now()
	for i := range rules {
		rule := &rules[i]
		if err := rule.Validate(); err != nil {
			return fmt.Errorf("rule validation failed: %s: %w", rule.Name, err)
		}

		if rule.ID == "" {
			rule.ID = generateID()
		}
		if rule.CreatedAt.IsZero() {
			rule.CreatedAt = now
		}
		rule.UpdatedAt = now
		rule.Version = 1
		rule.IsDefault = false

		if _, exists := s.rules[rule.ID]; exists {
			rule.Version++
			rule.CreatedAt = s.rules[rule.ID].CreatedAt
		}

		s.rules[rule.ID] = rule

		if rule.MaskType != "" && rule.Status == RuleStatusActive {
			s.byType[rule.MaskType] = rule.ID
		}
	}

	return nil
}

func (s *memoryMaskRuleStore) ExportRules(filters map[string]string) ([]MaskRuleConfig, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var exported []MaskRuleConfig
	for _, rule := range s.rules {
		if matchRuleFilters(rule, filters) {
			exported = append(exported, *rule)
		}
	}

	sort.Slice(exported, func(i, j int) bool {
		return exported[i].MaskType < exported[j].MaskType
	})

	return exported, nil
}

func (s *memoryMaskRuleStore) ProvisionDefaults() error {
	defaults := getDefaultMaskRules()

	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now()
	for _, rule := range defaults {
		if existing, exists := s.rules[rule.ID]; exists {
			existing.IsDefault = true
			if existing.Status == "" {
				existing.Status = RuleStatusActive
			}
			if existing.MaskChar == "" || existing.MaskChar == "*" {
				existing.MaskChar = rule.MaskChar
			}
			if existing.KeepHead == 0 {
				existing.KeepHead = rule.KeepHead
			}
			if existing.KeepTail == 0 {
				existing.KeepTail = rule.KeepTail
			}
			if existing.Description == "" {
				existing.Description = rule.Description
			}
			existing.UpdatedAt = now
			if existing.MaskType != "" && existing.Status == RuleStatusActive {
				s.byType[existing.MaskType] = existing.ID
			}
		} else {
			rule.CreatedAt = now
			rule.UpdatedAt = now
			s.rules[rule.ID] = rule
			if rule.MaskType != "" {
				s.byType[rule.MaskType] = rule.ID
			}
		}
	}

	return nil
}

func (s *memoryMaskRuleStore) GetRuleByMaskType(maskType string) (*MaskRuleConfig, error) {
	if maskType == "" {
		return nil, fmt.Errorf("mask type cannot be empty")
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	ruleID, ok := s.byType[maskType]
	if !ok {
		return nil, fmt.Errorf("no active rule for mask type: %s", maskType)
	}

	rule, ok := s.rules[ruleID]
	if !ok {
		return nil, fmt.Errorf("rule not found for mask type: %s", maskType)
	}

	result := *rule
	return &result, nil
}

func (s *memoryMaskRuleStore) Count() int64 {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return int64(len(s.rules))
}

func matchRuleFilters(rule *MaskRuleConfig, filters map[string]string) bool {
	if rule == nil || filters == nil {
		return true
	}

	if status, ok := filters["status"]; ok && status != "" {
		if rule.Status != status {
			return false
		}
	}

	if maskType, ok := filters["maskType"]; ok && maskType != "" {
		if rule.MaskType != maskType {
			return false
		}
	}

	if keyword, ok := filters["keyword"]; ok && keyword != "" {
		lower := strings.ToLower(keyword)
		found := false
		if strings.Contains(strings.ToLower(rule.Name), lower) {
			found = true
		}
		if strings.Contains(strings.ToLower(rule.Description), lower) {
			found = true
		}
		if !found {
			return false
		}
	}

	if tag, ok := filters["tag"]; ok && tag != "" {
		found := false
		for _, t := range rule.Tags {
			if t == tag {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}

	return true
}

func getDefaultMaskRules() []*MaskRuleConfig {
	now := time.Now()
	rules := []*MaskRuleConfig{
		{
			ID:          generateID(),
			Name:        "手机号脱敏",
			Description: "保留前3后4位，中间用*替代",
			MaskType:    "phone",
			MaskChar:    "*",
			KeepHead:    3,
			KeepTail:    4,
			IsDefault:   true,
			Version:     1,
			Status:      RuleStatusActive,
			CreatedAt:   now,
			UpdatedAt:   now,
		},
		{
			ID:          generateID(),
			Name:        "身份证号脱敏",
			Description: "保留前6后4位，中间用*替代",
			MaskType:    "idcard",
			MaskChar:    "*",
			KeepHead:    6,
			KeepTail:    4,
			IsDefault:   true,
			Version:     1,
			Status:      RuleStatusActive,
			CreatedAt:   now,
			UpdatedAt:   now,
		},
		{
			ID:          generateID(),
			Name:        "邮箱脱敏",
			Description: "保留首字符和@域名，中间用*替代",
			MaskType:    "email",
			MaskChar:    "*",
			KeepHead:    1,
			KeepTail:    0,
			IsDefault:   true,
			Version:     1,
			Status:      RuleStatusActive,
			CreatedAt:   now,
			UpdatedAt:   now,
		},
		{
			ID:          generateID(),
			Name:        "银行卡号脱敏",
			Description: "保留前4后4位，中间用*替代",
			MaskType:    "bankcard",
			MaskChar:    "*",
			KeepHead:    4,
			KeepTail:    4,
			IsDefault:   true,
			Version:     1,
			Status:      RuleStatusActive,
			CreatedAt:   now,
			UpdatedAt:   now,
		},
		{
			ID:          generateID(),
			Name:        "姓名脱敏",
			Description: "保留首尾字符，中间用*替代",
			MaskType:    "name",
			MaskChar:    "*",
			KeepHead:    1,
			KeepTail:    1,
			IsDefault:   true,
			Version:     1,
			Status:      RuleStatusActive,
			CreatedAt:   now,
			UpdatedAt:   now,
		},
		{
			ID:          generateID(),
			Name:        "地址脱敏",
			Description: "保留前2后2字符，中间用*替代",
			MaskType:    "address",
			MaskChar:    "*",
			KeepHead:    2,
			KeepTail:    2,
			IsDefault:   true,
			Version:     1,
			Status:      RuleStatusActive,
			CreatedAt:   now,
			UpdatedAt:   now,
		},
		{
			ID:          generateID(),
			Name:        "IP地址脱敏",
			Description: "保留前两段，后两段用*替代",
			MaskType:    "ip",
			MaskChar:    "*",
			KeepHead:    2,
			KeepTail:    0,
			IsDefault:   true,
			Version:     1,
			Status:      RuleStatusActive,
			CreatedAt:   now,
			UpdatedAt:   now,
		},
		{
			ID:          generateID(),
			Name:        "密码脱敏",
			Description: "全部用*替代",
			MaskType:    "password",
			MaskChar:    "*",
			KeepHead:    0,
			KeepTail:    0,
			MaskCount:   8,
			IsDefault:   true,
			Version:     1,
			Status:      RuleStatusActive,
			CreatedAt:   now,
			UpdatedAt:   now,
		},
		{
			ID:          generateID(),
			Name:        "通用脱敏",
			Description: "保留首尾各1字符，中间用*替代",
			MaskType:    "generic",
			MaskChar:    "*",
			KeepHead:    1,
			KeepTail:    1,
			IsDefault:   true,
			Version:     1,
			Status:      RuleStatusActive,
			CreatedAt:   now,
			UpdatedAt:   now,
		},
	}

	return rules
}
