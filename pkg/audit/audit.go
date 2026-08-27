package audit

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

var (
	ErrInvalidAuditEntry = errors.New("invalid audit entry")
	ErrAuditStorage      = errors.New("audit storage error")
	ErrRuleNotFound      = errors.New("audit rule not found")
	ErrComplianceCheck   = errors.New("compliance check failed")
)

const (
	ActionCreate   = "create"
	ActionRead     = "read"
	ActionUpdate   = "update"
	ActionDelete   = "delete"
	ActionExport   = "export"
	ActionImport   = "import"
	ActionEncrypt  = "encrypt"
	ActionDecrypt  = "decrypt"
	ActionMask     = "mask"
	ActionRotate   = "rotate"

	SeverityInfo    = "info"
	SeverityWarning = "warning"
	SeverityError   = "error"
	SeverityCritical = "critical"

	StatusSuccess = "success"
	StatusFailed  = "failed"
	StatusPending = "pending"
	StatusBlocked = "blocked"
)

type AuditEntry struct {
	ID            string                 `json:"id"`
	Timestamp     time.Time              `json:"timestamp"`
	ActorID       string                 `json:"actorId"`
	ActorName     string                 `json:"actorName"`
	Action        string                 `json:"action"`
	ResourceType  string                 `json:"resourceType"`
	ResourceID    string                 `json:"resourceId"`
	Description   string                 `json:"description"`
	Severity      string                 `json:"severity"`
	Status        string                 `json:"status"`
	RequestID     string                 `json:"requestId,omitempty"`
	ClientIP      string                 `json:"clientIp,omitempty"`
	UserAgent     string                 `json:"userAgent,omitempty"`
	BeforeData    map[string]interface{} `json:"beforeData,omitempty"`
	AfterData     map[string]interface{} `json:"afterData,omitempty"`
	Metadata      map[string]interface{} `json:"metadata,omitempty"`
	Hash          string                 `json:"hash"`
	PreviousHash  string                 `json:"previousHash,omitempty"`
}

type AuditRule struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Actions     []string `json:"actions"`
	ResourceTypes []string `json:"resourceTypes"`
	Severity    string   `json:"severity"`
	Enabled     bool     `json:"enabled"`
	Alert       bool     `json:"alert"`
	LogOnly     bool     `json:"logOnly"`
}

type ComplianceReport struct {
	ReportID      string    `json:"reportId"`
	GeneratedAt   time.Time `json:"generatedAt"`
	PeriodStart   time.Time `json:"periodStart"`
	PeriodEnd     time.Time `json:"periodEnd"`
	TotalEntries  int64     `json:"totalEntries"`
	PolicyViolations int64  `json:"policyViolations"`
	SuccessRate   float64   `json:"successRate"`
	HighSeverityCount int64 `json:"highSeverityCount"`
	Summary       string    `json:"summary"`
	Findings      []string  `json:"findings"`
}

type AuditTrail struct {
	mu       sync.RWMutex
	entries  []AuditEntry
	rules    map[string]AuditRule
	storage  AuditStorage
	hasher   HashFunc
}

type AuditStorage interface {
	Save(entry AuditEntry) error
	List(filter AuditFilter) ([]AuditEntry, error)
	Count(filter AuditFilter) (int64, error)
	Delete(id string) error
	Cleanup(before time.Time) (int64, error)
}

type AuditFilter struct {
	ActorID      string    `json:"actorId,omitempty"`
	Action       string    `json:"action,omitempty"`
	ResourceType string    `json:"resourceType,omitempty"`
	ResourceID   string    `json:"resourceId,omitempty"`
	Severity     string    `json:"severity,omitempty"`
	Status       string    `json:"status,omitempty"`
	StartTime    time.Time `json:"startTime,omitempty"`
	EndTime      time.Time `json:"endTime,omitempty"`
	HasBeforeData bool     `json:"hasBeforeData,omitempty"`
	HasAfterData  bool     `json:"hasAfterData,omitempty"`
}

type HashFunc func(data string) string

func defaultHashFunc(data string) string {
	hash := sha256.Sum256([]byte(data))
	return hex.EncodeToString(hash[:])
}

type FileAuditStorage struct {
	mu       sync.Mutex
	filePath string
	entries  []AuditEntry
	hasher   HashFunc
}

func NewFileAuditStorage(filePath string) *FileAuditStorage {
	storage := &FileAuditStorage{
		filePath: filePath,
		hasher:   defaultHashFunc,
	}
	storage.load()
	return storage
}

