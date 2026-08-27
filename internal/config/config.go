package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type ServerConfig struct {
	Port         int    `json:"port"`
	ReadTimeout  int    `json:"readTimeout"`
	WriteTimeout int    `json:"writeTimeout"`
	IdleTimeout  int    `json:"idleTimeout"`
	Host         string `json:"host"`
}

type LogConfig struct {
	Level      string `json:"level"`
	Output     string `json:"output"`
	ShowSource bool   `json:"showSource"`
	File       string `json:"file"`
	MaxSize    int    `json:"maxSize"`
	MaxBackups int    `json:"maxBackups"`
}

type StorageConfig struct {
	BaseDir       string   `json:"baseDir"`
	MaxFileSize   int64    `json:"maxFileSize"`
	AllowedFormats []string `json:"allowedFormats"`
	TempDir       string   `json:"tempDir"`
	KeyDir        string   `json:"keyDir"`
	ResultDir     string   `json:"resultDir"`
}

type SecurityConfig struct {
	MaxUploadSize   int64  `json:"maxUploadSize"`
	RateLimitPerMinute int  `json:"rateLimitPerMinute"`
	APIKey          string `json:"apiKey"`
	EnableAuth      bool   `json:"enableAuth"`
	TokenExpireMin  int    `json:"tokenExpireMin"`
}

type FeatureConfig struct {
	EnableEncryption bool `json:"enableEncryption"`
	EnableBatch      bool `json:"enableBatch"`
	EnablePreview    bool `json:"enablePreview"`
	EnableMasking    bool `json:"enableMasking"`
	EnableKeyRotation bool `json:"enableKeyRotation"`
}

type AppConfig struct {
	Server   ServerConfig   `json:"server"`
	Log      LogConfig      `json:"log"`
	Storage  StorageConfig  `json:"storage"`
	Security SecurityConfig `json:"security"`
	Feature  FeatureConfig  `json:"feature"`
	Version  string         `json:"version"`
	AppName  string         `json:"appName"`
}

func DefaultConfig() *AppConfig {
	return &AppConfig{
		Server: ServerConfig{
			Port:         8080,
			ReadTimeout:  60,
			WriteTimeout: 60,
			IdleTimeout:  120,
			Host:         "0.0.0.0",
		},
		Log: LogConfig{
			Level:      "info",
			Output:     "stdout",
			ShowSource: true,
			File:       "",
			MaxSize:    100,
			MaxBackups: 5,
		},
		Storage: StorageConfig{
			BaseDir:        "./data",
			MaxFileSize:    10 * 1024 * 1024,
			AllowedFormats: []string{"csv", "json", "xlsx"},
			TempDir:        "./data/temp",
			KeyDir:         "./data/keys",
			ResultDir:      "./data/results",
		},
		Security: SecurityConfig{
			MaxUploadSize:   50 * 1024 * 1024,
			RateLimitPerMinute: 100,
			APIKey:          "",
			EnableAuth:      false,
			TokenExpireMin:  60,
		},
		Feature: FeatureConfig{
			EnableEncryption:  true,
			EnableBatch:       true,
			EnablePreview:     true,
			EnableMasking:     true,
			EnableKeyRotation: true,
		},
		Version: "1.0.0",
		AppName: "privacy-mask",
	}
}

func LoadConfig(configPath string) (*AppConfig, error) {
	cfg := DefaultConfig()

	if configPath != "" {
		data, err := os.ReadFile(configPath)
		if err != nil {
			if !os.IsNotExist(err) {
				return nil, fmt.Errorf("读取配置文件失败: %w", err)
			}
		} else {
			if err := json.Unmarshal(data, cfg); err != nil {
				return nil, fmt.Errorf("解析配置文件失败: %w", err)
			}
		}
	}

	loadFromEnv(cfg)

	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("配置校验失败: %w", err)
	}

	ensureDirs(cfg)

	return cfg, nil
}

func loadFromEnv(cfg *AppConfig) {
	if v := os.Getenv("APP_PORT"); v != "" {
		if port, err := strconv.Atoi(v); err == nil {
			cfg.Server.Port = port
		}
	}
	if v := os.Getenv("APP_HOST"); v != "" {
		cfg.Server.Host = v
	}
	if v := os.Getenv("APP_LOG_LEVEL"); v != "" {
		cfg.Log.Level = v
	}
	if v := os.Getenv("APP_LOG_FILE"); v != "" {
		cfg.Log.File = v
		cfg.Log.Output = "file"
	}
	if v := os.Getenv("APP_BASE_DIR"); v != "" {
		cfg.Storage.BaseDir = v
	}
	if v := os.Getenv("APP_API_KEY"); v != "" {
		cfg.Security.APIKey = v
		if v == "true" || v == "1" {
			cfg.Security.EnableAuth = true
		}
	}
	if v := os.Getenv("APP_ENABLE_ENCRYPTION"); v != "" {
		cfg.Feature.EnableEncryption = v == "true" || v == "1"
	}
	if v := os.Getenv("APP_ENABLE_BATCH"); v != "" {
		cfg.Feature.EnableBatch = v == "true" || v == "1"
	}
	if v := os.Getenv("APP_ENABLE_PREVIEW"); v != "" {
		cfg.Feature.EnablePreview = v == "true" || v == "1"
	}
	if v := os.Getenv("APP_MAX_UPLOAD_SIZE"); v != "" {
		if size, err := strconv.ParseInt(v, 10, 64); err == nil {
			cfg.Security.MaxUploadSize = size
		}
	}
	if v := os.Getenv("APP_RATE_LIMIT"); v != "" {
		if limit, err := strconv.Atoi(v); err == nil {
			cfg.Security.RateLimitPerMinute = limit
		}
	}
}

