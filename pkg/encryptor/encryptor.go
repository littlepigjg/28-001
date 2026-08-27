package encryptor

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"sync"
	"time"

	"privacy-mask/pkg/crypto"
)

var (
	ErrEmptyKey          = errors.New("key cannot be empty")
	ErrEmptyPlaintext    = errors.New("plaintext cannot be empty")
	ErrEmptyCiphertext   = errors.New("ciphertext cannot be empty")
	ErrUnsupportedPolicy = errors.New("unsupported encryption policy")
	ErrPolicyViolation   = errors.New("encryption policy violation")
	ErrBatchFailed       = errors.New("batch encryption failed")
	ErrProgressCancelled = errors.New("batch operation cancelled")
)

const (
	PolicyNone       = "none"
	PolicyAES256GCM  = "aes-256-gcm"
	PolicyAES256CBC  = "aes-256-cbc"
	PolicyAES128GCM  = "aes-128-gcm"
	PolicyAES128CBC  = "aes-128-cbc"

	StatusPending    = "pending"
	StatusProcessing = "processing"
	StatusCompleted  = "completed"
	StatusFailed     = "failed"
	StatusCancelled  = "cancelled"
)

type EncryptionPolicy struct {
	Name       string `json:"name"`
	Algorithm  string `json:"algorithm"`
	KeySize    int    `json:"keySize"`
	MinEntropy int    `json:"minEntropy"`
	RequireAuth bool  `json:"requireAuth"`
	Enabled    bool   `json:"enabled"`
}

func DefaultPolicy() EncryptionPolicy {
	return EncryptionPolicy{
		Name:        "default",
		Algorithm:   crypto.ModeGCM,
		KeySize:     crypto.KeySizeAES256,
		MinEntropy:  128,
		RequireAuth: false,
		Enabled:     true,
	}
}

type EncryptResult struct {
	KeyID       string    `json:"keyId"`
	Algorithm   string    `json:"algorithm"`
	Policy      string    `json:"policy"`
	Ciphertext  string    `json:"ciphertext"`
	EncryptedAt time.Time `json:"encryptedAt"`
}

type DecryptResult struct {
	KeyID       string    `json:"keyId"`
	Algorithm   string    `json:"algorithm"`
	Plaintext   string    `json:"plaintext"`
	DecryptedAt time.Time `json:"decryptedAt"`
}

type ReEncryptResult struct {
	OldKeyID   string `json:"oldKeyId"`
	NewKeyID   string `json:"newKeyId"`
	ReEncrypted int   `json:"reEncrypted"`
	Failed     int   `json:"failed"`
	DurationMs int64  `json:"durationMs"`
}

type BatchProgress struct {
	Total     int     `json:"total"`
	Processed int     `json:"processed"`
	Succeeded int     `json:"succeeded"`
	Failed    int     `json:"failed"`
	Cancelled bool    `json:"cancelled"`
	Status    string  `json:"status"`
	Percent   float64 `json:"percent"`
}

func (bp *BatchProgress) Update(processed, succeeded, failed int) {
	bp.Processed = processed
	bp.Succeeded = succeeded
	bp.Failed = failed
	if bp.Total > 0 {
		bp.Percent = float64(processed) / float64(bp.Total) * 100
	}
	if bp.Cancelled {
		bp.Status = StatusCancelled
	} else if processed >= bp.Total {
		bp.Status = StatusCompleted
	} else {
		bp.Status = StatusProcessing
	}
}

type ProgressCallback func(progress BatchProgress)

type Encryptor struct {
	mu      sync.RWMutex
	policy  EncryptionPolicy
	engine  *crypto.Engine
	keySize int
}

func NewEncryptor() (*Encryptor, error) {
	policy := DefaultPolicy()
	engine, err := crypto.NewEngine(policy.Algorithm)
	if err != nil {
		return nil, fmt.Errorf("failed to create engine: %w", err)
	}
	if err := engine.SetKeySize(policy.KeySize); err != nil {
		return nil, fmt.Errorf("failed to set key size: %w", err)
	}
	return &Encryptor{
		policy:  policy,
		engine:  engine,
		keySize: policy.KeySize,
	}, nil
}

func NewEncryptorWithPolicy(policy EncryptionPolicy) (*Encryptor, error) {
	if !policy.Enabled {
		return nil, fmt.Errorf("%w: policy is disabled", ErrPolicyViolation)
	}
	engine, err := crypto.NewEngine(policy.Algorithm)
	if err != nil {
		return nil, fmt.Errorf("failed to create engine with policy %s: %w", policy.Name, err)
	}
	if err := engine.SetKeySize(policy.KeySize); err != nil {
		return nil, fmt.Errorf("failed to set key size: %w", err)
	}
	return &Encryptor{
		policy:  policy,
		engine:  engine,
		keySize: policy.KeySize,
	}, nil
}

func (e *Encryptor) Policy() EncryptionPolicy {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.policy
}

