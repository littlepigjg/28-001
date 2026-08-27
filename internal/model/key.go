package model

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
)

var (
	ErrKeyExpired       = errors.New("key is expired")
	ErrKeyRevoked       = errors.New("key is revoked")
	ErrKeyNotFound      = errors.New("key not found")
	ErrKeyUsageExceeded = errors.New("key usage limit exceeded")
	ErrKeyAlreadyExists = errors.New("key already exists")
	ErrInvalidKeyPolicy = errors.New("invalid key policy")
)

const (
	KeyRotationAuto   = "auto"
	KeyRotationManual = "manual"
	KeyRotationNever  = "never"

	UsageEncrypt   = "encrypt"
	UsageDecrypt   = "decrypt"
	UsageMask      = "mask"
	UsageReEncrypt = "re_encrypt"

	DefaultRotationDays = 90
	DefaultMaxUsage     = 100000
	DefaultWarnUsagePercent = 90
)

type KeyModel struct {
	mu sync.RWMutex
}

type KeyExtension struct {
	KeyID            string    `json:"keyId"`
	Name             string    `json:"name"`
	Algorithm        string    `json:"algorithm"`
	KeyType          string    `json:"keyType"`
	Status           string    `json:"status"`
	Version          int       `json:"version"`
	Description      string    `json:"description,omitempty"`
	Tag              string    `json:"tag,omitempty"`
	CreatedAt        time.Time `json:"createdAt"`
	UpdatedAt        time.Time `json:"updatedAt"`
	LastUsedAt       *time.Time `json:"lastUsedAt,omitempty"`
	UsageCount       int64     `json:"usageCount"`
	MaxUsage         int64     `json:"maxUsage"`
	FailedAttempts   int       `json:"failedAttempts"`
	SuccessRate      float64   `json:"successRate"`
	TotalOperations  int64     `json:"totalOperations"`
	SuccessCount     int64     `json:"successCount"`
	FailCount        int64     `json:"failCount"`
}

type KeyPolicy struct {
	KeyID              string        `json:"keyId"`
	RotationType       string        `json:"rotationType"`
	RotationDays       int           `json:"rotationDays"`
	MaxUsage           int64         `json:"maxUsage"`
	WarnUsagePercent   int           `json:"warnUsagePercent"`
	MinUsageForRevoke  int64         `json:"minUsageForRevoke"`
	AutoRevoke         bool          `json:"autoRevoke"`
	AllowConcurrentUse bool          `json:"allowConcurrentUse"`
	UsageCooldown      time.Duration `json:"usageCooldown"`
	Enabled            bool          `json:"enabled"`
}

type KeyUsageRecord struct {
	ID          string    `json:"id"`
	KeyID       string    `json:"keyId"`
	UsageType   string    `json:"usageType"`
	Timestamp   time.Time `json:"timestamp"`
	Success     bool      `json:"success"`
	DurationMs  int64     `json:"durationMs"`
	ErrorMessage string   `json:"errorMessage,omitempty"`
	UserID      string    `json:"userId,omitempty"`
	RequestID   string    `json:"requestId,omitempty"`
}

type KeyRotationInfo struct {
	PreviousKeyID  string    `json:"previousKeyId"`
	NewKeyID       string    `json:"newKeyId"`
	RotatedAt      time.Time `json:"rotatedAt"`
	RotationReason string    `json:"rotationReason"`
	KeyUsageBefore int64     `json:"keyUsageBefore"`
}

func NewKeyExtension(keyID, name, algorithm, keyType string) *KeyExtension {
	now := time.Now()
	return &KeyExtension{
		KeyID:           keyID,
		Name:            name,
		Algorithm:       algorithm,
		KeyType:         keyType,
		Status:          KeyStatusActive,
		Version:         1,
		CreatedAt:       now,
		UpdatedAt:       now,
		UsageCount:      0,
		MaxUsage:        DefaultMaxUsage,
		FailedAttempts:  0,
		SuccessRate:     1.0,
		TotalOperations: 0,
		SuccessCount:    0,
		FailCount:       0,
	}
}

func NewKeyPolicy(keyID string) *KeyPolicy {
	return &KeyPolicy{
		KeyID:              keyID,
		RotationType:       KeyRotationAuto,
		RotationDays:       DefaultRotationDays,
		MaxUsage:           DefaultMaxUsage,
		WarnUsagePercent:   DefaultWarnUsagePercent,
		MinUsageForRevoke:  0,
		AutoRevoke:         false,
		AllowConcurrentUse: true,
		UsageCooldown:      0,
		Enabled:            true,
	}
}

func (k *KeyExtension) IsActive() bool {
	return k.Status == KeyStatusActive
}

func (k *KeyExtension) IsExpired() bool {
	return k.Status == KeyStatusExpired
}

func (k *KeyExtension) IsRevoked() bool {
	return k.Status == KeyStatusRevoked
}

