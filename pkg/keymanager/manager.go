package keymanager

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"sync"
	"time"
)

const (
	KeyStatusActive     = "active"
	KeyStatusDeprecated = "deprecated"
	KeyStatusExpired    = "expired"

	AlgorithmAES256 = "AES-256"
	AlgorithmAES128 = "AES-128"
	AlgorithmChaCha  = "ChaCha20"

	DefaultKeyLength = 32
	AES256KeyLength  = 32
	AES128KeyLength  = 16
	ChaChaKeyLength  = 32
)

type KeyManager interface {
	GenerateKey(name, description, algorithm string, tags []string) (*KeyEntry, error)
	LoadKey(id string) (*KeyEntry, error)
	SaveKey(entry *KeyEntry) error
	DeleteKey(id string) error
	ListKeys(filter string) ([]KeyEntry, error)
	RotateKey(id string) (*KeyEntry, *KeyEntry, error)
	GetActiveKey(name string) (*KeyEntry, error)
	SetKeyExpiry(id string, expiresAt time.Time) error
	ValidateKey(keyData, algorithm string) error
	GetStorageStats() StorageStats
	Backup() (string, error)
	Restore(backupPath string) error
	Close() error
}

type keyManager struct {
	storage *KeyStorage
	mu      sync.RWMutex
}

func NewKeyManager(storagePath string) (KeyManager, error) {
	storage, err := NewKeyStorage(storagePath)
	if err != nil {
		return nil, fmt.Errorf("failed to create key storage: %w", err)
	}

	return &keyManager{
		storage: storage,
	}, nil
}

func (km *keyManager) GenerateKey(name, description, algorithm string, tags []string) (*KeyEntry, error) {
	if name == "" {
		return nil, fmt.Errorf("key name cannot be empty")
	}

	if algorithm == "" {
		algorithm = AlgorithmAES256
	}

	keyLength, err := getKeyLength(algorithm)
	if err != nil {
		return nil, err
	}

	keyData, err := generateRandomKey(keyLength)
	if err != nil {
		return nil, fmt.Errorf("failed to generate key: %w", err)
	}

	id := generateKeyID(name)

	entry := &KeyEntry{
		ID:          id,
		Name:        name,
		Description: description,
		KeyData:     hex.EncodeToString(keyData),
		Algorithm:   algorithm,
		Version:     1,
		Status:      KeyStatusActive,
		CreatedAt:   time.Now(),
		UpdatedAt:   time.Now(),
		Tags:        tags,
		Metadata: map[string]string{
			"generator": "key-manager",
			"created_by": "system",
		},
	}

	if err := km.storage.Save(entry); err != nil {
		return nil, fmt.Errorf("failed to save generated key: %w", err)
	}

	return entry, nil
}

func (km *keyManager) LoadKey(id string) (*KeyEntry, error) {
	if id == "" {
		return nil, fmt.Errorf("key ID cannot be empty")
	}

	entry, err := km.storage.Get(id)
	if err != nil {
		return nil, fmt.Errorf("failed to load key: %w", err)
	}

	now := time.Now()
	if entry.ExpiresAt != nil && now.After(*entry.ExpiresAt) {
		entry.Status = KeyStatusExpired
		entry.UpdatedAt = now
		if err := km.storage.Save(entry); err != nil {
			return nil, fmt.Errorf("failed to update expired key status: %w", err)
		}
	}

	return entry, nil
}

func (km *keyManager) SaveKey(entry *KeyEntry) error {
	if entry == nil {
		return fmt.Errorf("key entry cannot be nil")
	}

	if err := km.ValidateKey(entry.KeyData, entry.Algorithm); err != nil {
		return fmt.Errorf("key validation failed: %w", err)
	}

	entry.UpdatedAt = time.Now()

	if err := km.storage.Save(entry); err != nil {
		return fmt.Errorf("failed to save key: %w", err)
	}

	return nil
}

func (km *keyManager) DeleteKey(id string) error {
	if id == "" {
		return fmt.Errorf("key ID cannot be empty")
	}

	if err := km.storage.Delete(id); err != nil {
		return fmt.Errorf("failed to delete key: %w", err)
	}

	return nil
}

func (km *keyManager) ListKeys(filter string) ([]KeyEntry, error) {
	keys, err := km.storage.List(filter)
	if err != nil {
		return nil, fmt.Errorf("failed to list keys: %w", err)
	}

	now := time.Now()
	hasExpired := false
	for i := range keys {
		if keys[i].ExpiresAt != nil && now.After(*keys[i].ExpiresAt) {
			if keys[i].Status != KeyStatusExpired {
				keys[i].Status = KeyStatusExpired
				keys[i].UpdatedAt = now
				hasExpired = true
			}
		}
	}

	if hasExpired {
		for _, k := range keys {
			if k.Status == KeyStatusExpired {
				km.storage.Save(&k)
			}
		}
	}

	return keys, nil
}

