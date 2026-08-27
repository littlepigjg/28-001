package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	DefaultPort         = 8080
	DefaultHost         = "0.0.0.0"
	DefaultReadTimeout  = 60
	DefaultWriteTimeout = 60
	DefaultIdleTimeout  = 120

	DefaultLogLevel     = "info"
	DefaultLogOutput    = "stdout"
	DefaultLogFile      = ""
	DefaultLogMaxSize   = 100
	DefaultLogMaxBackups = 5
	DefaultShowSource   = true

	DefaultStorageBaseDir = "./data"
	DefaultMaxFileSize    = 10 * 1024 * 1024
	DefaultTempDir        = "./data/temp"
	DefaultKeyDir         = "./data/keys"
	DefaultResultDir      = "./data/results"
	DefaultLogDir         = "./data/logs"

	DefaultMaxUploadSize  = 50 * 1024 * 1024
	DefaultRateLimit      = 100
	DefaultTokenExpireMin = 60

	DefaultVersion   = "1.0.0"
	DefaultAppName   = "privacy-mask"
	DefaultConfigFile = "config.json"

	DefaultKeyRotationDays = 90
	DefaultKeyUsageLimit   = 100000

	AllowedFormatCSV  = "csv"
	AllowedFormatJSON = "json"
	AllowedFormatXLSX = "xlsx"
	AllowedFormatTXT  = "txt"
)

var (
	LogLevels = map[string]bool{
		"debug": true,
		"info":  true,
		"warn":  true,
		"error": true,
		"fatal": true,
	}

	AllowedFormats = []string{
		AllowedFormatCSV,
		AllowedFormatJSON,
		AllowedFormatXLSX,
		AllowedFormatTXT,
	}

	ServerPortEnvVars = []string{"APP_PORT", "SERVER_PORT", "PORT"}
	ServerHostEnvVars = []string{"APP_HOST", "SERVER_HOST", "HOST"}
	LogLevelEnvVars   = []string{"APP_LOG_LEVEL", "LOG_LEVEL", "LOGGER_LEVEL"}
	LogFileEnvVars    = []string{"APP_LOG_FILE", "LOG_FILE"}
	BaseDirEnvVars    = []string{"APP_BASE_DIR", "DATA_DIR"}
	KeyDirEnvVars     = []string{"APP_KEY_DIR", "KEY_DIR"}
	ResultDirEnvVars  = []string{"APP_RESULT_DIR", "RESULT_DIR"}
	TempDirEnvVars    = []string{"APP_TEMP_DIR", "TEMP_DIR"}
	APIKeyEnvVars     = []string{"APP_API_KEY", "API_KEY"}
	EnableAuthEnvVars = []string{"APP_ENABLE_AUTH", "ENABLE_AUTH"}
	MaxUploadEnvVars  = []string{"APP_MAX_UPLOAD_SIZE", "MAX_UPLOAD_SIZE"}
	RateLimitEnvVars  = []string{"APP_RATE_LIMIT", "RATE_LIMIT"}
	ConfigPathEnvVars = []string{"APP_CONFIG", "CONFIG_FILE"}
	EnableEncryptionEnvVars = []string{"APP_ENABLE_ENCRYPTION", "ENABLE_ENCRYPTION"}
	EnableBatchEnvVars = []string{"APP_ENABLE_BATCH", "ENABLE_BATCH"}
	EnablePreviewEnvVars = []string{"APP_ENABLE_PREVIEW", "ENABLE_PREVIEW"}
	EnableMaskingEnvVars = []string{"APP_ENABLE_MASKING", "ENABLE_MASKING"}
	EnableKeyRotationEnvVars = []string{"APP_ENABLE_KEY_ROTATION", "ENABLE_KEY_ROTATION"}
)

type Defaults struct {
	Port          int
	Host          string
	ReadTimeout   int
	WriteTimeout  int
	IdleTimeout   int

	LogLevel      string
	LogOutput     string
	LogFile       string
	ShowSource    bool
	LogMaxSize    int
	LogMaxBackups int

	StorageBaseDir     string
	StorageMaxFileSize int64
	AllowedFormats     []string
	TempDir            string
	KeyDir             string
	ResultDir          string
	LogDir             string

	MaxUploadSize      int64
	RateLimitPerMinute int
	APIKey             string
	EnableAuth         bool
	TokenExpireMin     int

	EnableEncryption   bool
	EnableBatch        bool
	EnablePreview      bool
	EnableMasking      bool
	EnableKeyRotation  bool

	Version  string
	AppName  string

	KeyRotationDays int
	KeyUsageLimit   int64
}

func NewDefaults() *Defaults {
	return &Defaults{
		Port:          DefaultPort,
		Host:          DefaultHost,
		ReadTimeout:   DefaultReadTimeout,
		WriteTimeout:  DefaultWriteTimeout,
		IdleTimeout:   DefaultIdleTimeout,
		LogLevel:      DefaultLogLevel,
		LogOutput:     DefaultLogOutput,
		LogFile:       DefaultLogFile,
		ShowSource:    DefaultShowSource,
		LogMaxSize:    DefaultLogMaxSize,
		LogMaxBackups: DefaultLogMaxBackups,
		StorageBaseDir:     DefaultStorageBaseDir,
		StorageMaxFileSize: DefaultMaxFileSize,
		AllowedFormats:     AllowedFormats,
		TempDir:            DefaultTempDir,
		KeyDir:             DefaultKeyDir,
		ResultDir:          DefaultResultDir,
		LogDir:             DefaultLogDir,
		MaxUploadSize:      DefaultMaxUploadSize,
		RateLimitPerMinute: DefaultRateLimit,
		APIKey:             "",
		EnableAuth:         false,
		TokenExpireMin:     DefaultTokenExpireMin,
		EnableEncryption:   true,
		EnableBatch:        true,
		EnablePreview:      true,
		EnableMasking:      true,
		EnableKeyRotation:  true,
		Version:            DefaultVersion,
		AppName:            DefaultAppName,
		KeyRotationDays:    DefaultKeyRotationDays,
		KeyUsageLimit:      DefaultKeyUsageLimit,
	}
}