func (e *Encryptor) UpdatePolicy(policy EncryptionPolicy) error {
	e.mu.Lock()
	defer e.mu.Unlock()

	if !policy.Enabled {
		return fmt.Errorf("%w: cannot disable active policy", ErrPolicyViolation)
	}

	engine, err := crypto.NewEngine(policy.Algorithm)
	if err != nil {
		return fmt.Errorf("failed to create engine for new policy: %w", err)
	}
	if err := engine.SetKeySize(policy.KeySize); err != nil {
		return fmt.Errorf("failed to set key size for new policy: %w", err)
	}

	e.policy = policy
	e.engine = engine
	e.keySize = policy.KeySize
	return nil
}

func (e *Encryptor) ValidatePolicy() error {
	e.mu.RLock()
	defer e.mu.RUnlock()

	if !e.policy.Enabled {
		return fmt.Errorf("%w: policy is disabled", ErrPolicyViolation)
	}
	switch e.policy.Name {
	case PolicyNone, PolicyAES256GCM, PolicyAES256CBC, PolicyAES128GCM, PolicyAES128CBC:
	default:
		return fmt.Errorf("%w: unknown policy name %s", ErrUnsupportedPolicy, e.policy.Name)
	}
	if e.policy.KeySize <= 0 {
		return fmt.Errorf("%w: invalid key size %d", ErrPolicyViolation, e.policy.KeySize)
	}
	return nil
}

func (e *Encryptor) Encrypt(ctx context.Context, keyID string, plaintext string, key []byte) (*EncryptResult, error) {
	if err := e.ValidatePolicy(); err != nil {
		return nil, err
	}
	if keyID == "" {
		return nil, ErrEmptyKey
	}
	if plaintext == "" {
		return nil, ErrEmptyPlaintext
	}
	if len(key) == 0 {
		return nil, ErrEmptyKey
	}

	e.mu.RLock()
	defer e.mu.RUnlock()

	ciphertext, err := e.engine.Encrypt([]byte(plaintext), key)
	if err != nil {
		return nil, fmt.Errorf("encryption failed: %w", err)
	}

	return &EncryptResult{
		KeyID:       keyID,
		Algorithm:   e.policy.Algorithm,
		Policy:      e.policy.Name,
		Ciphertext:  ciphertext,
		EncryptedAt: time.Now(),
	}, nil
}

func (e *Encryptor) Decrypt(ctx context.Context, keyID string, ciphertext string, key []byte) (*DecryptResult, error) {
	if keyID == "" {
		return nil, ErrEmptyKey
	}
	if ciphertext == "" {
		return nil, ErrEmptyCiphertext
	}
	if len(key) == 0 {
		return nil, ErrEmptyKey
	}

	e.mu.RLock()
	defer e.mu.RUnlock()

	plaintext, err := e.engine.Decrypt(ciphertext, key)
	if err != nil {
		return nil, fmt.Errorf("decryption failed: %w", err)
	}

	return &DecryptResult{
		KeyID:       keyID,
		Algorithm:   e.policy.Algorithm,
		Plaintext:   string(plaintext),
		DecryptedAt: time.Now(),
	}, nil
}

type BatchItem struct {
	KeyID     string
	Plaintext string
	Key       []byte
}

type BatchItemResult struct {
	Index      int
	KeyID      string
	Ciphertext string
	Success    bool
	Error      string
}

func (e *Encryptor) EncryptBatch(ctx context.Context, items []BatchItem, progressCb ProgressCallback) ([]BatchItemResult, *BatchProgress, error) {
	if err := e.ValidatePolicy(); err != nil {
		return nil, nil, err
	}

	progress := &BatchProgress{
		Total:  len(items),
		Status: StatusPending,
	}
	results := make([]BatchItemResult, len(items))

	if progressCb != nil {
		progressCb(*progress)
	}

	for i, item := range items {
		select {
		case <-ctx.Done():
			progress.Cancelled = true
			progress.Update(i, 0, 0)
			if progressCb != nil {
				progressCb(*progress)
			}
			return results, progress, ctx.Err()
		default:
		}

		if item.Plaintext == "" {
			results[i] = BatchItemResult{
				Index:   i,
				KeyID:   item.KeyID,
				Success: false,
				Error:   ErrEmptyPlaintext.Error(),
			}
			progress.Update(i+1, progress.Succeeded, progress.Failed+1)
			if progressCb != nil {
				progressCb(*progress)
			}
			continue
		}

		result, err := e.Encrypt(ctx, item.KeyID, item.Plaintext, item.Key)
		if err != nil {
			results[i] = BatchItemResult{
				Index:   i,
				KeyID:   item.KeyID,
				Success: false,
				Error:   err.Error(),
			}
			progress.Update(i+1, progress.Succeeded, progress.Failed+1)
		} else {
			results[i] = BatchItemResult{
				Index:      i,
				KeyID:      item.KeyID,
				Ciphertext: result.Ciphertext,
				Success:    true,
			}
			progress.Update(i+1, progress.Succeeded+1, progress.Failed)
		}

		if progressCb != nil {
			progressCb(*progress)
		}
	}

	if progress.Status != StatusCancelled {
		progress.Status = StatusCompleted
	}
	if progressCb != nil {
		progressCb(*progress)
	}

	return results, progress, nil
}