func (km *keyManager) RotateKey(id string) (*KeyEntry, *KeyEntry, error) {
	if id == "" {
		return nil, nil, fmt.Errorf("key ID cannot be empty")
	}

	oldKey, err := km.storage.Get(id)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to load key for rotation: %w", err)
	}

	now := time.Now()

	err = km.storage.UpdateStatus(id, KeyStatusDeprecated)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to deprecate old key: %w", err)
	}

	oldKey.Status = KeyStatusDeprecated
	oldKey.DeprecatedAt = &now

	newKey, err := km.GenerateKey(
		oldKey.Name,
		oldKey.Description,
		oldKey.Algorithm,
		oldKey.Tags,
	)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to generate new key during rotation: %w", err)
	}

	newKey.Version = oldKey.Version + 1
	newKey.Metadata = oldKey.Metadata
	if newKey.Metadata == nil {
		newKey.Metadata = make(map[string]string)
	}
	newKey.Metadata["rotated_from"] = id
	newKey.Metadata["rotated_at"] = now.Format(time.RFC3339)

	if err := km.storage.Save(newKey); err != nil {
		return nil, nil, fmt.Errorf("failed to save new rotated key: %w", err)
	}

	return oldKey, newKey, nil
}

func (km *keyManager) GetActiveKey(name string) (*KeyEntry, error) {
	if name == "" {
		return nil, fmt.Errorf("key name cannot be empty")
	}

	keys, err := km.storage.List(KeyStatusActive)
	if err != nil {
		return nil, fmt.Errorf("failed to list active keys: %w", err)
	}

	now := time.Now()
	for i := range keys {
		if keys[i].Name == name {
			if keys[i].ExpiresAt != nil && now.After(*keys[i].ExpiresAt) {
				continue
			}
			return &keys[i], nil
		}
	}

	return nil, fmt.Errorf("no active key found for name: %s", name)
}

func (km *keyManager) SetKeyExpiry(id string, expiresAt time.Time) error {
	if id == "" {
		return fmt.Errorf("key ID cannot be empty")
	}

	if expiresAt.IsZero() {
		return fmt.Errorf("expiry time cannot be zero")
	}

	entry, err := km.storage.Get(id)
	if err != nil {
		return fmt.Errorf("failed to load key: %w", err)
	}

	entry.ExpiresAt = &expiresAt
	entry.UpdatedAt = time.Now()

	if err := km.storage.Save(entry); err != nil {
		return fmt.Errorf("failed to save key expiry: %w", err)
	}

	return nil
}

func (km *keyManager) ValidateKey(keyData, algorithm string) error {
	if keyData == "" {
		return fmt.Errorf("key data cannot be empty")
	}

	keyLength, err := getKeyLength(algorithm)
	if err != nil {
		return err
	}

	decoded, err := hex.DecodeString(keyData)
	if err != nil {
		return fmt.Errorf("key data is not valid hex: %w", err)
	}

	if len(decoded) != keyLength {
		return fmt.Errorf("key length mismatch: expected %d bytes, got %d bytes", keyLength, len(decoded))
	}

	return nil
}

func (km *keyManager) GetStorageStats() StorageStats {
	return km.storage.GetStats()
}

func (km *keyManager) Backup() (string, error) {
	return km.storage.Backup()
}

func (km *keyManager) Restore(backupPath string) error {
	return km.storage.Restore(backupPath)
}

func (km *keyManager) Close() error {
	return km.storage.Close()
}

func generateRandomKey(length int) ([]byte, error) {
	key := make([]byte, length)
	_, err := rand.Read(key)
	if err != nil {
		return nil, fmt.Errorf("failed to generate random key: %w", err)
	}
	return key, nil
}

func generateKeyID(name string) string {
	hash := sha256.Sum256([]byte(name + time.Now().String()))
	return hex.EncodeToString(hash[:12])
}

func getKeyLength(algorithm string) (int, error) {
	switch strings.ToUpper(algorithm) {
	case AlgorithmAES256:
		return AES256KeyLength, nil
	case AlgorithmAES128:
		return AES128KeyLength, nil
	case AlgorithmChaCha:
		return ChaChaKeyLength, nil
	default:
		return 0, fmt.Errorf("unsupported algorithm: %s", algorithm)
	}
}

func (km *keyManager) ListBackups() ([]string, error) {
	return km.storage.ListBackups()
}

func (km *keyManager) ImportKey(data []byte) error {
	return km.storage.Import(data)
}

func (km *keyManager) ExportKeys() ([]byte, error) {
	return km.storage.Export()
}

func (km *keyManager) FindByTag(tag string) ([]KeyEntry, error) {
	return km.storage.FindByTag(tag)
}

func (km *keyManager) Sync() error {
	return km.storage.Sync()
}