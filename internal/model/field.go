package model

import "time"

type FieldInfo struct {
	Name        string  `json:"name"`
	Type        string  `json:"type"`
	Value       string  `json:"value"`
	IsSensitive bool    `json:"isSensitive"`
	Confidence  float64 `json:"confidence"`
	Description string  `json:"description,omitempty"`
	Required    bool    `json:"required,omitempty"`
	MaxLength   int     `json:"maxLength,omitempty"`
}

type ColumnMapping struct {
	SourceColumn   string          `json:"sourceColumn"`
	TargetColumn   string          `json:"targetColumn,omitempty"`
	OperationType  string          `json:"operationType"`
	MaskType       string          `json:"maskType,omitempty"`
	KeyID          string          `json:"keyId,omitempty"`
	Algorithm      string          `json:"algorithm,omitempty"`
	Params         map[string]interface{} `json:"params,omitempty"`
	Enabled        bool            `json:"enabled"`
}

type FieldDetectionResult struct {
	FieldName        string                 `json:"fieldName"`
	DetectedType     string                 `json:"detectedType"`
	Confidence       float64                `json:"confidence"`
	IsSensitive      bool                   `json:"isSensitive"`
	DetectedAt       time.Time              `json:"detectedAt"`
	Alternatives     []FieldTypeAlternative `json:"alternatives,omitempty"`
	SuggestedMaskType string                `json:"suggestedMaskType,omitempty"`
	SuggestedEncrypt  bool                   `json:"suggestedEncrypt"`
}

type FieldTypeAlternative struct {
	Type       string  `json:"type"`
	Confidence float64 `json:"confidence"`
}

type FileMetadata struct {
	Name       string    `json:"name"`
	Size       int64     `json:"size"`
	Format     string    `json:"format"`
	RowCount   int       `json:"rowCount"`
	Columns    []string  `json:"columns"`
	ColumnTypes map[string]string `json:"columnTypes,omitempty"`
	UploadedAt time.Time `json:"uploadedAt"`
	UploadedBy string    `json:"uploadedBy,omitempty"`
	ExpiresAt  time.Time `json:"expiresAt"`
	FileID     string    `json:"fileId"`
	Hash       string    `json:"hash,omitempty"`
}

type FieldDetectionRequest struct {
	Data          map[string]interface{} `json:"data"`
	FieldNames    []string               `json:"fieldNames,omitempty"`
	SampleData    []map[string]interface{} `json:"sampleData,omitempty"`
	FileName      string                 `json:"fileName,omitempty"`
}

type FieldDetectionResponse struct {
	Detections   []FieldDetectionResult `json:"detections"`
	TotalFields  int                    `json:"totalFields"`
	SensitiveCount int                   `json:"sensitiveCount"`
	DetectedAt   time.Time              `json:"detectedAt"`
}

type BatchFieldDetectionResponse struct {
	FileID       string                `json:"fileId"`
	FileName     string                `json:"fileName"`
	RowCount     int                   `json:"rowCount"`
	Detections   []FieldDetectionResult `json:"detections"`
	SuggestedMappings []ColumnMapping   `json:"suggestedMappings,omitempty"`
	DetectedAt   time.Time             `json:"detectedAt"`
}

const (
	FieldTypeString     = "string"
	FieldTypeInteger    = "integer"
	FieldTypeFloat      = "float"
	FieldTypeBoolean    = "boolean"
	FieldTypeDate       = "date"
	FieldTypeDateTime   = "datetime"
	FieldTypePhone      = "phone"
	FieldTypeEmail      = "email"
	FieldTypeIDCard     = "idcard"
	FieldTypeBankCard   = "bankcard"
	FieldTypeCreditCard = "creditcard"
	FieldTypeAddress    = "address"
	FieldTypeName       = "name"
	FieldTypeIP         = "ip"
	FieldTypePassword   = "password"
	FieldTypeUnknown    = "unknown"
)

const (
	FormatCSV  = "csv"
	FormatJSON = "json"
	FormatXLSX = "xlsx"
	FormatTXT  = "txt"
)

const (
	DefaultMaxSampleRows = 100
	DefaultMinConfidence = 0.5
)

func NewFieldInfo(name, fieldType, value string, isSensitive bool, confidence float64) *FieldInfo {
	return &FieldInfo{
		Name:        name,
		Type:        fieldType,
		Value:       value,
		IsSensitive: isSensitive,
		Confidence:  confidence,
	}
}

