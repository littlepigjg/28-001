package service

import (
	"context"
	"encoding/hex"
	"fmt"
	"strings"
	"sync"
	"time"

	"privacy-mask/internal/model"
	"privacy-mask/internal/store"
	"privacy-mask/pkg/crypto"
	"privacy-mask/pkg/keymanager"
	"privacy-mask/pkg/logger"
)

type CryptoService struct {
	mu         sync.RWMutex
	engine     *crypto.Engine
	keyMgr     keymanager.KeyManager
	logStore   store.LogStore
	logger     *logger.Logger
	engineMap  map[string]*crypto.Engine
}

func NewCryptoService(
	engine *crypto.Engine,
	keyMgr keymanager.KeyManager,
	ls store.LogStore,
	log *logger.Logger,
) *CryptoService {
	cs := &CryptoService{
		engine:   engine,
		keyMgr:   keyMgr,
		logStore: ls,
		logger:   log,
		engineMap: map[string]*crypto.Engine{
			"cbc": crypto.NewCBCEngine(),
			"gcm": crypto.NewGCMEngine(),
		},
	}
	return cs
}

func (s *CryptoService) Encrypt(ctx context.Context, plaintext string, keyID string, algorithm string) (model.EncryptResponse, error) {
	startTime := time.Now()
	opLog := model.NewOperationLog("system", "system", model.OperationEncrypt)
	defer s.logOperation(opLog, startTime)

	if err := ctx.Err(); err != nil {
		opLog.Complete(0, err)
		return model.EncryptResponse{}, fmt.Errorf("context cancelled: %w", err)
	}

	if plaintext == "" {
		opLog.Complete(0, fmt.Errorf("plaintext cannot be empty"))
		return model.EncryptResponse{}, fmt.Errorf("plaintext cannot be empty")
	}

	if keyID == "" {
		opLog.Complete(0, fmt.Errorf("key id cannot be empty"))
		return model.EncryptResponse{}, fmt.Errorf("key id cannot be empty")
	}

	keyEntry, err := s.keyMgr.LoadKey(keyID)
	if err != nil {
		opLog.Complete(0, fmt.Errorf("failed to load key: %w", err))
		return model.EncryptResponse{}, fmt.Errorf("failed to load key: %w", err)
	}

	if keyEntry.Status == keymanager.KeyStatusExpired || keyEntry.Status == keymanager.KeyStatusDeprecated {
		opLog.Complete(0, fmt.Errorf("key %s is not active (status: %s)", keyID, keyEntry.Status))
		return model.EncryptResponse{}, fmt.Errorf("key %s is not active (status: %s)", keyID, keyEntry.Status)
	}

	keyBytes, err := hex.DecodeString(keyEntry.KeyData)
	if err != nil {
		opLog.Complete(0, fmt.Errorf("failed to decode key data: %w", err))
		return model.EncryptResponse{}, fmt.Errorf("failed to decode key data: %w", err)
	}

	engine := s.resolveEngine(algorithm)
	if engine == nil {
		engine = s.engine
	}

	ciphertext, err := engine.Encrypt([]byte(plaintext), keyBytes)
	if err != nil {
		opLog.Complete(0, fmt.Errorf("encryption failed: %w", err))
		return model.EncryptResponse{}, fmt.Errorf("encryption failed: %w", err)
	}

	resp := model.EncryptResponse{
		Ciphertext:  ciphertext,
		KeyID:       keyID,
		Algorithm:   s.mapAlgorithmName(keyEntry.Algorithm),
		EncryptedAt: time.Now(),
	}

	opLog.Complete(1, nil)
	return resp, nil
}