func (fs *FileAuditStorage) load() {
	fs.mu.Lock()
	defer fs.mu.Unlock()

	data, err := os.ReadFile(fs.filePath)
	if err != nil {
		if !os.IsNotExist(err) {
			return
		}
		return
	}

	if len(data) == 0 {
		return
	}

	var entries []AuditEntry
	if err := json.Unmarshal(data, &entries); err != nil {
		return
	}
	fs.entries = entries
}

func (fs *FileAuditStorage) persist() error {
	dir := filepath.Dir(fs.filePath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("%w: %v", ErrAuditStorage, err)
	}

	data, err := json.MarshalIndent(fs.entries, "", "  ")
	if err != nil {
		return fmt.Errorf("%w: marshal failed: %v", ErrAuditStorage, err)
	}

	return os.WriteFile(fs.filePath, data, 0644)
}

func (fs *FileAuditStorage) Save(entry AuditEntry) error {
	fs.mu.Lock()
	defer fs.mu.Unlock()

	entry.Hash = fs.hasher(fmt.Sprintf("%s:%s:%s:%s:%s:%s",
		entry.ID, entry.Timestamp.Format(time.RFC3339), entry.ActorID,
		entry.Action, entry.ResourceType, entry.ResourceID))

	if len(fs.entries) > 0 {
		entry.PreviousHash = fs.entries[len(fs.entries)-1].Hash
	}

	fs.entries = append(fs.entries, entry)
	return fs.persist()
}

func (fs *FileAuditStorage) List(filter AuditFilter) ([]AuditEntry, error) {
	fs.mu.Lock()
	defer fs.mu.Unlock()

	var results []AuditEntry
	for _, entry := range fs.entries {
		if matchesFilter(entry, filter) {
			results = append(results, entry)
		}
	}

	sort.Slice(results, func(i, j int) bool {
		return results[i].Timestamp.After(results[j].Timestamp)
	})

	return results, nil
}

func (fs *FileAuditStorage) Count(filter AuditFilter) (int64, error) {
	fs.mu.Lock()
	defer fs.mu.Unlock()

	var count int64
	for _, entry := range fs.entries {
		if matchesFilter(entry, filter) {
			count++
		}
	}
	return count, nil
}

func (fs *FileAuditStorage) Delete(id string) error {
	fs.mu.Lock()
	defer fs.mu.Unlock()

	for i, entry := range fs.entries {
		if entry.ID == id {
			fs.entries = append(fs.entries[:i], fs.entries[i+1:]...)
			return fs.persist()
		}
	}
	return nil
}

func (fs *FileAuditStorage) Cleanup(before time.Time) (int64, error) {
	fs.mu.Lock()
	defer fs.mu.Unlock()

	var cleaned int64
	var newEntries []AuditEntry
	for _, entry := range fs.entries {
		if entry.Timestamp.Before(before) {
			cleaned++
		} else {
			newEntries = append(newEntries, entry)
		}
	}

	fs.entries = newEntries
	if cleaned > 0 {
		if err := fs.persist(); err != nil {
			return 0, err
		}
	}
	return cleaned, nil
}

func matchesFilter(entry AuditEntry, filter AuditFilter) bool {
	if filter.ActorID != "" && entry.ActorID != filter.ActorID {
		return false
	}
	if filter.Action != "" && entry.Action != filter.Action {
		return false
	}
	if filter.ResourceType != "" && entry.ResourceType != filter.ResourceType {
		return false
	}
	if filter.ResourceID != "" && entry.ResourceID != filter.ResourceID {
		return false
	}
	if filter.Severity != "" && entry.Severity != filter.Severity {
		return false
	}
	if filter.Status != "" && entry.Status != filter.Status {
		return false
	}
	if !filter.StartTime.IsZero() && entry.Timestamp.Before(filter.StartTime) {
		return false
	}
	if !filter.EndTime.IsZero() && entry.Timestamp.After(filter.EndTime) {
		return false
	}
	if filter.HasBeforeData && entry.BeforeData == nil {
		return false
	}
	if filter.HasAfterData && entry.AfterData == nil {
		return false
	}
	return true
}

func NewAuditTrail(storagePath string) *AuditTrail {
	storage := NewFileAuditStorage(storagePath)
	at := &AuditTrail{
		entries: make([]AuditEntry, 0),
		rules:   make(map[string]AuditRule),
		storage: storage,
		hasher:  defaultHashFunc,
	}
	at.initDefaultRules()
	return at
}