func (c *AppConfig) Validate() error {
	if c.Server.Port < 1 || c.Server.Port > 65535 {
		return fmt.Errorf("端口号必须在 1-65535 之间，当前值: %d", c.Server.Port)
	}
	if c.Server.ReadTimeout < 0 {
		return fmt.Errorf("读超时不能为负数: %d", c.Server.ReadTimeout)
	}
	if c.Server.WriteTimeout < 0 {
		return fmt.Errorf("写超时不能为负数: %d", c.Server.WriteTimeout)
	}
	if c.Server.IdleTimeout < 0 {
		return fmt.Errorf("空闲超时不能为负数: %d", c.Server.IdleTimeout)
	}

	validLevels := map[string]bool{"debug": true, "info": true, "warn": true, "error": true, "fatal": true}
	if !validLevels[strings.ToLower(c.Log.Level)] {
		return fmt.Errorf("日志级别无效: %s，有效值: debug, info, warn, error, fatal", c.Log.Level)
	}

	if c.Log.MaxSize < 0 {
		return fmt.Errorf("日志文件大小限制不能为负数: %d", c.Log.MaxSize)
	}

	if c.Storage.MaxFileSize <= 0 {
		return fmt.Errorf("最大文件大小必须大于 0: %d", c.Storage.MaxFileSize)
	}

	if c.Security.MaxUploadSize <= 0 {
		return fmt.Errorf("最大上传大小必须大于 0: %d", c.Security.MaxUploadSize)
	}

	if c.Security.RateLimitPerMinute < 0 {
		return fmt.Errorf("每分钟速率限制不能为负数: %d", c.Security.RateLimitPerMinute)
	}

	if c.Security.EnableAuth && c.Security.APIKey == "" {
		return fmt.Errorf("启用认证时必须配置 APIKey")
	}

	if c.Security.TokenExpireMin <= 0 {
		return fmt.Errorf("Token 过期时间必须大于 0: %d", c.Security.TokenExpireMin)
	}

	return nil
}

func (c *AppConfig) GetReadTimeout() time.Duration {
	return time.Duration(c.Server.ReadTimeout) * time.Second
}

func (c *AppConfig) GetWriteTimeout() time.Duration {
	return time.Duration(c.Server.WriteTimeout) * time.Second
}

func (c *AppConfig) GetIdleTimeout() time.Duration {
	return time.Duration(c.Server.IdleTimeout) * time.Second
}

func (c *AppConfig) GetTokenExpireDuration() time.Duration {
	return time.Duration(c.Security.TokenExpireMin) * time.Minute
}

func (c *AppConfig) GetLogLevel() string {
	return strings.ToLower(c.Log.Level)
}

func (c *AppConfig) IsLogToFile() bool {
	return c.Log.Output == "file" && c.Log.File != ""
}

func (c *AppConfig) GetLogFilePath() string {
	if c.Log.File != "" {
		return c.Log.File
	}
	return filepath.Join(c.Storage.BaseDir, "logs", "app.log")
}

func (c *AppConfig) GetKeyDir() string {
	if c.Storage.KeyDir != "" {
		return c.Storage.KeyDir
	}
	return filepath.Join(c.Storage.BaseDir, "keys")
}

func (c *AppConfig) GetTempDir() string {
	if c.Storage.TempDir != "" {
		return c.Storage.TempDir
	}
	return filepath.Join(c.Storage.BaseDir, "temp")
}

func (c *AppConfig) GetResultDir() string {
	if c.Storage.ResultDir != "" {
		return c.Storage.ResultDir
	}
	return filepath.Join(c.Storage.BaseDir, "results")
}

func (c *AppConfig) IsFormatAllowed(format string) bool {
	format = strings.ToLower(strings.TrimSpace(format))
	for _, f := range c.Storage.AllowedFormats {
		if strings.ToLower(f) == format {
			return true
		}
	}
	return false
}

func (c *AppConfig) GetServerAddr() string {
	return fmt.Sprintf("%s:%d", c.Server.Host, c.Server.Port)
}

func ensureDirs(cfg *AppConfig) {
	dirs := []string{
		cfg.Storage.BaseDir,
		cfg.GetKeyDir(),
		cfg.GetTempDir(),
		cfg.GetResultDir(),
	}
	if cfg.IsLogToFile() {
		logDir := filepath.Dir(cfg.GetLogFilePath())
		dirs = append(dirs, logDir)
	}

	for _, dir := range dirs {
		if dir != "" {
			_ = os.MkdirAll(dir, 0755)
		}
	}
}

func SaveConfig(cfg *AppConfig, configPath string) error {
	dir := filepath.Dir(configPath)
	if dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return fmt.Errorf("创建配置目录失败: %w", err)
		}
	}

	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("序列化配置失败: %w", err)
	}

	if err := os.WriteFile(configPath, data, 0644); err != nil {
		return fmt.Errorf("写入配置文件失败: %w", err)
	}

	return nil
}

func GetConfigPath() string {
	if v := os.Getenv("APP_CONFIG"); v != "" {
		return v
	}
	return "./config.json"
}