func (s *CryptoService) Decrypt(ctx context.Context, ciphertext string, keyID string, algorithm string) (model.DecryptResponse, error) {
	startTime := time.Now()
	opLog := model.NewOperationLog("system", "system", model.OperationDecrypt)
	defer s.logOperation(opLog, startTime)

	if err := ctx.Err(); err != nil {
		opLog.Complete(0, err)
		return model.DecryptResponse{}, fmt.Errorf("context cancelled: %w", err)
	}

	if ciphertext == "" {
		opLog.Complete(0, fmt.Errorf("ciphertext cannot be empty"))
		return model.DecryptResponse{}, fmt.Errorf("ciphertext cannot be empty")
	}

	if keyID == "" {
		opLog.Complete(0, fmt.Errorf("key id cannot be empty"))
		return model.DecryptResponse{}, fmt.Errorf("key id cannot be empty")
	}

	keyEntry, err := s.keyMgr.LoadKey(keyID)
	if err != nil {
		opLog.Complete(0, fmt.Errorf("failed to load key: %w", err))
		return model.DecryptResponse{}, fmt.Errorf("failed to load key: %w", err)
	}

	keyBytes, err := hex.DecodeString(keyEntry.KeyData)
	if err != nil {
		opLog.Complete(0, fmt.Errorf("failed to decode key data: %w", err))
		return model.DecryptResponse{}, fmt.Errorf("failed to decode key data: %w", err)
	}

	engine := s.resolveEngine(algorithm)
	if engine == nil {
		engine = s.engine
	}

	plaintextBytes, err := engine.Decrypt(ciphertext, keyBytes)
	if err != nil {
		opLog.Complete(0, fmt.Errorf("decryption failed: %w", err))
		return model.DecryptResponse{}, fmt.Errorf("decryption failed: %w", err)
	}

	resp := model.DecryptResponse{
		Plaintext:  string(plaintextBytes),
		KeyID:      keyID,
		Algorithm:  s.mapAlgorithmName(keyEntry.Algorithm),
		DecryptedAt: time.Now(),
	}

	opLog.Complete(1, nil)
	return resp, nil
}

func (s *CryptoService) BatchEncrypt(ctx context.Context, data []string, keyID string) ([]string, error) {
	startTime := time.Now()
	opLog := model.NewOperationLog("system", "system", model.OperationEncrypt)
	defer s.logOperation(opLog, startTime)

	if err := ctx.Err(); err != nil {
		opLog.Complete(0, err)
		return nil, fmt.Errorf("context cancelled: %w", err)
	}

	if len(data) == 0 {
		opLog.Complete(0, fmt.Errorf("no data to encrypt"))
		return nil, fmt.Errorf("no data to encrypt")
	}

	if keyID == "" {
		opLog.Complete(0, fmt.Errorf("key id cannot be empty"))
		return nil, fmt.Errorf("key id cannot be empty")
	}

	keyEntry, err := s.keyMgr.LoadKey(keyID)
	if err != nil {
		opLog.Complete(0, fmt.Errorf("failed to load key: %w", err))
		return nil, fmt.Errorf("failed to load key: %w", err)
	}

	if keyEntry.Status == keymanager.KeyStatusExpired || keyEntry.Status == keymanager.KeyStatusDeprecated {
		opLog.Complete(0, fmt.Errorf("key %s is not active (status: %s)", keyID, keyEntry.Status))
		return nil, fmt.Errorf("key %s is not active", keyID)
	}

	keyBytes, err := hex.DecodeString(keyEntry.KeyData)
	if err != nil {
		opLog.Complete(0, fmt.Errorf("failed to decode key data: %w", err))
		return nil, fmt.Errorf("failed to decode key data: %w", err)
	}

	results := make([]string, len(data))
	successCount := 0
	failureCount := 0

	for i, item := range data {
		select {
		case <-ctx.Done():
			opLog.Complete(successCount+failureCount, ctx.Err())
			return nil, ctx.Err()
		default:
		}

		if item == "" {
			results[i] = item
			continue
		}

		ciphertext, err := s.engine.Encrypt([]byte(item), keyBytes)
		if err != nil {
			results[i] = item
			failureCount++
			s.logger.Warnf("batch encrypt item %d failed: %v", i, err)
		} else {
			results[i] = ciphertext
			successCount++
		}
	}

	opLog.CompletePartial(successCount, failureCount, nil)
	return results, nil
}