func NewAuditTrailWithStorage(storage AuditStorage) *AuditTrail {
	at := &AuditTrail{
		entries: make([]AuditEntry, 0),
		rules:   make(map[string]AuditRule),
		storage: storage,
		hasher:  defaultHashFunc,
	}
	at.initDefaultRules()
	return at
}

func (at *AuditTrail) initDefaultRules() {
	defaultRules := []AuditRule{
		{
			ID: "rule-001", Name: "Encryption Audit",
			Description: "Monitor all encryption and decryption operations",
			Actions: []string{ActionEncrypt, ActionDecrypt},
			ResourceTypes: []string{"key", "data"},
			Severity: SeverityInfo, Enabled: true, Alert: false,
		},
		{
			ID: "rule-002", Name: "Data Export Audit",
			Description: "Alert on data export operations",
			Actions: []string{ActionExport},
			ResourceTypes: []string{"data", "file"},
			Severity: SeverityWarning, Enabled: true, Alert: true,
		},
		{
			ID: "rule-003", Name: "Key Lifecycle Audit",
			Description: "Track key creation and rotation",
			Actions: []string{ActionCreate, ActionRotate, ActionDelete},
			ResourceTypes: []string{"key"},
			Severity: SeverityCritical, Enabled: true, Alert: true,
		},
		{
			ID: "rule-004", Name: "Failed Access Audit",
			Description: "Monitor failed access attempts",
			Actions: []string{ActionRead, ActionExport},
			ResourceTypes: []string{"data", "file", "key"},
			Severity: SeverityWarning, Enabled: true, Alert: true, LogOnly: true,
		},
		{
			ID: "rule-005", Name: "Batch Operation Audit",
			Description: "Track batch processing operations",
			Actions: []string{ActionMask, ActionEncrypt, ActionDecrypt},
			ResourceTypes: []string{"batch", "file"},
			Severity: SeverityInfo, Enabled: true, Alert: false,
		},
	}

	for _, rule := range defaultRules {
		at.rules[rule.ID] = rule
	}
}

func (at *AuditTrail) AddRule(rule AuditRule) {
	at.mu.Lock()
	defer at.mu.Unlock()
	at.rules[rule.ID] = rule
}

func (at *AuditTrail) RemoveRule(id string) error {
	at.mu.Lock()
	defer at.mu.Unlock()
	if _, ok := at.rules[id]; !ok {
		return ErrRuleNotFound
	}
	delete(at.rules, id)
	return nil
}

func (at *AuditTrail) GetRule(id string) (AuditRule, error) {
	at.mu.RLock()
	defer at.mu.RUnlock()
	rule, ok := at.rules[id]
	if !ok {
		return AuditRule{}, ErrRuleNotFound
	}
	return rule, nil
}

func (at *AuditTrail) Log(actorID, actorName, action, resourceType, resourceID, description, severity, status string) *AuditEntry {
	return at.LogWithData(actorID, actorName, action, resourceType, resourceID, description, severity, status, nil, nil)
}

func (at *AuditTrail) LogWithData(actorID, actorName, action, resourceType, resourceID, description, severity, status string, beforeData, afterData map[string]interface{}) *AuditEntry {
	entry := &AuditEntry{
		ID:           generateEntryID(),
		Timestamp:    time.Now(),
		ActorID:      actorID,
		ActorName:    actorName,
		Action:       action,
		ResourceType: resourceType,
		ResourceID:   resourceID,
		Description:  description,
		Severity:     severity,
		Status:       status,
		BeforeData:   beforeData,
		AfterData:    afterData,
		Metadata:     make(map[string]interface{}),
	}

	at.applyRules(entry)

	at.mu.Lock()
	defer at.mu.Unlock()

	if err := at.storage.Save(*entry); err != nil {
		entry.Status = StatusFailed
		entry.Metadata["storageError"] = err.Error()
	}

	return entry
}

func (at *AuditTrail) LogWithContext(actorID, actorName, action, resourceType, resourceID, description, severity, status, requestID, clientIP, userAgent string) *AuditEntry {
	entry := at.Log(actorID, actorName, action, resourceType, resourceID, description, severity, status)
	entry.RequestID = requestID
	entry.ClientIP = clientIP
	entry.UserAgent = userAgent
	return entry
}

