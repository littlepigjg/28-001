package store

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"time"

	"privacy-mask/internal/model"
)

type MaskRuleConfig struct {
	ID          string                 `json:"id"`
	Name        string                 `json:"name"`
	Description string                 `json:"description,omitempty"`
	MaskType    string                 `json:"maskType"`
	MaskChar    string                 `json:"maskChar"`
	KeepHead    int                    `json:"keepHead"`
	KeepTail    int                    `json:"keepTail"`
	MaskCount   int                    `json:"maskCount"`
	IsDefault   bool                   `json:"isDefault"`
	Version     int                    `json:"version"`
	Status      string                 `json:"status"`
	CreatedAt   time.Time              `json:"createdAt"`
	UpdatedAt   time.Time              `json:"updatedAt"`
	CreatedBy   string                 `json:"createdBy,omitempty"`
	UpdatedBy   string                 `json:"updatedBy,omitempty"`
	Tags        []string               `json:"tags,omitempty"`
	Params      map[string]interface{} `json:"params,omitempty"`
}

func (r *MaskRuleConfig) Validate() error {
	if r.Name == "" {
		return ErrEmptyRuleName
	}
	if r.MaskType == "" {
		return ErrEmptyMaskType
	}
	if r.MaskChar == "" {
		r.MaskChar = "*"
	}
	if r.KeepHead < 0 {
		return ErrNegativeKeepHead
	}
	if r.KeepTail < 0 {
		return ErrNegativeKeepTail
	}
	if r.Version < 1 {
		r.Version = 1
	}
	if r.Status == "" {
		r.Status = RuleStatusActive
	}
	return nil
}

func (r *MaskRuleConfig) IncrementVersion() {
	r.Version++
	r.UpdatedAt = time.Now()
}

func NewMaskRuleConfig(name, maskType string) *MaskRuleConfig {
	now := time.Now()
	return &MaskRuleConfig{
		ID:          generateID(),
		Name:        name,
		MaskType:    maskType,
		MaskChar:    "*",
		KeepHead:    3,
		KeepTail:    4,
		IsDefault:   false,
		Version:     1,
		Status:      RuleStatusActive,
		CreatedAt:   now,
		UpdatedAt:   now,
		Params:      make(map[string]interface{}),
	}
}

const (
	RuleStatusActive   = "active"
	RuleStatusInactive = "inactive"
	RuleStatusArchived = "archived"
)

var (
	ErrEmptyRuleName   = &StoreError{Field: "name", Message: "规则名称不能为空"}
	ErrEmptyMaskType   = &StoreError{Field: "maskType", Message: "脱敏类型不能为空"}
	ErrNegativeKeepHead = &StoreError{Field: "keepHead", Message: "保留头位数不能为负数"}
	ErrNegativeKeepTail = &StoreError{Field: "keepTail", Message: "保留尾位数不能为负数"}
)

type StoreError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

func (e *StoreError) Error() string {
	return e.Field + ": " + e.Message
}

type StoreManager struct {
	LogStore   LogStore
	FileStore  FileStore
	RuleStore  MaskRuleStore
}

func NewStoreManager(logStore LogStore, fileStore FileStore, ruleStore MaskRuleStore) *StoreManager {
	return &StoreManager{
		LogStore:  logStore,
		FileStore: fileStore,
		RuleStore: ruleStore,
	}
}

type LogStore interface {
	Save(log *model.OperationLog) error
	GetByID(id string) (*model.OperationLog, error)
	List(filter model.LogFilter, page, pageSize int) ([]model.OperationLog, int64, error)
	Delete(id string) error
	Cleanup(before time.Time) (int64, error)
	GetStatistics(startTime, endTime time.Time) (*model.LogStatistics, error)
	Export(filter model.LogFilter) ([]model.OperationLog, error)
	Count() int64
}

type FileStore interface {
	SaveFile(metadata *model.FileMetadata, data []byte) error
	GetFile(fileID string) (*model.FileMetadata, []byte, error)
	GetMetadata(fileID string) (*model.FileMetadata, error)
	ListMetadata(userID string, page, pageSize int) ([]model.FileMetadata, int64, error)
	DeleteFile(fileID string) error
	CleanupExpired() (int64, error)
	ExportFile(fileID string) ([]byte, error)
	UpdateMetadata(fileID string, updates map[string]interface{}) error
	Count() int64
}

type MaskRuleStore interface {
	SaveRule(rule *MaskRuleConfig) error
	GetRule(id string) (*MaskRuleConfig, error)
	ListRules(page, pageSize int, filters map[string]string) ([]MaskRuleConfig, int64, error)
	UpdateRule(rule *MaskRuleConfig) error
	DeleteRule(id string) error
	ActivateRule(id string) error
	DeactivateRule(id string) error
	GetDefaultRules() ([]MaskRuleConfig, error)
	ImportRules(rules []MaskRuleConfig) error
	ExportRules(filters map[string]string) ([]MaskRuleConfig, error)
	ProvisionDefaults() error
	GetRuleByMaskType(maskType string) (*MaskRuleConfig, error)
	Count() int64
}

func generateID() string {
	now := time.Now()
	timestamp := now.Format("20060102150405")

	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("%s-%d", timestamp, now.UnixNano())
	}

	return fmt.Sprintf("%s-%s", timestamp, hex.EncodeToString(b[:]))
}
