package keymanager

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

type KeyEntry struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	KeyData     string    `json:"key_data"`
	Algorithm   string    `json:"algorithm"`
	Version     int       `json:"version"`
	Status      string    `json:"status"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
	DeprecatedAt *time.Time `json:"deprecated_at,omitempty"`
	ExpiresAt   *time.Time `json:"expires_at,omitempty"`
	Tags        []string  `json:"tags,omitempty"`
	Metadata    map[string]string `json:"metadata,omitempty"`
}

type KeyStorage struct {
	mu          sync.RWMutex
	filePath    string
	backupDir   string
	entries     map[string]*KeyEntry
	dirty       bool
	lastSync    time.Time
	maxBackups  int
}

type StorageStats struct {
	TotalKeys      int       `json:"total_keys"`
	ActiveKeys     int       `json:"active_keys"`
	DeprecatedKeys int       `json:"deprecated_keys"`
	LastSync       time.Time `json:"last_sync"`
	StoragePath    string    `json:"storage_path"`
	BackupCount    int       `json:"backup_count"`
	FileSize       int64     `json:"file_size"`
}

func NewKeyStorage(filePath string) (*KeyStorage, error) {
	if filePath == "" {
		return nil, fmt.Errorf("file path cannot be empty")
	}

	dir := filepath.Dir(filePath)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, fmt.Errorf("failed to create directory %s: %w", dir, err)
	}

	backupDir := filepath.Join(dir, "backups")
	if err := os.MkdirAll(backupDir, 0700); err != nil {
		return nil, fmt.Errorf("failed to create backup directory %s: %w", backupDir, err)
	}

	ks := &KeyStorage{
		filePath:   filePath,
		backupDir:  backupDir,
		entries:    make(map[string]*KeyEntry),
		maxBackups: 10,
	}

	if err := ks.load(); err != nil {
		if !os.IsNotExist(err) {
			return nil, fmt.Errorf("failed to load key storage: %w", err)
		}
	}

	return ks, nil
}

func (ks *KeyStorage) load() error {
	ks.mu.Lock()
	defer ks.mu.Unlock()

	data, err := os.ReadFile(ks.filePath)
	if err != nil {
		return err
	}

	if len(data) == 0 {
		ks.entries = make(map[string]*KeyEntry)
		return nil
	}

	var entries map[string]*KeyEntry
	if err := json.Unmarshal(data, &entries); err != nil {
		return fmt.Errorf("failed to unmarshal key storage data: %w", err)
	}

	if entries == nil {
		entries = make(map[string]*KeyEntry)
	}

	for id, entry := range entries {
		if entry != nil {
			ks.entries[id] = entry
		}
	}

	ks.lastSync = time.Now()
	ks.dirty = false
	return nil
}

func (ks *KeyStorage) Save(entry *KeyEntry) error {
	if entry == nil {
		return fmt.Errorf("entry cannot be nil")
	}
	if entry.ID == "" {
		return fmt.Errorf("entry ID cannot be empty")
	}

	ks.mu.Lock()
	defer ks.mu.Unlock()

	ks.entries[entry.ID] = entry
	ks.dirty = true
	ks.lastSync = time.Now()

	return ks.flush()
}

func (ks *KeyStorage) flush() error {
	if !ks.dirty {
		return nil
	}

	return ks.writeToDisk()
}

func (ks *KeyStorage) writeToDisk() error {
	data, err := json.MarshalIndent(ks.entries, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal key storage data: %w", err)
	}

	tmpPath := ks.filePath + ".tmp"
	if err := os.WriteFile(tmpPath, data, 0600); err != nil {
		return fmt.Errorf("failed to write temp file: %w", err)
	}

	if err := os.Chmod(tmpPath, 0600); err != nil {
		os.Remove(tmpPath)
		return fmt.Errorf("failed to set file permissions: %w", err)
	}

	if err := os.Rename(tmpPath, ks.filePath); err != nil {
		os.Remove(tmpPath)
		return fmt.Errorf("failed to rename temp file: %w", err)
	}

	ks.dirty = false
	return nil
}

func (ks *KeyStorage) Get(id string) (*KeyEntry, error) {
	ks.mu.RLock()
	defer ks.mu.RUnlock()

	entry, ok := ks.entries[id]
	if !ok {
		return nil, fmt.Errorf("key entry not found: %s", id)
	}

	return entry, nil
}

func (ks *KeyStorage) GetByName(name string) (*KeyEntry, error) {
	ks.mu.RLock()
	defer ks.mu.RUnlock()

	for _, entry := range ks.entries {
		if entry.Name == name {
			return entry, nil
		}
	}

	return nil, fmt.Errorf("key entry with name %s not found", name)
}

func (ks *KeyStorage) List(filter string) ([]KeyEntry, error) {
	ks.mu.RLock()
	defer ks.mu.RUnlock()

	var entries []KeyEntry
	for _, entry := range ks.entries {
		if filter == "" {
			entries = append(entries, *entry)
		} else if entry.Status == filter {
			entries = append(entries, *entry)
		}
	}

	sort.Slice(entries, func(i, j int) bool {
		return entries[i].UpdatedAt.After(entries[j].UpdatedAt)
	})

	return entries, nil
}

func (ks *KeyStorage) Delete(id string) error {
	ks.mu.Lock()
	defer ks.mu.Unlock()

	if _, ok := ks.entries[id]; !ok {
		return fmt.Errorf("key entry not found: %s", id)
	}

	delete(ks.entries, id)
	ks.dirty = true
	ks.lastSync = time.Now()

	return ks.writeToDisk()
}

func (ks *KeyStorage) UpdateStatus(id, status string) error {
	ks.mu.Lock()
	defer ks.mu.Unlock()

	entry, ok := ks.entries[id]
	if !ok {
		return fmt.Errorf("key entry not found: %s", id)
	}

	entry.Status = status
	entry.UpdatedAt = time.Now()

	if status == "deprecated" {
		now := time.Now()
		entry.DeprecatedAt = &now
	}

	ks.dirty = true
	return ks.writeToDisk()
}

func (ks *KeyStorage) UpdateVersion(id string) error {
	ks.mu.Lock()
	defer ks.mu.Unlock()

	entry, ok := ks.entries[id]
	if !ok {
		return fmt.Errorf("key entry not found: %s", id)
	}

	entry.Version++
	entry.UpdatedAt = time.Now()
	ks.dirty = true

	return ks.writeToDisk()
}

func (ks *KeyStorage) Backup() (string, error) {
	ks.mu.Lock()
	defer ks.mu.Unlock()

	timestamp := time.Now().Format("20060102_150405")
	backupPath := filepath.Join(ks.backupDir, fmt.Sprintf("backup_%s.json", timestamp))

	data, err := json.MarshalIndent(ks.entries, "", "  ")
	if err != nil {
		return "", fmt.Errorf("failed to marshal data for backup: %w", err)
	}

	if err := os.WriteFile(backupPath, data, 0600); err != nil {
		return "", fmt.Errorf("failed to write backup file: %w", err)
	}

	if err := os.Chmod(backupPath, 0600); err != nil {
		os.Remove(backupPath)
		return "", fmt.Errorf("failed to set backup file permissions: %w", err)
	}

	ks.pruneOldBackups()

	return backupPath, nil
}

func (ks *KeyStorage) pruneOldBackups() {
	entries, err := os.ReadDir(ks.backupDir)
	if err != nil {
		return
	}

	var backupFiles []string
	for _, e := range entries {
		if !e.IsDir() && filepath.Ext(e.Name()) == ".json" {
			backupFiles = append(backupFiles, filepath.Join(ks.backupDir, e.Name()))
		}
	}

	if len(backupFiles) <= ks.maxBackups {
		return
	}

	sort.Slice(backupFiles, func(i, j int) bool {
		infoI, errI := os.Stat(backupFiles[i])
		infoJ, errJ := os.Stat(backupFiles[j])
		if errI != nil || errJ != nil {
			return false
		}
		return infoI.ModTime().After(infoJ.ModTime())
	})

	for i := ks.maxBackups; i < len(backupFiles); i++ {
		os.Remove(backupFiles[i])
	}
}

func (ks *KeyStorage) Restore(backupPath string) error {
	ks.mu.Lock()
	defer ks.mu.Unlock()

	if _, err := os.Stat(backupPath); os.IsNotExist(err) {
		return fmt.Errorf("backup file not found: %s", backupPath)
	}

	data, err := os.ReadFile(backupPath)
	if err != nil {
		return fmt.Errorf("failed to read backup file: %w", err)
	}

	var entries map[string]*KeyEntry
	if err := json.Unmarshal(data, &entries); err != nil {
		return fmt.Errorf("failed to unmarshal backup data: %w", err)
	}

	if err := ks.writeToDiskSafe(data); err != nil {
		return err
	}

	ks.entries = make(map[string]*KeyEntry)
	for id, entry := range entries {
		if entry != nil {
			ks.entries[id] = entry
		}
	}

	ks.dirty = false
	ks.lastSync = time.Now()

	return nil
}

func (ks *KeyStorage) writeToDiskSafe(data []byte) error {
	tmpPath := ks.filePath + ".tmp"
	if err := os.WriteFile(tmpPath, data, 0600); err != nil {
		return fmt.Errorf("failed to write temp file: %w", err)
	}

	if err := os.Chmod(tmpPath, 0600); err != nil {
		os.Remove(tmpPath)
		return fmt.Errorf("failed to set file permissions: %w", err)
	}

	if err := os.Rename(tmpPath, ks.filePath); err != nil {
		os.Remove(tmpPath)
		return fmt.Errorf("failed to rename temp file: %w", err)
	}

	return nil
}

func (ks *KeyStorage) ListBackups() ([]string, error) {
	entries, err := os.ReadDir(ks.backupDir)
	if err != nil {
		return nil, fmt.Errorf("failed to list backup directory: %w", err)
	}

	var backups []string
	for _, e := range entries {
		if !e.IsDir() && filepath.Ext(e.Name()) == ".json" {
			backups = append(backups, filepath.Join(ks.backupDir, e.Name()))
		}
	}

	sort.Slice(backups, func(i, j int) bool {
		infoI, errI := os.Stat(backups[i])
		infoJ, errJ := os.Stat(backups[j])
		if errI != nil || errJ != nil {
			return false
		}
		return infoI.ModTime().After(infoJ.ModTime())
	})

	return backups, nil
}

func (ks *KeyStorage) GetStats() StorageStats {
	ks.mu.RLock()
	defer ks.mu.RUnlock()

	stats := StorageStats{
		TotalKeys:   len(ks.entries),
		LastSync:    ks.lastSync,
		StoragePath: ks.filePath,
	}

	for _, entry := range ks.entries {
		if entry.Status == "active" {
			stats.ActiveKeys++
		} else if entry.Status == "deprecated" {
			stats.DeprecatedKeys++
		}
	}

	info, err := os.Stat(ks.filePath)
	if err == nil {
		stats.FileSize = info.Size()
	}

	backups, err := os.ReadDir(ks.backupDir)
	if err == nil {
		for _, b := range backups {
			if !b.IsDir() && filepath.Ext(b.Name()) == ".json" {
				stats.BackupCount++
			}
		}
	}

	return stats
}

func (ks *KeyStorage) Sync() error {
	ks.mu.Lock()
	defer ks.mu.Unlock()

	ks.lastSync = time.Now()
	return ks.flush()
}

func (ks *KeyStorage) Close() error {
	ks.mu.Lock()
	defer ks.mu.Unlock()

	return ks.flush()
}

func (ks *KeyStorage) FindByTag(tag string) ([]KeyEntry, error) {
	ks.mu.RLock()
	defer ks.mu.RUnlock()

	var entries []KeyEntry
	for _, entry := range ks.entries {
		for _, t := range entry.Tags {
			if t == tag {
				entries = append(entries, *entry)
				break
			}
		}
	}

	return entries, nil
}

func (ks *KeyStorage) Export() ([]byte, error) {
	ks.mu.RLock()
	defer ks.mu.RUnlock()

	return json.MarshalIndent(ks.entries, "", "  ")
}

func (ks *KeyStorage) Import(data []byte) error {
	var entries map[string]*KeyEntry
	if err := json.Unmarshal(data, &entries); err != nil {
		return fmt.Errorf("failed to unmarshal import data: %w", err)
	}

	ks.mu.Lock()
	defer ks.mu.Unlock()

	for id, entry := range entries {
		if entry != nil {
			ks.entries[id] = entry
		}
	}

	ks.dirty = true
	ks.lastSync = time.Now()
	return ks.writeToDisk()
}