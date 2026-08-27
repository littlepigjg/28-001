package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
)

const (
	KeySizeAES256 = 32
	KeySizeAES192 = 24
	KeySizeAES128 = 16

	ModeCBC = "cbc"
	ModeGCM  = "gcm"
)

var (
	ErrInvalidKeySize   = errors.New("invalid key size: must be 16, 24, or 32 bytes")
	ErrEmptyPlaintext   = errors.New("plaintext cannot be empty")
	ErrEmptyCiphertext  = errors.New("ciphertext cannot be empty")
	ErrInvalidCiphertext = errors.New("invalid ciphertext length or format")
	ErrDecryptionFailed = errors.New("decryption failed: wrong key or corrupted data")
	ErrUnsupportedMode  = errors.New("unsupported encryption mode")
	ErrIVGeneration     = errors.New("failed to generate initialization vector")
	ErrCipherInit       = errors.New("failed to initialize cipher")
	ErrGCMNotConfigured = errors.New("GCM nonce size not configured")
)

type Engine struct {
	mode       string
	keySize    int
	aeadCipher cipher.AEAD
	blockCipher cipher.Block
}

func NewEngine(mode string) (*Engine, error) {
	switch mode {
	case ModeCBC, ModeGCM:
	default:
		return nil, fmt.Errorf("%w: %s", ErrUnsupportedMode, mode)
	}

	return &Engine{
		mode:    mode,
		keySize: KeySizeAES256,
	}, nil
}

func NewCBCEngine() *Engine {
	return &Engine{
		mode:    ModeCBC,
		keySize: KeySizeAES256,
	}
}

func NewGCMEngine() *Engine {
	return &Engine{
		mode:    ModeGCM,
		keySize: KeySizeAES256,
	}
}

func (e *Engine) SetKeySize(size int) error {
	if size != KeySizeAES128 && size != KeySizeAES192 && size != KeySizeAES256 {
		return ErrInvalidKeySize
	}
	e.keySize = size
	return nil
}

func (e *Engine) KeySize() int {
	return e.keySize
}

func (e *Engine) Mode() string {
	return e.mode
}

func GenerateKey(keySize int) ([]byte, error) {
	if keySize != KeySizeAES128 && keySize != KeySizeAES192 && keySize != KeySizeAES256 {
		return nil, ErrInvalidKeySize
	}
	key := make([]byte, keySize)
	if _, err := io.ReadFull(rand.Reader, key); err != nil {
		return nil, fmt.Errorf("failed to generate key: %w", err)
	}
	return key, nil
}

func GenerateKeyHex(keySize int) (string, error) {
	key, err := GenerateKey(keySize)
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(key), nil
}

func DecodeKey(hexKey string) ([]byte, error) {
	key, err := hex.DecodeString(hexKey)
	if err != nil {
		return nil, fmt.Errorf("failed to decode hex key: %w", err)
	}
	if len(key) != KeySizeAES128 && len(key) != KeySizeAES192 && len(key) != KeySizeAES256 {
		return nil, ErrInvalidKeySize
	}
	return key, nil
}

func ValidateKey(key []byte) error {
	if len(key) != KeySizeAES128 && len(key) != KeySizeAES192 && len(key) != KeySizeAES256 {
		return ErrInvalidKeySize
	}
	return nil
}

func (e *Engine) Encrypt(plaintext, key []byte) (string, error) {
	if err := ValidateKey(key); err != nil {
		return "", err
	}
	if len(plaintext) == 0 {
		return "", ErrEmptyPlaintext
	}

	switch e.mode {
	case ModeCBC:
		return e.encryptCBC(plaintext, key)
	case ModeGCM:
		return e.encryptGCM(plaintext, key)
	default:
		return "", fmt.Errorf("%w: %s", ErrUnsupportedMode, e.mode)
	}
}

func (e *Engine) EncryptToBytes(plaintext, key []byte) ([]byte, error) {
	if err := ValidateKey(key); err != nil {
		return nil, err
	}
	if len(plaintext) == 0 {
		return nil, ErrEmptyPlaintext
	}

	switch e.mode {
	case ModeCBC:
		return e.encryptCBCBytes(plaintext, key)
	case ModeGCM:
		return e.encryptGCMBytes(plaintext, key)
	default:
		return nil, fmt.Errorf("%w: %s", ErrUnsupportedMode, e.mode)
	}
}

func (e *Engine) Decrypt(ciphertext string, key []byte) ([]byte, error) {
	if err := ValidateKey(key); err != nil {
		return nil, err
	}
	if ciphertext == "" {
		return nil, ErrEmptyCiphertext
	}

	ct, err := hex.DecodeString(ciphertext)
	if err != nil {
		return nil, fmt.Errorf("%w: hex decode error: %v", ErrInvalidCiphertext, err)
	}
	if len(ct) == 0 {
		return nil, ErrEmptyCiphertext
	}

	switch e.mode {
	case ModeCBC:
		return e.decryptCBC(ct, key)
	case ModeGCM:
		return e.decryptGCM(ct, key)
	default:
		return nil, fmt.Errorf("%w: %s", ErrUnsupportedMode, e.mode)
	}
}

