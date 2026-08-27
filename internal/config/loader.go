package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"time"
)

var (
	ErrConfigNotFound    = errors.New("configuration file not found")
	ErrConfigParseFailed = errors.New("configuration parse failed")
	ErrConfigWatchFailed = errors.New("configuration watch failed")
	ErrConfigValidation  = errors.New("configuration validation failed")
	ErrInvalidConfigPath = errors.New("invalid configuration path")
)

type ConfigLoader struct {
	mu          sync.RWMutex
	configPath  string
	config      *AppConfig
	defaults    *Defaults
	watchers    []func(*AppConfig)
	watching    bool
	stopCh      chan struct{}
	lastModTime time.Time
}

func NewConfigLoader(configPath string) *ConfigLoader {
	return &ConfigLoader{
		configPath: configPath,
		defaults:    NewDefaults(),
		config:      nil,
		watchers:    make([]func(*AppConfig), 0),
		stopCh:      make(chan struct{}),
	}
}

func NewConfigLoaderWithDefaults(configPath string, defaults *Defaults) *ConfigLoader {
	return &ConfigLoader{
		configPath: configPath,
		defaults:    defaults,
		config:      nil,
		watchers:    make([]func(*AppConfig), 0),
		stopCh:      make(chan struct{}),
	}
}

func (cl *ConfigLoader) Load() (*AppConfig, error) {
	cl.mu.Lock()
	defer cl.mu.Unlock()

	cfg := cl.defaults.ToAppConfig()

	if cl.configPath != "" {
		absPath, err := filepath.Abs(cl.configPath)
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrInvalidConfigPath, err)
		}
		cl.configPath = absPath

		data, err := os.ReadFile(cl.configPath)
		if err != nil {
			if !os.IsNotExist(err) {
				return nil, fmt.Errorf("%w: %v", ErrConfigParseFailed, err)
			}
		} else {
			if err := json.Unmarshal(data, cfg); err != nil {
				return nil, fmt.Errorf("%w: %v", ErrConfigParseFailed, err)
			}
			info, _ := os.Stat(cl.configPath)
			if info != nil {
				cl.lastModTime = info.ModTime()
			}
		}
	}

	if err := cl.overrideFromEnv(cfg); err != nil {
		return nil, fmt.Errorf("环境变量覆盖配置失败: %w", err)
	}

	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrConfigValidation, err)
	}

	cl.config = cfg
	return cfg, nil
}

func (cl *ConfigLoader) Reload() (*AppConfig, error) {
	return cl.Load()
}

func (cl *ConfigLoader) GetConfig() (*AppConfig, error) {
	cl.mu.RLock()
	defer cl.mu.RUnlock()

	if cl.config == nil {
		return nil, fmt.Errorf("config not loaded, call Load() first")
	}
	return cl.config, nil
}

func (cl *ConfigLoader) SetConfig(cfg *AppConfig) error {
	if cfg == nil {
		return errors.New("config cannot be nil")
	}
	if err := cfg.Validate(); err != nil {
		return fmt.Errorf("%w: %v", ErrConfigValidation, err)
	}

	cl.mu.Lock()
	defer cl.mu.Unlock()

	cl.config = cfg
	cl.notifyWatchers()
	return nil
}

func (cl *ConfigLoader) Save() error {
	cl.mu.RLock()
	defer cl.mu.RUnlock()

	if cl.config == nil {
		return errors.New("no config to save")
	}

	if cl.configPath == "" {
		return errors.New("no config path specified")
	}

	dir := filepath.Dir(cl.configPath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("创建配置目录失败: %w", err)
	}

	data, err := json.MarshalIndent(cl.config, "", "  ")
	if err != nil {
		return fmt.Errorf("序列化配置失败: %w", err)
	}

	if err := os.WriteFile(cl.configPath, data, 0644); err != nil {
		return fmt.Errorf("写入配置文件失败: %w", err)
	}

	info, _ := os.Stat(cl.configPath)
	if info != nil {
		cl.lastModTime = info.ModTime()
	}

	return nil
}

func (cl *ConfigLoader) AddWatcher(watcher func(*AppConfig)) {
	cl.mu.Lock()
	defer cl.mu.Unlock()
	cl.watchers = append(cl.watchers, watcher)
}

func (cl *ConfigLoader) StartWatching(interval time.Duration) error {
	cl.mu.Lock()
	if cl.watching {
		cl.mu.Unlock()
		return nil
	}
	cl.watching = true
	cl.mu.Unlock()

	go cl.watchLoop(interval)
	return nil
}

func (cl *ConfigLoader) StopWatching() {
	cl.mu.Lock()
	defer cl.mu.Unlock()
	if cl.watching {
		close(cl.stopCh)
		cl.watching = false
	}
}

func (cl *ConfigLoader) watchLoop(interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-cl.stopCh:
			return
		case <-ticker.C:
			if cl.configPath == "" {
				continue
			}

			info, err := os.Stat(cl.configPath)
			if err != nil {
				continue
			}

			cl.mu.RLock()
			modTime := cl.lastModTime
			cl.mu.RUnlock()

			if info.ModTime().After(modTime) {
				newCfg, err := cl.Load()
				if err == nil && newCfg != nil {
					cl.mu.Lock()
					cl.notifyWatchers()
					cl.mu.Unlock()
				}
			}
		}
	}
}

func (cl *ConfigLoader) notifyWatchers() {
	if cl.config != nil {
		for _, w := range cl.watchers {
			w(cl.config)
		}
	}
}

func (cl *ConfigLoader) overrideFromEnv(cfg *AppConfig) error {
	overrides := getEnvOverrides()

	for fieldPath, value := range overrides {
		if err := setFieldByPath(cfg, fieldPath, value); err != nil {
			return fmt.Errorf("设置字段 %s 失败: %w", fieldPath, err)
		}
	}

	return nil
}