func (s *CryptoService) GenerateKey(ctx context.Context, algorithm string, description string, tag string) (*keymanager.KeyEntry, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("context cancelled: %w", err)
	}

	if algorithm == "" {
		algorithm = keymanager.AlgorithmAES256
	}

	name := fmt.Sprintf("key-%s-%d", algorithm, time.Now().UnixNano())

	var tags []string
	if tag != "" {
		tags = append(tags, tag)
	}

	entry, err := s.keyMgr.GenerateKey(name, description, algorithm, tags)
	if err != nil {
		return nil, fmt.Errorf("failed to generate key: %w", err)
	}

	s.logger.Infof("key generated: %s (algorithm: %s)", entry.ID, entry.Algorithm)
	return entry, nil
}

func (s *CryptoService) RotateKey(ctx context.Context, keyID string) (*keymanager.KeyEntry, *keymanager.KeyEntry, error) {
	if err := ctx.Err(); err != nil {
		return nil, nil, fmt.Errorf("context cancelled: %w", err)
	}

	if keyID == "" {
		return nil, nil, fmt.Errorf("key id cannot be empty")
	}

	oldKey, newKey, err := s.keyMgr.RotateKey(keyID)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to rotate key: %w", err)
	}

	s.logger.Infof("key rotated: %s -> %s", keyID, newKey.ID)
	return oldKey, newKey, nil
}

func (s *CryptoService) DeleteKey(ctx context.Context, keyID string) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("context cancelled: %w", err)
	}

	if keyID == "" {
		return fmt.Errorf("key id cannot be empty")
	}

	if err := s.keyMgr.DeleteKey(keyID); err != nil {
		return fmt.Errorf("failed to delete key: %w", err)
	}

	s.logger.Infof("key deleted: %s", keyID)
	return nil
}

func (s *CryptoService) ListKeys(ctx context.Context, filter string) ([]keymanager.KeyEntry, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("context cancelled: %w", err)
	}

	keys, err := s.keyMgr.ListKeys(filter)
	if err != nil {
		return nil, fmt.Errorf("failed to list keys: %w", err)
	}

	return keys, nil
}

func (s *CryptoService) GetKey(ctx context.Context, keyID string) (*keymanager.KeyEntry, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("context cancelled: %w", err)
	}

	if keyID == "" {
		return nil, fmt.Errorf("key id cannot be empty")
	}

	entry, err := s.keyMgr.LoadKey(keyID)
	if err != nil {
		return nil, fmt.Errorf("failed to load key: %w", err)
	}

	return entry, nil
}

func (s *CryptoService) resolveEngine(algorithm string) *crypto.Engine {
	if algorithm == "" {
		return nil
	}

	algoLower := strings.ToLower(algorithm)
	if engine, ok := s.engineMap[algoLower]; ok {
		return engine
	}

	if strings.Contains(algoLower, "cbc") {
		return s.engineMap["cbc"]
	}
	if strings.Contains(algoLower, "gcm") {
		return s.engineMap["gcm"]
	}

	return nil
}

func (s *CryptoService) mapAlgorithmName(internalAlgo string) string {
	mapping := map[string]string{
		keymanager.AlgorithmAES256: model.AlgorithmAES256GCM,
		keymanager.AlgorithmAES128: model.AlgorithmAES128GCM,
		keymanager.AlgorithmChaCha: "chacha20",
	}

	if mapped, ok := mapping[internalAlgo]; ok {
		return mapped
	}
	return internalAlgo
}

func (s *CryptoService) logOperation(opLog *model.OperationLog, startTime time.Time) {
	elapsed := time.Since(startTime)
	opLog.Duration = elapsed

	if err := s.logStore.Save(opLog); err != nil {
		s.logger.Errorf("failed to save operation log: %v", err)
	}
}