func (k *KeyExtension) IsDeprecated() bool {
	return k.Status == "deprecated"
}

func (k *KeyExtension) RecordUsage(success bool, duration time.Duration) {
	k.UsageCount++
	k.TotalOperations++

	if success {
		k.SuccessCount++
	} else {
		k.FailCount++
		k.FailedAttempts++
	}

	if k.TotalOperations > 0 {
		k.SuccessRate = float64(k.SuccessCount) / float64(k.TotalOperations)
	}

	now := time.Now()
	k.LastUsedAt = &now
	k.UpdatedAt = now
}

func (k *KeyExtension) CheckUsageLimit(policy *KeyPolicy) error {
	if policy == nil || !policy.Enabled {
		return nil
	}

	if k.UsageCount >= policy.MaxUsage {
		return fmt.Errorf("%w: key %s has reached usage limit %d/%d",
			ErrKeyUsageExceeded, k.KeyID, k.UsageCount, policy.MaxUsage)
	}
	return nil
}

func (k *KeyExtension) ShouldWarnUsage(policy *KeyPolicy) bool {
	if policy == nil || policy.MaxUsage <= 0 {
		return false
	}
	percent := float64(k.UsageCount) / float64(policy.MaxUsage) * 100
	return percent >= float64(policy.WarnUsagePercent)
}

func (k *KeyExtension) ShouldRotate(policy *KeyPolicy) bool {
	if policy == nil || policy.RotationType == KeyRotationNever {
		return false
	}

	if policy.RotationType == KeyRotationManual {
		return false
	}

	if policy.RotationDays <= 0 {
		return false
	}

	age := time.Since(k.CreatedAt)
	return age >= time.Duration(policy.RotationDays)*24*time.Hour
}

func (k *KeyExtension) ShouldRevoke(policy *KeyPolicy) bool {
	if policy == nil || !policy.AutoRevoke {
		return false
	}

	if k.IsExpired() || k.IsRevoked() {
		return false
	}

	if k.SuccessRate < 0.5 && k.TotalOperations >= 100 {
		return true
	}

	if k.FailedAttempts >= 10 {
		return true
	}

	return false
}

func (k *KeyExtension) MarkAsExpired() {
	k.Status = KeyStatusExpired
	k.UpdatedAt = time.Now()
}

func (k *KeyExtension) MarkAsRevoked() {
	k.Status = KeyStatusRevoked
	k.UpdatedAt = time.Now()
}

func (k *KeyExtension) MarkAsDeprecated() {
	k.Status = "deprecated"
	k.UpdatedAt = time.Now()
}

func (k *KeyExtension) Validate() error {
	if k.KeyID == "" {
		return errors.New("key ID cannot be empty")
	}
	if k.Name == "" {
		return errors.New("key name cannot be empty")
	}
	if k.Algorithm == "" {
		return errors.New("algorithm cannot be empty")
	}
	if k.MaxUsage < 0 {
		return fmt.Errorf("max usage cannot be negative: %d", k.MaxUsage)
	}
	if k.UsageCount < 0 {
		return fmt.Errorf("usage count cannot be negative: %d", k.UsageCount)
	}
	if k.SuccessRate < 0 || k.SuccessRate > 1 {
		return fmt.Errorf("success rate must be between 0 and 1: %f", k.SuccessRate)
	}
	return nil
}

func (k *KeyExtension) GetUsagePercent(policy *KeyPolicy) float64 {
	if policy == nil || policy.MaxUsage <= 0 {
		return 0
	}
	return float64(k.UsageCount) / float64(policy.MaxUsage) * 100
}

func (k *KeyExtension) GetAge() time.Duration {
	return time.Since(k.CreatedAt)
}

func (k *KeyExtension) UsageSummary() map[string]interface{} {
	return map[string]interface{}{
		"keyId":            k.KeyID,
		"totalOperations":  k.TotalOperations,
		"successCount":     k.SuccessCount,
		"failCount":        k.FailCount,
		"successRate":      k.SuccessRate,
		"usageCount":       k.UsageCount,
		"lastUsedAt":       k.LastUsedAt,
	}
}

func (p *KeyPolicy) Validate() error {
	if p.KeyID == "" {
		return errors.New("policy key ID cannot be empty")
	}
	switch p.RotationType {
	case KeyRotationAuto, KeyRotationManual, KeyRotationNever:
	default:
		return fmt.Errorf("invalid rotation type: %s", p.RotationType)
	}
	if p.RotationDays < 0 {
		return fmt.Errorf("rotation days cannot be negative: %d", p.RotationDays)
	}
	if p.MaxUsage < 0 {
		return fmt.Errorf("max usage cannot be negative: %d", p.MaxUsage)
	}
	if p.WarnUsagePercent < 0 || p.WarnUsagePercent > 100 {
		return fmt.Errorf("warn usage percent must be between 0 and 100: %d", p.WarnUsagePercent)
	}
	return nil
}