func (at *AuditTrail) applyRules(entry *AuditEntry) {
	at.mu.RLock()
	defer at.mu.RUnlock()

	for _, rule := range at.rules {
		if !rule.Enabled {
			continue
		}

		actionMatch := false
		for _, a := range rule.Actions {
			if a == entry.Action {
				actionMatch = true
				break
			}
		}

		if !actionMatch {
			continue
		}

		typeMatch := false
		for _, rt := range rule.ResourceTypes {
			if rt == entry.ResourceType {
				typeMatch = true
				break
			}
		}

		if !typeMatch {
			continue
		}

		if rule.Severity == SeverityCritical || rule.Severity == SeverityWarning {
			entry.Severity = rule.Severity
		}

		if rule.Alert {
			if entry.Metadata == nil {
				entry.Metadata = make(map[string]interface{})
			}
			entry.Metadata["alertTriggered"] = true
			entry.Metadata["ruleName"] = rule.Name
		}
	}
}

func (at *AuditTrail) Query(filter AuditFilter) ([]AuditEntry, error) {
	return at.storage.List(filter)
}

func (at *AuditTrail) Count(filter AuditFilter) (int64, error) {
	return at.storage.Count(filter)
}

func (at *AuditTrail) GenerateComplianceReport(startTime, endTime time.Time) (*ComplianceReport, error) {
	filter := AuditFilter{
		StartTime: startTime,
		EndTime:   endTime,
	}

	entries, err := at.storage.List(filter)
	if err != nil {
		return nil, fmt.Errorf("failed to list entries: %w", err)
	}

	totalCount := int64(len(entries))
	successCount := int64(0)
	highSeverityCount := int64(0)
	var violations int64

	for _, entry := range entries {
		if entry.Status == StatusSuccess {
			successCount++
		}
		if entry.Severity == SeverityCritical || entry.Severity == SeverityError {
			highSeverityCount++
		}
		if entry.Metadata != nil {
			if _, ok := entry.Metadata["alertTriggered"]; ok {
				violations++
			}
		}
	}

	successRate := 0.0
	if totalCount > 0 {
		successRate = float64(successCount) / float64(totalCount) * 100
	}

	findings := []string{}
	if highSeverityCount > 0 {
		findings = append(findings, fmt.Sprintf("High severity incidents: %d", highSeverityCount))
	}
	if violations > 0 {
		findings = append(findings, fmt.Sprintf("Policy violations: %d", violations))
	}
	if successRate < 95 {
		findings = append(findings, fmt.Sprintf("Success rate below 95%%: %.2f%%", successRate))
	}

	summary := "All compliance checks passed"
	if len(findings) > 0 {
		summary = fmt.Sprintf("%d finding(s) need attention", len(findings))
	}

	return &ComplianceReport{
		ReportID:        generateEntryID(),
		GeneratedAt:     time.Now(),
		PeriodStart:     startTime,
		PeriodEnd:       endTime,
		TotalEntries:    totalCount,
		PolicyViolations: violations,
		SuccessRate:     successRate,
		HighSeverityCount: highSeverityCount,
		Summary:         summary,
		Findings:        findings,
	}, nil
}

func (at *AuditTrail) VerifyIntegrity() (bool, error) {
	at.mu.RLock()
	defer at.mu.RUnlock()

	filter := AuditFilter{}
	entries, err := at.storage.List(filter)
	if err != nil {
		return false, err
	}

	previousHash := ""
	for _, entry := range entries {
		expectedHash := at.hasher(fmt.Sprintf("%s:%s:%s:%s:%s:%s",
			entry.ID, entry.Timestamp.Format(time.RFC3339), entry.ActorID,
			entry.Action, entry.ResourceType, entry.ResourceID))

		if entry.Hash != expectedHash {
			return false, nil
		}

		if entry.PreviousHash != previousHash {
			if previousHash == "" && entry.PreviousHash == "" {
			} else {
				return false, nil
			}
		}

		previousHash = entry.Hash
	}

	return true, nil
}

func (at *AuditTrail) Cleanup(before time.Time) (int64, error) {
	return at.storage.Cleanup(before)
}

func generateEntryID() string {
	timestamp := time.Now().Format("20060102150405.000")
	hash := sha256.Sum256([]byte(fmt.Sprintf("%s-%d", timestamp, time.Now().UnixNano())))
	return fmt.Sprintf("%s-%s", timestamp, hex.EncodeToString(hash[:8]))
}

func ValidateSeverity(severity string) bool {
	validSevities := map[string]bool{
		SeverityInfo:     true,
		SeverityWarning:  true,
		SeverityError:    true,
		SeverityCritical: true,
	}
	return validSevities[strings.ToLower(severity)]
}

func ValidateStatus(status string) bool {
	validStatuses := map[string]bool{
		StatusSuccess: true,
		StatusFailed:  true,
		StatusPending: true,
		StatusBlocked: true,
	}
	return validStatuses[strings.ToLower(status)]
}