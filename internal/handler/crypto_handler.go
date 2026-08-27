package handler

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"privacy-mask/internal/model"
	"privacy-mask/internal/service"
	"privacy-mask/pkg/keymanager"
	"privacy-mask/pkg/logger"
	"privacy-mask/pkg/response"
)

type CryptoHandler struct {
	cryptoService *service.CryptoService
	logger        *logger.Logger
}

func NewCryptoHandler(cs *service.CryptoService, log *logger.Logger) *CryptoHandler {
	return &CryptoHandler{
		cryptoService: cs,
		logger:        log,
	}
}

func (h *CryptoHandler) Encrypt(w http.ResponseWriter, r *http.Request) {
	var req model.EncryptRequest
	if err := response.ReadRequestBody(r, &req); err != nil {
		h.logger.Warnf("invalid encrypt request body: %v", err)
		response.HTTPError(w, err)
		return
	}

	if req.Plaintext == "" {
		response.HTTPError(w, response.NewBadRequestError("plaintext field is required and cannot be empty"))
		return
	}

	if req.KeyID == "" {
		response.HTTPError(w, response.NewBadRequestError("keyId field is required and cannot be empty"))
		return
	}

	ctx := r.Context()
	if err := ctx.Err(); err != nil {
		response.HTTPError(w, response.WrapError(response.CodeInternalError, err))
		return
	}

	clientIP := getClientIP(r)
	requestID, _ := ctx.Value("requestID").(string)

	result, err := h.cryptoService.Encrypt(ctx, req.Plaintext, req.KeyID, req.Algorithm)
	if err != nil {
		h.logger.Errorf("encrypt operation failed: %v, requestID=%s, ip=%s", err, requestID, clientIP)
		response.HTTPError(w, response.WrapError(response.CodeEncryptionError, err))
		return
	}

	response.HTTPResponse(w, response.SuccessResponse(result))
}

func (h *CryptoHandler) Decrypt(w http.ResponseWriter, r *http.Request) {
	var req model.DecryptRequest
	if err := response.ReadRequestBody(r, &req); err != nil {
		h.logger.Warnf("invalid decrypt request body: %v", err)
		response.HTTPError(w, err)
		return
	}

	if req.Ciphertext == "" {
		response.HTTPError(w, response.NewBadRequestError("ciphertext field is required and cannot be empty"))
		return
	}

	if req.KeyID == "" {
		response.HTTPError(w, response.NewBadRequestError("keyId field is required and cannot be empty"))
		return
	}

	ctx := r.Context()
	if err := ctx.Err(); err != nil {
		response.HTTPError(w, response.WrapError(response.CodeInternalError, err))
		return
	}

	clientIP := getClientIP(r)
	requestID, _ := ctx.Value("requestID").(string)

	result, err := h.cryptoService.Decrypt(ctx, req.Ciphertext, req.KeyID, req.Algorithm)
	if err != nil {
		h.logger.Errorf("decrypt operation failed: %v, requestID=%s, ip=%s", err, requestID, clientIP)
		response.HTTPError(w, response.WrapError(response.CodeDecryptionError, err))
		return
	}

	response.HTTPResponse(w, response.SuccessResponse(result))
}

func (h *CryptoHandler) GenerateKey(w http.ResponseWriter, r *http.Request) {
	var req model.KeyGenerateRequest
	if err := response.ReadRequestBody(r, &req); err != nil {
		h.logger.Warnf("invalid generate key request body: %v", err)
		response.HTTPError(w, err)
		return
	}

	if req.Algorithm == "" {
		req.Algorithm = keymanager.AlgorithmAES256
	}

	ctx := r.Context()
	if err := ctx.Err(); err != nil {
		response.HTTPError(w, response.WrapError(response.CodeInternalError, err))
		return
	}

	clientIP := getClientIP(r)

	entry, err := h.cryptoService.GenerateKey(ctx, req.Algorithm, req.Description, req.Tag)
	if err != nil {
		h.logger.Errorf("key generation failed: %v, ip=%s", err, clientIP)
		response.HTTPError(w, response.WrapError(response.CodeInternalError, err))
		return
	}

	info := convertKeyEntryToInfo(entry)
	response.HTTPResponse(w, response.SuccessResponse(info))
}