func (p *KeyPolicy) GetUsageResetDuration() time.Duration {
	return p.UsageCooldown
}

type KeyModelManager struct {
	mu    sync.RWMutex
	keys  map[string]*KeyExtension
	policies map[string]*KeyPolicy
}

func NewKeyModelManager() *KeyModelManager {
	return &KeyModelManager{
		keys:     make(map[string]*KeyExtension),
		policies: make(map[string]*KeyPolicy),
	}
}

func (km *KeyModelManager) RegisterKey(key *KeyExtension, policy *KeyPolicy) error {
	km.mu.Lock()
	defer km.mu.Unlock()

	if _, exists := km.keys[key.KeyID]; exists {
		return fmt.Errorf("%w: %s", ErrKeyAlreadyExists, key.KeyID)
	}

	if err := key.Validate(); err != nil {
		return err
	}

	km.keys[key.KeyID] = key
	if policy != nil {
		if err := policy.Validate(); err != nil {
			return err
		}
		km.policies[key.KeyID] = policy
	}

	return nil
}

func (km *KeyModelManager) RecordUsage(keyID string, usageType string, success bool, duration time.Duration) error {
	km.mu.Lock()
	defer km.mu.Unlock()

	key, exists := km.keys[keyID]
	if !exists {
		return fmt.Errorf("%w: %s", ErrKeyNotFound, keyID)
	}

	policy := km.policies[keyID]
	if err := key.CheckUsageLimit(policy); err != nil {
		return err
	}

	key.RecordUsage(success, duration)
	return nil
}

func (km *KeyModelManager) GetKey(keyID string) (*KeyExtension, error) {
	km.mu.RLock()
	defer km.mu.RUnlock()

	key, exists := km.keys[keyID]
	if !exists {
		return nil, fmt.Errorf("%w: %s", ErrKeyNotFound, keyID)
	}
	return key, nil
}

func (km *KeyModelManager) GetPolicy(keyID string) (*KeyPolicy, error) {
	km.mu.RLock()
	defer km.mu.RUnlock()

	policy, exists := km.policies[keyID]
	if !exists {
		return nil, fmt.Errorf("policy not found for key: %s", keyID)
	}
	return policy, nil
}

func (km *KeyModelManager) ListKeys(status string) []*KeyExtension {
	km.mu.RLock()
	defer km.mu.RUnlock()

	var result []*KeyExtension
	for _, key := range km.keys {
		if status == "" || key.Status == status {
			result = append(result, key)
		}
	}
	return result
}

func (km *KeyModelManager) CheckKeyStatus(keyID string) (active bool, err error) {
	km.mu.RLock()
	defer km.mu.RUnlock()

	key, exists := km.keys[keyID]
	if !exists {
		return false, fmt.Errorf("%w: %s", ErrKeyNotFound, keyID)
	}

	switch {
	case key.IsExpired():
		return false, ErrKeyExpired
	case key.IsRevoked():
		return false, ErrKeyRevoked
	}

	return key.IsActive(), nil
}

func (km *KeyModelManager) RotateKey(keyID string) (*KeyRotationInfo, error) {
	km.mu.Lock()
	defer km.mu.Unlock()

	key, exists := km.keys[keyID]
	if !exists {
		return nil, fmt.Errorf("%w: %s", ErrKeyNotFound, keyID)
	}

	key.MarkAsDeprecated()

	newKeyID := generateKeyID(key.Name)
	newKey := NewKeyExtension(newKeyID, key.Name, key.Algorithm, key.KeyType)
	newKey.Version = key.Version + 1
	newKey.Description = key.Description
	newKey.Tag = key.Tag

	if err := newKey.Validate(); err != nil {
		return nil, err
	}

	km.keys[newKeyID] = newKey

	if policy, exists := km.policies[keyID]; exists {
		newPolicy := *policy
		newPolicy.KeyID = newKeyID
		km.policies[newKeyID] = &newPolicy
	}

	return &KeyRotationInfo{
		PreviousKeyID:  keyID,
		NewKeyID:       newKeyID,
		RotatedAt:      time.Now(),
		RotationReason: "manual rotation",
		KeyUsageBefore: key.UsageCount,
	}, nil
}

func generateKeyID(name string) string {
	hash := sha256.Sum256([]byte(name + time.Now().String()))
	return hex.EncodeToString(hash[:16])
}

func ValidateAlgorithm(algorithm string) bool {
	validAlgorithms := map[string]bool{
		AlgorithmAES256CBC: true,
		AlgorithmAES256GCM: true,
		AlgorithmAES128CBC: true,
		AlgorithmAES128GCM: true,
	}
	return validAlgorithms[strings.ToUpper(algorithm)]
}