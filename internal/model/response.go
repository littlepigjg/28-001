package model

import "time"

type MaskResult struct {
	RowIndex int               `json:"rowIndex"`
	Original map[string]string `json:"original"`
	Masked   map[string]string `json:"masked"`
	Success  bool              `json:"success"`
	Error    string            `json:"error,omitempty"`
}

type MaskResponse struct {
	Results        []MaskResult `json:"results"`
	SuccessCount   int          `json:"successCount"`
	FailureCount   int          `json:"failureCount"`
	TotalCount     int          `json:"totalCount"`
	DurationMs     int64        `json:"durationMs"`
	ProcessedAt    time.Time    `json:"processedAt"`
}

type EncryptResponse struct {
	Ciphertext string    `json:"ciphertext"`
	KeyID      string    `json:"keyId"`
	Algorithm  string    `json:"algorithm"`
	Nonce      string    `json:"nonce,omitempty"`
	Tag        string    `json:"tag,omitempty"`
	EncryptedAt time.Time `json:"encryptedAt"`
}

type DecryptResponse struct {
	Plaintext  string    `json:"plaintext"`
	KeyID      string    `json:"keyId"`
	Algorithm  string    `json:"algorithm"`
	DecryptedAt time.Time `json:"decryptedAt"`
}

type BatchStatistics struct {
	TotalRows     int   `json:"totalRows"`
	SuccessRows   int   `json:"successRows"`
	FailedRows    int   `json:"failedRows"`
	SkippedRows   int   `json:"skippedRows"`
	ProcessedRows int   `json:"processedRows"`
}

type BatchProcessResponse struct {
	JobID         string          `json:"jobId"`
	Status        string          `json:"status"`
	Progress      float64         `json:"progress"`
	CurrentRow    int             `json:"currentRow"`
	TotalRows     int             `json:"totalRows"`
	ResultFileURL string          `json:"resultFileUrl,omitempty"`
	Statistics    BatchStatistics `json:"statistics"`
	ErrorMessage  string          `json:"errorMessage,omitempty"`
	CreatedAt     time.Time       `json:"createdAt"`
	CompletedAt   *time.Time      `json:"completedAt,omitempty"`
}

type KeyInfo struct {
	KeyID       string    `json:"keyId"`
	KeyType     string    `json:"keyType"`
	Algorithm   string    `json:"algorithm"`
	Description string    `json:"description"`
	Tag         string    `json:"tag"`
	Status      string    `json:"status"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
	ExpiresAt   *time.Time `json:"expiresAt,omitempty"`
	LastUsedAt  *time.Time `json:"lastUsedAt,omitempty"`
}

type KeyListResponse struct {
	Keys      []KeyInfo `json:"keys"`
	Total     int64     `json:"total"`
	Page      int       `json:"page"`
	PageSize  int       `json:"pageSize"`
}

type HealthResponse struct {
	Status     string            `json:"status"`
	Uptime     string            `json:"uptime"`
	Version    string            `json:"version"`
	AppName    string            `json:"appName"`
	DBStatus   string            `json:"dbStatus"`
	StorageOK  bool              `json:"storageOk"`
	EncryptionOK bool             `json:"encryptionOk"`
	Timestamp  time.Time         `json:"timestamp"`
	Details    map[string]interface{} `json:"details,omitempty"`
}

type ReadyResponse struct {
	Status    string    `json:"status"`
	Version   string    `json:"version"`
	Timestamp time.Time `json:"timestamp"`
	Checks    map[string]string `json:"checks"`
}

type FileUploadResponse struct {
	FileID      string    `json:"fileId"`
	FileName    string    `json:"fileName"`
	FileSize    int64     `json:"fileSize"`
	Format      string    `json:"format"`
	RowCount    int       `json:"rowCount"`
	Columns     []string  `json:"columns"`
	UploadedAt  time.Time `json:"uploadedAt"`
	ExpiresAt   time.Time `json:"expiresAt"`
}

type PreviewResponse struct {
	FileID      string          `json:"fileId"`
	FileName    string          `json:"fileName"`
	Rows        int             `json:"rows"`
	Columns     []string        `json:"columns"`
	Data        [][]string      `json:"data"`
	ProcessedData [][]string    `json:"processedData,omitempty"`
	Pagination  PaginationParams `json:"pagination"`
	TotalRows   int             `json:"totalRows"`
}

type LogListResponse struct {
	Logs      []OperationLog `json:"logs"`
	Total     int64          `json:"total"`
	Page      int            `json:"page"`
	PageSize  int            `json:"pageSize"`
}

type StatusResponse struct {
	Success   bool        `json:"success"`
	Message   string      `json:"message"`
	Data      interface{} `json:"data,omitempty"`
	Timestamp time.Time   `json:"timestamp"`
}

type PaginationResponse struct {
	Total    int64       `json:"total"`
	Page     int         `json:"page"`
	PageSize int         `json:"pageSize"`
	Items    interface{} `json:"items"`
}

const (
	JobStatusPending    = "pending"
	JobStatusProcessing = "processing"
	JobStatusCompleted  = "completed"
	JobStatusFailed     = "failed"
	JobStatusCancelled  = "cancelled"
	JobStatusPaused     = "paused"
)

const (
	HealthStatusOk      = "ok"
	HealthStatusDegraded = "degraded"
	HealthStatusDown    = "down"
)