func NewFieldDetectionResult(fieldName, detectedType string, confidence float64) *FieldDetectionResult {
	return &FieldDetectionResult{
		FieldName:    fieldName,
		DetectedType: detectedType,
		Confidence:   confidence,
		IsSensitive:  isSensitiveType(detectedType),
		DetectedAt:   time.Now(),
	}
}

func NewFileMetadata(fileID, name string, size int64, format string, columns []string, rowCount int) *FileMetadata {
	now := time.Now()
	return &FileMetadata{
		FileID:     fileID,
		Name:       name,
		Size:       size,
		Format:     format,
		Columns:    columns,
		RowCount:   rowCount,
		UploadedAt: now,
		ExpiresAt:  now.Add(24 * time.Hour),
	}
}

func isSensitiveType(fieldType string) bool {
	sensitiveTypes := map[string]bool{
		FieldTypePhone:      true,
		FieldTypeEmail:      true,
		FieldTypeIDCard:     true,
		FieldTypeBankCard:   true,
		FieldTypeCreditCard: true,
		FieldTypeAddress:    true,
		FieldTypeName:       true,
		FieldTypePassword:   true,
	}
	return sensitiveTypes[fieldType]
}

func getSuggestedMaskType(fieldType string) string {
	maskTypeMap := map[string]string{
		FieldTypePhone:    MaskPhone,
		FieldTypeIDCard:   MaskIDCard,
		FieldTypeEmail:    MaskEmail,
		FieldTypeBankCard: MaskBankCard,
		FieldTypeCreditCard: MaskBankCard,
		FieldTypeAddress:  MaskAddress,
		FieldTypeName:     MaskName,
		FieldTypePassword: "",
	}
	return maskTypeMap[fieldType]
}

func (f *FieldDetectionResult) GetSuggestedMaskType() string {
	return getSuggestedMaskType(f.DetectedType)
}

func (f *FieldDetectionResult) ShouldEncrypt() bool {
	return f.DetectedType == FieldTypePassword || f.DetectedType == FieldTypeIDCard
}

func (m *ColumnMapping) Validate() error {
	if m.SourceColumn == "" {
		return ErrEmptySourceColumn
	}
	if m.OperationType != OperationMask && m.OperationType != OperationEncrypt &&
		m.OperationType != OperationDecrypt {
		return ErrInvalidOperationType
	}
	if m.OperationType == OperationMask && m.MaskType == "" {
		return ErrEmptyMaskType
	}
	if (m.OperationType == OperationEncrypt || m.OperationType == OperationDecrypt) && m.KeyID == "" {
		return ErrEmptyKeyID
	}
	return nil
}

var (
	ErrEmptySourceColumn     = &FieldError{Field: "sourceColumn", Message: "源列名不能为空"}
	ErrInvalidOperationType  = &FieldError{Field: "operationType", Message: "无效的操作类型"}
	ErrEmptyMaskType         = &FieldError{Field: "maskType", Message: "脱敏类型不能为空"}
	ErrEmptyKeyID            = &FieldError{Field: "keyId", Message: "密钥 ID 不能为空"}
)

type FieldError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

func (e *FieldError) Error() string {
	return e.Field + ": " + e.Message
}

func (f *FileMetadata) IsExpired() bool {
	return time.Now().After(f.ExpiresAt)
}

func (f *FileMetadata) IsFormatAllowed(allowedFormats []string) bool {
	for _, fmt := range allowedFormats {
		if fmt == f.Format {
			return true
		}
	}
	return false
}

func NewColumnMapping(sourceColumn, operationType string) *ColumnMapping {
	return &ColumnMapping{
		SourceColumn:  sourceColumn,
		OperationType: operationType,
		Enabled:       true,
	}
}

func NewMaskMapping(sourceColumn, maskType string) *ColumnMapping {
	return &ColumnMapping{
		SourceColumn:  sourceColumn,
		OperationType: OperationMask,
		MaskType:      maskType,
		Enabled:       true,
	}
}

func NewEncryptMapping(sourceColumn, keyID, algorithm string) *ColumnMapping {
	return &ColumnMapping{
		SourceColumn:  sourceColumn,
		OperationType: OperationEncrypt,
		KeyID:         keyID,
		Algorithm:     algorithm,
		Enabled:       true,
	}
}