package crypto

import (
	"crypto/hmac"
	"crypto/md5"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"errors"
	"fmt"
)

var (
	ErrEmptyInput   = errors.New("input cannot be empty")
	ErrEmptyKey     = errors.New("key cannot be empty")
	ErrHashFailed   = errors.New("hash computation failed")
	ErrInvalidHash  = errors.New("invalid hash value")
)

func SHA256Hash(data []byte) ([]byte, error) {
	if len(data) == 0 {
		return nil, ErrEmptyInput
	}
	h := sha256.Sum256(data)
	return h[:], nil
}

func SHA256Hex(data []byte) (string, error) {
	hash, err := SHA256Hash(data)
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(hash), nil
}

func SHA256String(s string) (string, error) {
	if s == "" {
		return "", ErrEmptyInput
	}
	return SHA256Hex([]byte(s))
}

func SHA512Hash(data []byte) ([]byte, error) {
	if len(data) == 0 {
		return nil, ErrEmptyInput
	}
	h := sha512.Sum512(data)
	return h[:], nil
}

func SHA512Hex(data []byte) (string, error) {
	hash, err := SHA512Hash(data)
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(hash), nil
}

func MD5Hash(data []byte) ([]byte, error) {
	if len(data) == 0 {
		return nil, ErrEmptyInput
	}
	h := md5.Sum(data)
	return h[:], nil
}

func MD5Hex(data []byte) (string, error) {
	hash, err := MD5Hash(data)
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(hash), nil
}

func MD5String(s string) (string, error) {
	if s == "" {
		return "", ErrEmptyInput
	}
	return MD5Hex([]byte(s))
}

func HMACSHA256(data, key []byte) ([]byte, error) {
	if len(data) == 0 {
		return nil, ErrEmptyInput
	}
	if len(key) == 0 {
		return nil, ErrEmptyKey
	}
	h := hmac.New(sha256.New, key)
	if _, err := h.Write(data); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrHashFailed, err)
	}
	return h.Sum(nil), nil
}

func HMACSHA256Hex(data, key []byte) (string, error) {
	hash, err := HMACSHA256(data, key)
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(hash), nil
}

func HMACSHA256String(s, key string) (string, error) {
	if s == "" {
		return "", ErrEmptyInput
	}
	if key == "" {
		return "", ErrEmptyKey
	}
	return HMACSHA256Hex([]byte(s), []byte(key))
}

func HMACSHA512(data, key []byte) ([]byte, error) {
	if len(data) == 0 {
		return nil, ErrEmptyInput
	}
	if len(key) == 0 {
		return nil, ErrEmptyKey
	}
	h := hmac.New(sha512.New, key)
	if _, err := h.Write(data); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrHashFailed, err)
	}
	return h.Sum(nil), nil
}

func HMACSHA512Hex(data, key []byte) (string, error) {
	hash, err := HMACSHA512(data, key)
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(hash), nil
}

func HMACMD5(data, key []byte) ([]byte, error) {
	if len(data) == 0 {
		return nil, ErrEmptyInput
	}
	if len(key) == 0 {
		return nil, ErrEmptyKey
	}
	h := hmac.New(md5.New, key)
	if _, err := h.Write(data); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrHashFailed, err)
	}
	return h.Sum(nil), nil
}

func HMACMD5Hex(data, key []byte) (string, error) {
	hash, err := HMACMD5(data, key)
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(hash), nil
}

func VerifyHMACSHA256(data, key, expectedMAC []byte) (bool, error) {
	actual, err := HMACSHA256(data, key)
	if err != nil {
		return false, err
	}
	if len(actual) != len(expectedMAC) {
		return false, nil
	}
	return hmac.Equal(actual, expectedMAC), nil
}

func VerifyHMACSHA256Hex(data []byte, key []byte, expectedHex string) (bool, error) {
	expected, err := hex.DecodeString(expectedHex)
	if err != nil {
		return false, fmt.Errorf("%w: hex decode error: %v", ErrInvalidHash, err)
	}
	return VerifyHMACSHA256(data, key, expected)
}

func CompareHash(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	return constantTimeCompare([]byte(a), []byte(b))
}

func constantTimeCompare(a, b []byte) bool {
	if len(a) != len(b) {
		return false
	}
	var result byte
	for i := 0; i < len(a); i++ {
		result |= a[i] ^ b[i]
	}
	return result == 0
}

func DoubleSHA256(data []byte) ([]byte, error) {
	first, err := SHA256Hash(data)
	if err != nil {
		return nil, err
	}
	return SHA256Hash(first)
}

func DoubleSHA256Hex(data []byte) (string, error) {
	hash, err := DoubleSHA256(data)
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(hash), nil
}