func (e *Engine) DecryptFromBytes(ciphertext, key []byte) ([]byte, error) {
	if err := ValidateKey(key); err != nil {
		return nil, err
	}
	if len(ciphertext) == 0 {
		return nil, ErrEmptyCiphertext
	}

	switch e.mode {
	case ModeCBC:
		return e.decryptCBC(ciphertext, key)
	case ModeGCM:
		return e.decryptGCM(ciphertext, key)
	default:
		return nil, fmt.Errorf("%w: %s", ErrUnsupportedMode, e.mode)
	}
}

func (e *Engine) encryptCBC(plaintext, key []byte) (string, error) {
	ciphertext, err := e.encryptCBCBytes(plaintext, key)
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(ciphertext), nil
}

func (e *Engine) encryptCBCBytes(plaintext, key []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrCipherInit, err)
	}

	padded := pkcs7Pad(plaintext, aes.BlockSize)

	iv := make([]byte, aes.BlockSize)
	if _, err := io.ReadFull(rand.Reader, iv); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrIVGeneration, err)
	}

	ciphertext := make([]byte, len(padded))
	mode := cipher.NewCBCEncrypter(block, iv)
	mode.CryptBlocks(ciphertext, padded)

	result := make([]byte, aes.BlockSize+len(ciphertext))
	copy(result[:aes.BlockSize], iv)
	copy(result[aes.BlockSize:], ciphertext)

	return result, nil
}

func (e *Engine) decryptCBC(ciphertext, key []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrCipherInit, err)
	}

	if len(ciphertext) < aes.BlockSize {
		return nil, ErrInvalidCiphertext
	}

	iv := ciphertext[:aes.BlockSize]
	encrypted := ciphertext[aes.BlockSize:]

	if len(encrypted) == 0 || len(encrypted)%aes.BlockSize != 0 {
		return nil, ErrInvalidCiphertext
	}

	plaintext := make([]byte, len(encrypted))
	mode := cipher.NewCBCDecrypter(block, iv)
	mode.CryptBlocks(plaintext, encrypted)

	plaintext, err = pkcs7Unpad(plaintext, aes.BlockSize)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrDecryptionFailed, err)
	}

	return plaintext, nil
}

func (e *Engine) encryptGCM(plaintext, key []byte) (string, error) {
	ciphertext, err := e.encryptGCMBytes(plaintext, key)
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(ciphertext), nil
}

func (e *Engine) encryptGCMBytes(plaintext, key []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrCipherInit, err)
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrCipherInit, err)
	}

	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrIVGeneration, err)
	}

	ciphertext := gcm.Seal(nonce, nonce, plaintext, nil)

	return ciphertext, nil
}

func (e *Engine) decryptGCM(ciphertext, key []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrCipherInit, err)
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrCipherInit, err)
	}

	nonceSize := gcm.NonceSize()
	if len(ciphertext) < nonceSize {
		return nil, ErrInvalidCiphertext
	}

	nonce := ciphertext[:nonceSize]
	encrypted := ciphertext[nonceSize:]

	plaintext, err := gcm.Open(nil, nonce, encrypted, nil)
	if err != nil {
		return nil, ErrDecryptionFailed
	}

	return plaintext, nil
}

func pkcs7Pad(data []byte, blockSize int) []byte {
	padding := blockSize - len(data)%blockSize
	padtext := bytes.Repeat([]byte{byte(padding)}, padding)
	return append(data, padtext...)
}

func pkcs7Unpad(data []byte, blockSize int) ([]byte, error) {
	if len(data) == 0 {
		return nil, errors.New("data is empty")
	}
	if len(data)%blockSize != 0 {
		return nil, errors.New("data is not a multiple of the block size")
	}

	padding := int(data[len(data)-1])
	if padding == 0 || padding > blockSize {
		return nil, errors.New("invalid padding size")
	}

	for i := len(data) - padding; i < len(data); i++ {
		if data[i] != byte(padding) {
			return nil, errors.New("invalid padding")
		}
	}

	return data[:len(data)-padding], nil
}

var bytes = struct {
	Repeat func([]byte, int) []byte
}{
	Repeat: func(b []byte, count int) []byte {
		if count <= 0 {
			return nil
		}
		result := make([]byte, len(b)*count)
		for i := 0; i < count; i++ {
			copy(result[i*len(b):(i+1)*len(b)], b)
		}
		return result
	},
}