func (h *CryptoHandler) ListKeys(w http.ResponseWriter, r *http.Request) {
	filter := r.URL.Query().Get("filter")

	ctx := r.Context()
	if err := ctx.Err(); err != nil {
		response.HTTPError(w, response.WrapError(response.CodeInternalError, err))
		return
	}

	keys, err := h.cryptoService.ListKeys(ctx, filter)
	if err != nil {
		h.logger.Errorf("list keys failed: %v", err)
		response.HTTPError(w, response.WrapError(response.CodeInternalError, err))
		return
	}

	infos := make([]model.KeyInfo, 0, len(keys))
	for _, key := range keys {
		infos = append(infos, convertKeyEntryToInfo(&key))
	}

	page, pageSize := response.ParsePagination(r)
	response.HTTPPaginatedResponse(w, response.NewPaginatedResponse(infos, int64(len(infos)), page, pageSize))
}

func (h *CryptoHandler) GetKey(w http.ResponseWriter, r *http.Request) {
	keyID := extractPathParam(r.URL.Path, "keys")
	if keyID == "" {
		response.HTTPError(w, response.NewBadRequestError("key ID is required in path"))
		return
	}

	ctx := r.Context()
	if err := ctx.Err(); err != nil {
		response.HTTPError(w, response.WrapError(response.CodeInternalError, err))
		return
	}

	entry, err := h.cryptoService.GetKey(ctx, keyID)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			response.HTTPError(w, response.NewNotFoundError(fmt.Sprintf("key not found: %s", keyID)))
		} else {
			h.logger.Errorf("get key failed: %v", err)
			response.HTTPError(w, response.WrapError(response.CodeInternalError, err))
		}
		return
	}

	info := convertKeyEntryToInfo(entry)
	response.HTTPResponse(w, response.SuccessResponse(info))
}

func (h *CryptoHandler) RotateKey(w http.ResponseWriter, r *http.Request) {
	keyID := extractPathParam(r.URL.Path, "keys")
	if keyID == "" {
		response.HTTPError(w, response.NewBadRequestError("key ID is required in path"))
		return
	}

	var req model.KeyRotateRequest
	if err := response.ReadRequestBody(r, &req); err != nil {
		h.logger.Warnf("invalid rotate key request body: %v", err)
		response.HTTPError(w, err)
		return
	}

	ctx := r.Context()
	if err := ctx.Err(); err != nil {
		response.HTTPError(w, response.WrapError(response.CodeInternalError, err))
		return
	}

	oldKey, newKey, err := h.cryptoService.RotateKey(ctx, keyID)
	if err != nil {
		h.logger.Errorf("key rotation failed: %v", err)
		response.HTTPError(w, response.WrapError(response.CodeInternalError, err))
		return
	}

	result := map[string]interface{}{
		"oldKey": convertKeyEntryToInfo(oldKey),
		"newKey": convertKeyEntryToInfo(newKey),
	}

	response.HTTPResponse(w, response.SuccessResponse(result))
}

func (h *CryptoHandler) DeleteKey(w http.ResponseWriter, r *http.Request) {
	keyID := extractPathParam(r.URL.Path, "keys")
	if keyID == "" {
		response.HTTPError(w, response.NewBadRequestError("key ID is required in path"))
		return
	}

	ctx := r.Context()
	if err := ctx.Err(); err != nil {
		response.HTTPError(w, response.WrapError(response.CodeInternalError, err))
		return
	}

	if err := h.cryptoService.DeleteKey(ctx, keyID); err != nil {
		if strings.Contains(err.Error(), "not found") {
			response.HTTPError(w, response.NewNotFoundError(fmt.Sprintf("key not found: %s", keyID)))
		} else {
			h.logger.Errorf("delete key failed: %v", err)
			response.HTTPError(w, response.WrapError(response.CodeInternalError, err))
		}
		return
	}

	response.HTTPResponse(w, response.SuccessResponse(map[string]interface{}{
		"id":      keyID,
		"message": "key deleted successfully",
	}))
}

func convertKeyEntryToInfo(entry *keymanager.KeyEntry) model.KeyInfo {
	if entry == nil {
		return model.KeyInfo{}
	}

	info := model.KeyInfo{
		KeyID:       entry.ID,
		KeyType:     entry.Algorithm,
		Algorithm:   entry.Algorithm,
		Description: entry.Description,
		Tag:         strings.Join(entry.Tags, ","),
		Status:      entry.Status,
		CreatedAt:   entry.CreatedAt,
		UpdatedAt:   entry.UpdatedAt,
	}

	if entry.ExpiresAt != nil {
		info.ExpiresAt = entry.ExpiresAt
	}

	return info
}

var _ = time.Now