func (d *Defaults) ToAppConfig() *AppConfig {
	cfg := &AppConfig{
		Server: ServerConfig{
			Port:         d.Port,
			ReadTimeout:  d.ReadTimeout,
			WriteTimeout: d.WriteTimeout,
			IdleTimeout:  d.IdleTimeout,
			Host:         d.Host,
		},
		Log: LogConfig{
			Level:      d.LogLevel,
			Output:     d.LogOutput,
			ShowSource: d.ShowSource,
			File:       d.LogFile,
			MaxSize:    d.LogMaxSize,
			MaxBackups: d.LogMaxBackups,
		},
		Storage: StorageConfig{
			BaseDir:        d.StorageBaseDir,
			MaxFileSize:    d.StorageMaxFileSize,
			AllowedFormats: d.AllowedFormats,
			TempDir:        d.TempDir,
			KeyDir:         d.KeyDir,
			ResultDir:      d.ResultDir,
		},
		Security: SecurityConfig{
			MaxUploadSize:      d.MaxUploadSize,
			RateLimitPerMinute: d.RateLimitPerMinute,
			APIKey:             d.APIKey,
			EnableAuth:         d.EnableAuth,
			TokenExpireMin:     d.TokenExpireMin,
		},
		Feature: FeatureConfig{
			EnableEncryption:  d.EnableEncryption,
			EnableBatch:       d.EnableBatch,
			EnablePreview:     d.EnablePreview,
			EnableMasking:     d.EnableMasking,
			EnableKeyRotation: d.EnableKeyRotation,
		},
		Version: d.Version,
		AppName: d.AppName,
	}
	return cfg
}

func (d *Defaults) Validate() error {
	if d.Port < 1 || d.Port > 65535 {
		return fmt.Errorf("默认端口配置无效: %d", d.Port)
	}
	if d.ReadTimeout < 0 {
		return fmt.Errorf("默认读超时不能为负数: %d", d.ReadTimeout)
	}
	if d.WriteTimeout < 0 {
		return fmt.Errorf("默认写超时不能为负数: %d", d.WriteTimeout)
	}
	if d.IdleTimeout < 0 {
		return fmt.Errorf("默认空闲超时不能为负数: %d", d.IdleTimeout)
	}
	if !LogLevels[strings.ToLower(d.LogLevel)] {
		return fmt.Errorf("默认日志级别无效: %s", d.LogLevel)
	}
	if d.StorageMaxFileSize <= 0 {
		return fmt.Errorf("默认最大文件大小必须大于0: %d", d.StorageMaxFileSize)
	}
	if d.MaxUploadSize <= 0 {
		return fmt.Errorf("默认最大上传大小必须大于0: %d", d.MaxUploadSize)
	}
	if d.RateLimitPerMinute < 0 {
		return fmt.Errorf("默认每分钟速率限制不能为负数: %d", d.RateLimitPerMinute)
	}
	if d.EnableAuth && d.APIKey == "" {
		return fmt.Errorf("默认启用认证时必须配置APIKey")
	}
	if d.TokenExpireMin <= 0 {
		return fmt.Errorf("默认Token过期时间必须大于0: %d", d.TokenExpireMin)
	}
	if d.KeyRotationDays <= 0 {
		return fmt.Errorf("默认密钥轮换天数必须大于0: %d", d.KeyRotationDays)
	}
	if d.KeyUsageLimit < 0 {
		return fmt.Errorf("默认密钥使用限制不能为负数: %d", d.KeyUsageLimit)
	}
	return nil
}

func (d *Defaults) GetConfigFilePath() string {
	if v := getFirstEnv(ConfigPathEnvVars); v != "" {
		return v
	}
	return filepath.Join(d.StorageBaseDir, DefaultConfigFile)
}

func (d *Defaults) ResolveDirs() map[string]string {
	dirs := map[string]string{
		"base":   d.StorageBaseDir,
		"temp":   d.TempDir,
		"keys":   d.KeyDir,
		"results": d.ResultDir,
		"logs":   d.LogDir,
	}
	return dirs
}

func (d *Defaults) EnsureDirectories() error {
	dirs := d.ResolveDirs()
	for _, dir := range dirs {
		if dir != "" {
			if err := os.MkdirAll(dir, 0755); err != nil {
				return fmt.Errorf("创建目录失败 %s: %w", dir, err)
			}
		}
	}
	return nil
}

func getFirstEnv(vars []string) string {
	for _, v := range vars {
		if val := os.Getenv(v); val != "" {
			return val
		}
	}
	return ""
}

func DefaultTimeout() time.Duration {
	return time.Duration(DefaultReadTimeout) * time.Second
}

func DefaultIdleTimeoutDuration() time.Duration {
	return time.Duration(DefaultIdleTimeout) * time.Second
}

func DefaultTokenExpireDuration() time.Duration {
	return time.Duration(DefaultTokenExpireMin) * time.Minute
}

func DefaultKeyRotationPeriod() time.Duration {
	return time.Duration(DefaultKeyRotationDays) * 24 * time.Hour
}

func IsValidLogLevel(level string) bool {
	return LogLevels[strings.ToLower(strings.TrimSpace(level))]
}

func IsAllowedFormat(format string) bool {
	format = strings.ToLower(strings.TrimSpace(format))
	for _, f := range AllowedFormats {
		if f == format {
			return true
		}
	}
	return false
}