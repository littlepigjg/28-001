package model

type MaskColumnConfig struct {
	Column    string `json:"column"`
	MaskType  string `json:"maskType"`
	Pattern   string `json:"pattern,omitempty"`
	KeepStart int    `json:"keepStart,omitempty"`
	KeepEnd   int    `json:"keepEnd,omitempty"`
}

type MaskDataItem struct {
	Columns []string          `json:"columns"`
	Values  map[string]string `json:"values"`
}

type MaskRequest struct {
	Data          []MaskDataItem     `json:"data"`
	ColumnConfigs []MaskColumnConfig `json:"columnConfigs"`
	MaskAll       bool               `json:"maskAll,omitempty"`
}

type EncryptRequest struct {
	Plaintext string `json:"plaintext"`
	KeyID     string `json:"keyId"`
	Algorithm string `json:"algorithm"`
	Context   string `json:"context,omitempty"`
}

type DecryptRequest struct {
	Ciphertext string `json:"ciphertext"`
	KeyID      string `json:"keyId"`
	Algorithm  string `json:"algorithm"`
	Context    string `json:"context,omitempty"`
}

type BatchProcessRequest struct {
	FileID          string          `json:"fileId"`
	FileName        string          `json:"fileName"`
	ColumnMappings  []ColumnMapping `json:"columnMappings"`
	OperationType   string          `json:"operationType"`
	OutputFormat    string          `json:"outputFormat,omitempty"`
	PreviewOnly     bool            `json:"previewOnly,omitempty"`
	SkipError       bool            `json:"skipError,omitempty"`
}

type KeyGenerateRequest struct {
	KeyType      string `json:"keyType"`
	Description  string `json:"description,omitempty"`
	Tag          string `json:"tag,omitempty"`
	Algorithm    string `json:"algorithm"`
	ExpireDays   int    `json:"expireDays,omitempty"`
}

type KeyRotateRequest struct {
	KeyID              string `json:"keyId"`
	NewDescription     string `json:"newDescription,omitempty"`
	NewAlgorithm       string `json:"newAlgorithm,omitempty"`
	DeleteOld          bool   `json:"deleteOld,omitempty"`
	ReEncryptData      bool   `json:"reEncryptData,omitempty"`
}

type PaginationParams struct {
	Page     int    `json:"page"`
	PageSize int    `json:"pageSize"`
	SortBy   string `json:"sortBy,omitempty"`
	SortOrder string `json:"sortOrder,omitempty"`
}

type UploadFileRequest struct {
	FileName    string `json:"fileName"`
	FileSize    int64  `json:"fileSize"`
	ContentType string `json:"contentType"`
	Data        []byte `json:"-"`
}

type PreviewRequest struct {
	FileID       string `json:"fileId"`
	ColumnMappings []ColumnMapping `json:"columnMappings"`
	MaxRows      int    `json:"maxRows,omitempty"`
}

type QueryLogRequest struct {
	User        string   `json:"user,omitempty"`
	OperationType string  `json:"operationType,omitempty"`
	StartTime   string   `json:"startTime,omitempty"`
	EndTime     string   `json:"endTime,omitempty"`
	Status      string   `json:"status,omitempty"`
	Pagination  PaginationParams `json:"pagination"`
}

type SearchKeyRequest struct {
	KeyType     string   `json:"keyType,omitempty"`
	Status      string   `json:"status,omitempty"`
	Tag         string   `json:"tag,omitempty"`
	Algorithm   string   `json:"algorithm,omitempty"`
	CreatedFrom string   `json:"createdFrom,omitempty"`
	CreatedTo   string   `json:"createdTo,omitempty"`
	Pagination  PaginationParams `json:"pagination"`
}

const (
	OperationMask     = "mask"
	OperationEncrypt  = "encrypt"
	OperationDecrypt  = "decrypt"
	OperationBatch    = "batch"
	OperationKeyGen   = "key_gen"
	OperationKeyRotate = "key_rotate"
	OperationKeyDel   = "key_delete"
	OperationPreview  = "preview"
	OperationImport   = "import"
	OperationExport   = "export"
)

const (
	MaskPhone    = "phone"
	MaskIDCard   = "idcard"
	MaskEmail    = "email"
	MaskBankCard = "bankcard"
	MaskName     = "name"
	MaskAddress  = "address"
	MaskCustom   = "custom"
)

const (
	AlgorithmAES256CBC  = "aes-256-cbc"
	AlgorithmAES256GCM  = "aes-256-gcm"
	AlgorithmAES128CBC  = "aes-128-cbc"
	AlgorithmAES128GCM  = "aes-128-gcm"
)

const (
	KeyTypeSymmetric   = "symmetric"
	KeyTypeAsymmetric  = "asymmetric"
	KeyTypeHMAC        = "hmac"
)

const (
	KeyStatusActive    = "active"
	KeyStatusInactive  = "inactive"
	KeyStatusExpired   = "expired"
	KeyStatusRevoked   = "revoked"
)