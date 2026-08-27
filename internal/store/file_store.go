package store

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"privacy-mask/internal/model"
)

type storedFile struct {
	Metadata *model.FileMetadata
	Data     []byte
}

type memoryFileStore struct {
	mu        sync.RWMutex
	files     map[string]*storedFile
	nameIndex map[string]string
	maxSize   int64
}

func NewMemoryFileStore(maxSize int64) FileStore {
	if maxSize <= 0 {
		maxSize = 100 * 1024 * 1024
	}
	return &memoryFileStore{
		files:     make(map[string]*storedFile),
		nameIndex: make(map[string]string),
		maxSize:   maxSize,
	}
}

func (s *memoryFileStore) SaveFile(metadata *model.FileMetadata, data []byte) error {
	if metadata == nil {
		return fmt.Errorf("metadata cannot be nil")
	}
	if metadata.FileID == "" {
		return fmt.Errorf("file id cannot be empty")
	}

	if int64(len(data)) > s.maxSize {
		return fmt.Errorf("file size %d exceeds maximum allowed %d", len(data), s.maxSize)
	}

	metadata.Hash = computeHash(data)
	if metadata.UploadedAt.IsZero() {
		metadata.UploadedAt = time.Now()
	}
	if metadata.ExpiresAt.IsZero() {
		metadata.ExpiresAt = metadata.UploadedAt.Add(24 * time.Hour)
	}
	metadata.Size = int64(len(data))

	s.mu.Lock()
	defer s.mu.Unlock()

	stored := &storedFile{
		Metadata: metadata,
		Data:     make([]byte, len(data)),
	}
	copy(stored.Data, data)

	s.files[metadata.FileID] = stored

	if metadata.Name != "" {
		s.nameIndex[metadata.Name] = metadata.FileID
	}

	return nil
}

func (s *memoryFileStore) GetFile(fileID string) (*model.FileMetadata, []byte, error) {
	if fileID == "" {
		return nil, nil, fmt.Errorf("file id cannot be empty")
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	stored, ok := s.files[fileID]
	if !ok {
		return nil, nil, fmt.Errorf("file not found: %s", fileID)
	}

	metadata := *stored.Metadata
	data := make([]byte, len(stored.Data))
	copy(data, stored.Data)

	return &metadata, data, nil
}

func (s *memoryFileStore) GetMetadata(fileID string) (*model.FileMetadata, error) {
	if fileID == "" {
		return nil, fmt.Errorf("file id cannot be empty")
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	stored, ok := s.files[fileID]
	if !ok {
		return nil, fmt.Errorf("file not found: %s", fileID)
	}

	metadata := *stored.Metadata
	return &metadata, nil
}

func (s *memoryFileStore) ListMetadata(userID string, page, pageSize int) ([]model.FileMetadata, int64, error) {
	if page < 1 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 20
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	var metadatas []model.FileMetadata
	for _, stored := range s.files {
		if userID != "" && stored.Metadata.UploadedBy != userID {
			continue
		}
		metadatas = append(metadatas, *stored.Metadata)
	}

	total := int64(len(metadatas))

	sort.Slice(metadatas, func(i, j int) bool {
		return metadatas[i].UploadedAt.After(metadatas[j].UploadedAt)
	})

	start := (page - 1) * pageSize
	if start >= len(metadatas) {
		return nil, total, nil
	}

	end := start + pageSize
	if end > len(metadatas) {
		end = len(metadatas)
	}

	return metadatas[start:end], total, nil
}

func (s *memoryFileStore) DeleteFile(fileID string) error {
	if fileID == "" {
		return fmt.Errorf("file id cannot be empty")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	stored, ok := s.files[fileID]
	if !ok {
		return fmt.Errorf("file not found: %s", fileID)
	}

	if stored.Metadata.Name != "" {
		delete(s.nameIndex, stored.Metadata.Name)
	}

	delete(s.files, fileID)
	return nil
}

func (s *memoryFileStore) CleanupExpired() (int64, error) {
	now := time.Now()
	count := int64(0)

	s.mu.Lock()
	defer s.mu.Unlock()

	for id, stored := range s.files {
		if now.After(stored.Metadata.ExpiresAt) {
			if stored.Metadata.Name != "" {
				delete(s.nameIndex, stored.Metadata.Name)
			}
			delete(s.files, id)
			count++
		}
	}

	return count, nil
}

func (s *memoryFileStore) ExportFile(fileID string) ([]byte, error) {
	if fileID == "" {
		return nil, fmt.Errorf("file id cannot be empty")
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	stored, ok := s.files[fileID]
	if !ok {
		return nil, fmt.Errorf("file not found: %s", fileID)
	}

	data := make([]byte, len(stored.Data))
	copy(data, stored.Data)

	return data, nil
}

func (s *memoryFileStore) UpdateMetadata(fileID string, updates map[string]interface{}) error {
	if fileID == "" {
		return fmt.Errorf("file id cannot be empty")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	stored, ok := s.files[fileID]
	if !ok {
		return fmt.Errorf("file not found: %s", fileID)
	}

	if name, ok := updates["name"].(string); ok {
		oldName := stored.Metadata.Name
		stored.Metadata.Name = name
		if oldName != "" && oldName != name {
			delete(s.nameIndex, oldName)
		}
		if name != "" {
			s.nameIndex[name] = fileID
		}
	}

	if expiresAt, ok := updates["expiresAt"].(time.Time); ok {
		stored.Metadata.ExpiresAt = expiresAt
	}

	if uploadedBy, ok := updates["uploadedBy"].(string); ok {
		stored.Metadata.UploadedBy = uploadedBy
	}

	if columns, ok := updates["columns"].([]string); ok {
		stored.Metadata.Columns = columns
	}

	if rowCount, ok := updates["rowCount"].(int); ok {
		stored.Metadata.RowCount = rowCount
	}

	return nil
}

func (s *memoryFileStore) Count() int64 {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return int64(len(s.files))
}

func (s *memoryFileStore) GetByName(name string) (*model.FileMetadata, error) {
	if name == "" {
		return nil, fmt.Errorf("name cannot be empty")
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	fileID, ok := s.nameIndex[name]
	if !ok {
		return nil, fmt.Errorf("file not found with name: %s", name)
	}

	stored, ok := s.files[fileID]
	if !ok {
		return nil, fmt.Errorf("file not found: %s", fileID)
	}

	metadata := *stored.Metadata
	return &metadata, nil
}

func (s *memoryFileStore) FindByNamePrefix(prefix string) ([]model.FileMetadata, error) {
	if prefix == "" {
		return nil, fmt.Errorf("prefix cannot be empty")
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	var results []model.FileMetadata
	lowerPrefix := strings.ToLower(prefix)
	for _, stored := range s.files {
		if strings.HasPrefix(strings.ToLower(stored.Metadata.Name), lowerPrefix) {
			results = append(results, *stored.Metadata)
		}
	}

	sort.Slice(results, func(i, j int) bool {
		return results[i].UploadedAt.After(results[j].UploadedAt)
	})

	return results, nil
}

func computeHash(data []byte) string {
	hash := sha256.Sum256(data)
	return hex.EncodeToString(hash[:])
}