func getEnvOverrides() map[string]string {
	overrides := make(map[string]string)

	if v := getFirstEnv(ServerPortEnvVars); v != "" {
		overrides["Server.Port"] = v
	}
	if v := getFirstEnv(ServerHostEnvVars); v != "" {
		overrides["Server.Host"] = v
	}
	if v := getFirstEnv(LogLevelEnvVars); v != "" {
		overrides["Log.Level"] = v
	}
	if v := getFirstEnv(LogFileEnvVars); v != "" {
		overrides["Log.File"] = v
		overrides["Log.Output"] = "file"
	}
	if v := getFirstEnv(BaseDirEnvVars); v != "" {
		overrides["Storage.BaseDir"] = v
	}
	if v := getFirstEnv(KeyDirEnvVars); v != "" {
		overrides["Storage.KeyDir"] = v
	}
	if v := getFirstEnv(ResultDirEnvVars); v != "" {
		overrides["Storage.ResultDir"] = v
	}
	if v := getFirstEnv(TempDirEnvVars); v != "" {
		overrides["Storage.TempDir"] = v
	}
	if v := getFirstEnv(APIKeyEnvVars); v != "" {
		overrides["Security.APIKey"] = v
	}
	if v := getFirstEnv(EnableAuthEnvVars); v != "" {
		overrides["Security.EnableAuth"] = v
	}
	if v := getFirstEnv(MaxUploadEnvVars); v != "" {
		overrides["Security.MaxUploadSize"] = v
	}
	if v := getFirstEnv(RateLimitEnvVars); v != "" {
		overrides["Security.RateLimitPerMinute"] = v
	}
	if v := getFirstEnv(EnableEncryptionEnvVars); v != "" {
		overrides["Feature.EnableEncryption"] = v
	}
	if v := getFirstEnv(EnableBatchEnvVars); v != "" {
		overrides["Feature.EnableBatch"] = v
	}
	if v := getFirstEnv(EnablePreviewEnvVars); v != "" {
		overrides["Feature.EnablePreview"] = v
	}
	if v := getFirstEnv(EnableMaskingEnvVars); v != "" {
		overrides["Feature.EnableMasking"] = v
	}
	if v := getFirstEnv(EnableKeyRotationEnvVars); v != "" {
		overrides["Feature.EnableKeyRotation"] = v
	}

	return overrides
}

func setFieldByPath(target interface{}, path, value string) error {
	parts := strings.Split(path, ".")
	if len(parts) == 0 {
		return errors.New("empty field path")
	}

	v := reflect.ValueOf(target)
	if v.Kind() == reflect.Ptr {
		v = v.Elem()
	}

	for i, part := range parts {
		if v.Kind() != reflect.Struct {
			return fmt.Errorf("cannot navigate into non-struct at level %d", i)
		}

		field := v.FieldByName(part)
		if !field.IsValid() {
			return fmt.Errorf("field '%s' not found", part)
		}

		if i == len(parts)-1 {
			return setValue(field, value)
		}

		if field.Kind() == reflect.Ptr {
			if field.IsNil() {
				field.Set(reflect.New(field.Type().Elem()))
			}
			v = field.Elem()
		} else {
			v = field
		}
	}

	return nil
}

func setValue(field reflect.Value, value string) error {
	if !field.CanSet() {
		return fmt.Errorf("field is not settable")
	}

	switch field.Kind() {
	case reflect.String:
		field.SetString(value)
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		n, err := strconv.ParseInt(value, 10, 64)
		if err != nil {
			return fmt.Errorf("cannot parse '%s' as int: %w", value, err)
		}
		field.SetInt(n)
	case reflect.Float32, reflect.Float64:
		f, err := strconv.ParseFloat(value, 64)
		if err != nil {
			return fmt.Errorf("cannot parse '%s' as float: %w", value, err)
		}
		field.SetFloat(f)
	case reflect.Bool:
		b, err := strconv.ParseBool(value)
		if err != nil {
			return fmt.Errorf("cannot parse '%s' as bool: %w", value, err)
		}
		field.SetBool(b)
	case reflect.Slice:
		if field.Type().Elem().Kind() == reflect.String {
			parts := strings.Split(value, ",")
			field.Set(reflect.ValueOf(parts))
		} else {
			return fmt.Errorf("unsupported slice element type: %s", field.Type().Elem().Kind())
		}
	default:
		return fmt.Errorf("unsupported field type: %s", field.Kind())
	}

	return nil
}

func LoadConfigFromFile(path string) (*AppConfig, error) {
	loader := NewConfigLoader(path)
	return loader.Load()
}

func LoadConfigFromEnv() (*AppConfig, error) {
	defaults := NewDefaults()
	cfg := defaults.ToAppConfig()

	if err := getEnvOverridesAndApply(cfg); err != nil {
		return nil, err
	}

	if err := cfg.Validate(); err != nil {
		return nil, err
	}

	return cfg, nil
}

func LoadOrCreateConfig(path string) (*AppConfig, error) {
	loader := NewConfigLoader(path)
	cfg, err := loader.Load()
	if err != nil {
		if errors.Is(err, ErrConfigNotFound) {
			defaults := NewDefaults()
			cfg = defaults.ToAppConfig()
			if err := loader.Save(); err != nil {
				return nil, err
			}
			return cfg, nil
		}
		return nil, err
	}
	return cfg, nil
}

func getEnvOverridesAndApply(cfg *AppConfig) error {
	overrides := getEnvOverrides()
	for fieldPath, value := range overrides {
		if err := setFieldByPath(cfg, fieldPath, value); err != nil {
			return err
		}
	}
	return nil
}