func (e *Encryptor) DecryptBatch(ctx context.Context, items []BatchItem, progressCb ProgressCallback) ([]BatchItemResult, *BatchProgress, error) {
	progress := &BatchProgress{
		Total:  len(items),
		Status: StatusPending,
	}
	results := make([]BatchItemResult, len(items))

	if progressCb != nil {
		progressCb(*progress)
	}

	for i, item := range items {
		select {
		case <-ctx.Done():
			progress.Cancelled = true
			progress.Update(i, 0, 0)
			if progressCb != nil {
				progressCb(*progress)
			}
			return results, progress, ctx.Err()
		default:
		}

		if item.Plaintext == "" {
			results[i] = BatchItemResult{
				Index:   i,
				KeyID:   item.KeyID,
				Success: false,
				Error:   ErrEmptyCiphertext.Error(),
			}
			progress.Update(i+1, progress.Succeeded, progress.Failed+1)
			if progressCb != nil {
				progressCb(*progress)
			}
			continue
		}

		result, err := e.Decrypt(ctx, item.KeyID, item.Plaintext, item.Key)
		if err != nil {
			results[i] = BatchItemResult{
				Index:   i,
				KeyID:   item.KeyID,
				Success: false,
				Error:   err.Error(),
			}
			progress.Update(i+1, progress.Succeeded, progress.Failed+1)
		} else {
			results[i] = BatchItemResult{
				Index:      i,
				KeyID:      item.KeyID,
				Ciphertext: result.Plaintext,
				Success:    true,
			}
			progress.Update(i+1, progress.Succeeded+1, progress.Failed)
		}

		if progressCb != nil {
			progressCb(*progress)
		}
	}

	if progress.Status != StatusCancelled {
		progress.Status = StatusCompleted
	}
	if progressCb != nil {
		progressCb(*progress)
	}

	return results, progress, nil
}

type ReEncryptItem struct {
	KeyID       string
	OldKey      []byte
	NewKeyID    string
	NewKey      []byte
	OldCiphertext string
}

func (e *Encryptor) ReEncrypt(ctx context.Context, items []ReEncryptItem, progressCb ProgressCallback) (*ReEncryptResult, error) {
	startTime := time.Now()
	progress := &BatchProgress{
		Total:  len(items),
		Status: StatusPending,
	}
	reEncryptResult := &ReEncryptResult{}

	if progressCb != nil {
		progressCb(*progress)
	}

	for i, item := range items {
		select {
		case <-ctx.Done():
			progress.Cancelled = true
			reEncryptResult.DurationMs = time.Since(startTime).Milliseconds()
			if progressCb != nil {
				progressCb(*progress)
			}
			return reEncryptResult, ctx.Err()
		default:
		}

		if item.OldCiphertext == "" || item.KeyID == "" || item.NewKeyID == "" {
			reEncryptResult.Failed++
			progress.Update(i+1, reEncryptResult.ReEncrypted, reEncryptResult.Failed)
			if progressCb != nil {
				progressCb(*progress)
			}
			continue
		}

		plaintext, err := e.Decrypt(ctx, item.KeyID, item.OldCiphertext, item.OldKey)
		if err != nil {
			reEncryptResult.Failed++
			progress.Update(i+1, reEncryptResult.ReEncrypted, reEncryptResult.Failed)
			if progressCb != nil {
				progressCb(*progress)
			}
			continue
		}

		encrypted, err := e.Encrypt(ctx, item.NewKeyID, plaintext.Plaintext, item.NewKey)
		if err != nil {
			reEncryptResult.Failed++
			progress.Update(i+1, reEncryptResult.ReEncrypted, reEncryptResult.Failed)
			if progressCb != nil {
				progressCb(*progress)
			}
			continue
		}

		reEncryptResult.OldKeyID = item.KeyID
		reEncryptResult.NewKeyID = item.NewKeyID
		reEncryptResult.ReEncrypted++
		progress.Update(i+1, reEncryptResult.ReEncrypted, reEncryptResult.Failed)

		if progressCb != nil {
			progressCb(*progress)
		}

		_ = encrypted
	}

	if progress.Status != StatusCancelled {
		progress.Status = StatusCompleted
	}
	reEncryptResult.DurationMs = time.Since(startTime).Milliseconds()
	if progressCb != nil {
		progressCb(*progress)
	}

	return reEncryptResult, nil
}

func (e *Encryptor) KeyInfo() (keySize int, algorithm string) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.keySize, e.policy.Algorithm
}

func EncodeBase64(data string) string {
	return base64.StdEncoding.EncodeToString([]byte(data))
}

func DecodeBase64(encoded string) (string, error) {
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return "", fmt.Errorf("base64 decode failed: %w", err)
	}
	return string(data), nil
}