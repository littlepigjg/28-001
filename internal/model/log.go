package model

import "time"

type OperationLog struct {
	ID             string                 `json:"id"`
	UserID         string                 `json:"userId"`
	Username       string                 `json:"username"`
	OperationType  string                 `json:"operationType"`
	OperationName  string                 `json:"operationName"`
	Timestamp      time.Time              `json:"timestamp"`
	RecordCount    int                    `json:"recordCount"`
	Duration       time.Duration          `json:"duration"`
	Status         string                 `json:"status"`
	ErrorMessage   string                 `json:"errorMessage,omitempty"`
	Details        map[string]interface{} `json:"details,omitempty"`
	ClientIP       string                 `json:"clientIp,omitempty"`
	UserAgent      string                 `json:"userAgent,omitempty"`
	RequestID      string                 `json:"requestId,omitempty"`
	StartTime      time.Time              `json:"startTime"`
	EndTime        time.Time              `json:"endTime"`
}

type LogFilter struct {
	UserID          string    `json:"userId,omitempty"`
	OperationType   string    `json:"operationType,omitempty"`
	Status          string    `json:"status,omitempty"`
	StartTime       time.Time `json:"startTime,omitempty"`
	EndTime         time.Time `json:"endTime,omitempty"`
	MinRecordCount  int       `json:"minRecordCount,omitempty"`
	MaxRecordCount  int       `json:"maxRecordCount,omitempty"`
	Keyword         string    `json:"keyword,omitempty"`
}

type LogEntry struct {
	Level       string                 `json:"level"`
	Message     string                 `json:"message"`
	Timestamp   time.Time              `json:"timestamp"`
	OperationID string                 `json:"operationId,omitempty"`
	Details     map[string]interface{} `json:"details,omitempty"`
}

type LogStatistics struct {
	TotalCount     int64  `json:"totalCount"`
	SuccessCount   int64  `json:"successCount"`
	FailureCount   int64  `json:"failureCount"`
	TotalDuration  int64  `json:"totalDuration"`
	AvgDuration    int64  `json:"avgDuration"`
	TotalRecords   int64  `json:"totalRecords"`
	OperationBreakdown map[string]int64 `json:"operationBreakdown"`
}

const (
	LogTypeMask       = "mask"
	LogTypeEncrypt    = "encrypt"
	LogTypeDecrypt    = "decrypt"
	LogTypeBatch      = "batch"
	LogTypeKeyGen     = "key_gen"
	LogTypeKeyRotate  = "key_rotate"
	LogTypeKeyDelete  = "key_delete"
	LogTypeLogin      = "login"
	LogTypeLogout     = "logout"
	LogTypeImport     = "import"
	LogTypeExport     = "export"
	LogTypePreview    = "preview"
	LogTypeConfig     = "config"
)

const (
	LogStatusSuccess = "success"
	LogStatusFailed  = "failed"
	LogStatusPartial = "partial"
	LogStatusStarted = "started"
	LogStatusCancelled = "cancelled"
)

const (
	LogLevelInfo  = "info"
	LogLevelWarn  = "warn"
	LogLevelError = "error"
	LogLevelDebug = "debug"
)

type LogStore interface {
	Save(log *OperationLog) error
	GetByID(id string) (*OperationLog, error)
	List(filter LogFilter, page, pageSize int) ([]OperationLog, int64, error)
	Delete(id string) error
	Cleanup(before time.Time) (int64, error)
	GetStatistics(startTime, endTime time.Time) (*LogStatistics, error)
}

func NewOperationLog(userID, username, operationType string) *OperationLog {
	now := time.Now()
	return &OperationLog{
		ID:            generateLogID(),
		UserID:        userID,
		Username:      username,
		OperationType: operationType,
		OperationName: getOperationName(operationType),
		Timestamp:     now,
		StartTime:     now,
		Status:        LogStatusStarted,
		RecordCount:   0,
		Duration:      0,
	}
}

func (l *OperationLog) Complete(recordCount int, err error) {
	l.EndTime = time.Now()
	l.Duration = l.EndTime.Sub(l.StartTime)
	l.RecordCount = recordCount

	if err != nil {
		l.Status = LogStatusFailed
		l.ErrorMessage = err.Error()
	} else {
		l.Status = LogStatusSuccess
	}
}

func (l *OperationLog) CompletePartial(successCount, failCount int, err error) {
	l.EndTime = time.Now()
	l.Duration = l.EndTime.Sub(l.StartTime)
	l.RecordCount = successCount + failCount

	if err != nil {
		l.Status = LogStatusFailed
		l.ErrorMessage = err.Error()
	} else if failCount > 0 {
		l.Status = LogStatusPartial
	} else {
		l.Status = LogStatusSuccess
	}
}

func (l *OperationLog) SetClientInfo(ip, userAgent string) {
	l.ClientIP = ip
	l.UserAgent = userAgent
}

func (l *OperationLog) SetRequestID(requestID string) {
	l.RequestID = requestID
}

func (l *OperationLog) AddDetail(key string, value interface{}) {
	if l.Details == nil {
		l.Details = make(map[string]interface{})
	}
	l.Details[key] = value
}

func (l *OperationLog) GetDurationMs() int64 {
	return l.Duration.Milliseconds()
}

func (l *OperationLog) IsSuccess() bool {
	return l.Status == LogStatusSuccess || l.Status == LogStatusPartial
}

func getOperationName(opType string) string {
	names := map[string]string{
		LogTypeMask:      "数据脱敏",
		LogTypeEncrypt:   "数据加密",
		LogTypeDecrypt:   "数据解密",
		LogTypeBatch:     "批量处理",
		LogTypeKeyGen:    "密钥生成",
		LogTypeKeyRotate: "密钥轮换",
		LogTypeKeyDelete: "密钥删除",
		LogTypeLogin:     "用户登录",
		LogTypeLogout:    "用户登出",
		LogTypeImport:    "数据导入",
		LogTypeExport:    "数据导出",
		LogTypePreview:   "数据预览",
		LogTypeConfig:    "配置变更",
	}
	if name, ok := names[opType]; ok {
		return name
	}
	return "未知操作"
}

func generateLogID() string {
	return time.Now().Format("20060102150405") + "-" + randomString(10)
}

func randomString(n int) string {
	const letters = "abcdefghijklmnopqrstuvwxyz0123456789"
	b := make([]byte, n)
	for i := range b {
		b[i] = letters[time.Now().UnixNano()%int64(len(letters))]
		time.Sleep(0)
	}
	return string(b)
}