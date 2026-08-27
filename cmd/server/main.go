package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"privacy-mask/internal/config"
	"privacy-mask/internal/handler"
	"privacy-mask/internal/service"
	"privacy-mask/internal/store"
	"privacy-mask/pkg/crypto"
	"privacy-mask/pkg/fieldident"
	"privacy-mask/pkg/keymanager"
	"privacy-mask/pkg/logger"
	"privacy-mask/pkg/masker"
	"privacy-mask/pkg/metrics"
	"privacy-mask/pkg/middleware"
	"privacy-mask/pkg/router"
)

func main() {
	log.Println("[privacy-mask] Starting privacy-mask service...")

	cfgPath := config.GetConfigPath()
	cfg, err := config.LoadConfig(cfgPath)
	if err != nil {
		log.Fatalf("[privacy-mask] Failed to load config: %v", err)
	}

	initLogger(cfg)
	log := logger.GetLogger()

	log.Infof("Configuration loaded: app=%s, version=%s, port=%d",
		cfg.AppName, cfg.Version, cfg.Server.Port)

	if err := ensureStaticDir(); err != nil {
		log.Warnf("Failed to create static directory: %v", err)
	}

	stores, err := initStores(cfg, log)
	if err != nil {
		log.Fatalf("Failed to initialize stores: %v", err)
	}

	maskEngine, err := initMaskEngine(log)
	if err != nil {
		log.Fatalf("Failed to initialize mask engine: %v", err)
	}

	cryptoEngine, keyManager, err := initCryptoComponents(cfg, log)
	if err != nil {
		log.Fatalf("Failed to initialize crypto components: %v", err)
	}

	fieldIdent := fieldident.NewFieldIdentifier()

	services, err := initServices(stores, maskEngine, cryptoEngine, keyManager, fieldIdent, log)
	if err != nil {
		log.Fatalf("Failed to initialize services: %v", err)
	}

	if err := seedDefaultRules(stores, maskEngine, log); err != nil {
		log.Warnf("Failed to seed default rules: %v", err)
	}

	handlers := initHandlers(services, stores, log)

	metricsCollector := metrics.NewMetrics()

r := router.NewRouter()

setupRoutes(r, handlers, metricsCollector, cfg)

	addr := cfg.GetServerAddr()

	go func() {
		log.Infof("Server listening on %s", addr)
		if err := r.Start(addr); err != nil {
			log.Errorf("Server failed to start: %v", err)
			os.Exit(1)
		}
	}()

	if err := waitForServer(addr, log); err != nil {
		log.Errorf("Server not ready: %v", err)
	}

	log.Infof("privacy-mask service started successfully on %s", addr)

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	sig := <-quit
	log.Infof("Received signal: %v, shutting down gracefully...", sig)

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := shutdown(shutdownCtx, r, cfg, log, keyManager, stores); err != nil {
		log.Errorf("Error during shutdown: %v", err)
	}

	log.Info("privacy-mask service stopped")
}

func initLogger(cfg *config.AppConfig) {
	level := logger.LevelInfo
	switch cfg.GetLogLevel() {
	case "debug":
		level = logger.LevelDebug
	case "info":
		level = logger.LevelInfo
	case "warn":
		level = logger.LevelWarn
	case "error":
		level = logger.LevelError
	case "fatal":
		level = logger.LevelFatal
	}
	logger.SetLevel(level)
	logger.SetShowSource(cfg.Log.ShowSource)
}

func ensureStaticDir() error {
	staticDir := "./static"
	if err := os.MkdirAll(staticDir, 0755); err != nil {
		return err
	}
	return nil
}

func initStores(cfg *config.AppConfig, log *logger.Logger) (*Stores, error) {
	logStore := store.NewMemoryLogStore(10000)
	log.Infof("Log store initialized (capacity: 10000)")

	fileStore := store.NewMemoryFileStore(cfg.Security.MaxUploadSize)
	log.Infof("File store initialized (max size: %d bytes)", cfg.Security.MaxUploadSize)

	ruleStore := store.NewMemoryMaskRuleStore()
	log.Infof("Mask rule store initialized")

	return &Stores{
		LogStore:  logStore,
		FileStore: fileStore,
		RuleStore: ruleStore,
	}, nil
}

type Stores struct {
	LogStore  store.LogStore
	FileStore store.FileStore
	RuleStore store.MaskRuleStore
}

func initMaskEngine(log *logger.Logger) (masker.Masker, error) {
	m := masker.NewMasker()
	log.Info("Mask engine initialized")
	return m, nil
}

func initCryptoComponents(cfg *config.AppConfig, log *logger.Logger) (*crypto.Engine, keymanager.KeyManager, error) {
	engine, err := crypto.NewEngine(crypto.ModeGCM)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to create crypto engine: %w", err)
	}
	log.Info("Crypto engine initialized (mode: GCM)")

	keyDir := cfg.GetKeyDir()
	if err := os.MkdirAll(keyDir, 0755); err != nil {
		return nil, nil, fmt.Errorf("failed to create key directory: %w", err)
	}

	keyStorePath := filepath.Join(keyDir, "keys.json")
	keyMgr, err := keymanager.NewKeyManager(keyStorePath)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to create key manager: %w", err)
	}
	log.Infof("Key manager initialized (storage: %s)", keyStorePath)

	return engine, keyMgr, nil
}

type Services struct {
	MaskService   *service.MaskService
	CryptoService *service.CryptoService
	BatchService  *service.BatchService
	LogService    *service.LogService
	FieldService  *service.FieldService
}

func initServices(
	stores *Stores,
	maskEngine masker.Masker,
	cryptoEngine *crypto.Engine,
	keyMgr keymanager.KeyManager,
	fieldIdent *fieldident.FieldIdentifier,
	log *logger.Logger,
) (*Services, error) {
	maskService := service.NewMaskService(maskEngine, stores.RuleStore, stores.LogStore, log)
	log.Info("Mask service initialized")

	cryptoService := service.NewCryptoService(cryptoEngine, keyMgr, stores.LogStore, log)
	log.Info("Crypto service initialized")

	batchService := service.NewBatchService(maskEngine, cryptoEngine, keyMgr, stores.FileStore, stores.LogStore, log, 4)
	log.Info("Batch service initialized (max workers: 4)")

	logService := service.NewLogService(stores.LogStore, log)
	log.Info("Log service initialized")

	fieldService := service.NewFieldService(fieldIdent, log)
	log.Info("Field service initialized")

	return &Services{
		MaskService:   maskService,
		CryptoService: cryptoService,
		BatchService:  batchService,
		LogService:    logService,
		FieldService:  fieldService,
	}, nil
}

func seedDefaultRules(stores *Stores, maskEngine masker.Masker, log *logger.Logger) error {
	defaultRuleDefs := getDefaultRuleDefs()

	for _, rule := range defaultRuleDefs {
		maskEngine.RegisterRule(rule.MaskType, func(value string) (string, error) {
			return applyMaskRule(value, rule)
		})
		log.Infof("Registered default rule: %s (type: %s)", rule.Name, rule.MaskType)
	}

	if err := stores.RuleStore.ProvisionDefaults(); err != nil {
		return fmt.Errorf("failed to provision default rules: %w", err)
	}

	defaultRules, err := stores.RuleStore.GetDefaultRules()
	if err != nil {
		return fmt.Errorf("failed to get default rules: %w", err)
	}

	log.Infof("Seeded %d default mask rules", len(defaultRules))
	return nil
}

func getDefaultRuleDefs() []*store.MaskRuleConfig {
	return []*store.MaskRuleConfig{
		{
			Name:      "手机号脱敏",
			MaskType:  "phone_custom",
			MaskChar:  "*",
			KeepHead:  3,
			KeepTail:  4,
			IsDefault: true,
		},
		{
			Name:      "身份证号脱敏",
			MaskType:  "idcard_custom",
			MaskChar:  "*",
			KeepHead:  6,
			KeepTail:  4,
			IsDefault: true,
		},
		{
			Name:      "邮箱脱敏",
			MaskType:  "email_custom",
			MaskChar:  "*",
			KeepHead:  1,
			KeepTail:  0,
			IsDefault: true,
		},
		{
			Name:      "银行卡号脱敏",
			MaskType:  "bankcard_custom",
			MaskChar:  "*",
			KeepHead:  4,
			KeepTail:  4,
			IsDefault: true,
		},
		{
			Name:      "姓名脱敏",
			MaskType:  "name_custom",
			MaskChar:  "*",
			KeepHead:  1,
			KeepTail:  1,
			IsDefault: true,
		},
		{
			Name:      "地址脱敏",
			MaskType:  "address_custom",
			MaskChar:  "*",
			KeepHead:  2,
			KeepTail:  2,
			IsDefault: true,
		},
		{
			Name:      "IP地址脱敏",
			MaskType:  "ip_custom",
			MaskChar:  "*",
			KeepHead:  2,
			KeepTail:  0,
			IsDefault: true,
		},
		{
			Name:      "密码脱敏",
			MaskType:  "password_custom",
			MaskChar:  "*",
			KeepHead:  0,
			KeepTail:  0,
			MaskCount: 8,
			IsDefault: true,
		},
		{
			Name:      "通用脱敏",
			MaskType:  "generic_custom",
			MaskChar:  "*",
			KeepHead:  1,
			KeepTail:  1,
			IsDefault: true,
		},
	}
}

func applyMaskRule(value string, rule *store.MaskRuleConfig) (string, error) {
	if value == "" {
		return value, nil
	}

	runes := []rune(value)
	total := len(runes)

	keepHead := rule.KeepHead
	keepTail := rule.KeepTail

	if keepHead+keepTail >= total {
		return value, nil
	}

	maskCount := rule.MaskCount
	if maskCount <= 0 {
		maskCount = total - keepHead - keepTail
	}

	if maskCount <= 0 {
		return value, nil
	}

	maskChar := rule.MaskChar
	if maskChar == "" {
		maskChar = "*"
	}

	var sb strings.Builder
	sb.WriteString(string(runes[:keepHead]))
	sb.WriteString(strings.Repeat(maskChar, maskCount))
	sb.WriteString(string(runes[total-keepTail:]))

	return sb.String(), nil
}

func initHandlers(services *Services, stores *Stores, log *logger.Logger) *Handlers {
	return &Handlers{
		MaskHandler:   handler.NewMaskHandler(services.MaskService, stores.LogStore, log),
		CryptoHandler: handler.NewCryptoHandler(services.CryptoService, log),
		BatchHandler:  handler.NewBatchHandler(services.BatchService, stores.FileStore, log),
		LogHandler:    handler.NewLogHandler(services.LogService, log),
		FieldHandler:  handler.NewFieldHandler(services.FieldService, log),
		HealthHandler: handler.NewHealthHandler(),
	}
}

type Handlers struct {
	MaskHandler   *handler.MaskHandler
	CryptoHandler *handler.CryptoHandler
	BatchHandler  *handler.BatchHandler
	LogHandler    *handler.LogHandler
	FieldHandler  *handler.FieldHandler
	HealthHandler *handler.HealthHandler
}

func convertMiddleware(mw middleware.Middleware) router.Middleware {
	return func(next router.HandlerFunc) router.HandlerFunc {
		wrapped := mw(http.HandlerFunc(next))
		return router.HandlerFunc(wrapped)
	}
}

func setupRoutes(
	r *router.Router,
	h *Handlers,
	metricsCollector *metrics.Metrics,
	cfg *config.AppConfig,
) {
	r.AddMiddleware(convertMiddleware(middleware.RequestIDMiddleware()))
	r.AddMiddleware(convertMiddleware(middleware.RecoveryMiddleware()))
	r.AddMiddleware(convertMiddleware(middleware.CORSMiddlewareDefault()))
	r.AddMiddleware(convertMiddleware(middleware.LoggingMiddleware()))

	if cfg.Security.RateLimitPerMinute > 0 {
		r.AddMiddleware(convertMiddleware(middleware.RateLimitMiddleware(
			float64(cfg.Security.RateLimitPerMinute)/60.0,
			float64(cfg.Security.RateLimitPerMinute),
		)))
	}

	v1Group := r.Group("/api/v1")

	v1Group.Get("/health", h.HealthHandler.HealthCheck)
	v1Group.Get("/health/ready", h.HealthHandler.ReadyCheck)

	v1Group.Post("/mask", h.MaskHandler.Mask)
	v1Group.Post("/mask/batch", h.MaskHandler.BatchMask)
	v1Group.Get("/mask/rules", h.MaskHandler.ListRules)
	v1Group.Post("/mask/rules", h.MaskHandler.CreateRule)
	v1Group.Put("/mask/rules/{id}", h.MaskHandler.UpdateRule)
	v1Group.Delete("/mask/rules/{id}", h.MaskHandler.DeleteRule)

	v1Group.Post("/crypto/encrypt", h.CryptoHandler.Encrypt)
	v1Group.Post("/crypto/decrypt", h.CryptoHandler.Decrypt)
	v1Group.Post("/crypto/keys", h.CryptoHandler.GenerateKey)
	v1Group.Get("/crypto/keys", h.CryptoHandler.ListKeys)
	v1Group.Get("/crypto/keys/{id}", h.CryptoHandler.GetKey)
	v1Group.Put("/crypto/keys/{id}/rotate", h.CryptoHandler.RotateKey)
	v1Group.Delete("/crypto/keys/{id}", h.CryptoHandler.DeleteKey)

	v1Group.Post("/batch/upload", h.BatchHandler.UploadFile)
	v1Group.Post("/batch/process", h.BatchHandler.ProcessFile)
	v1Group.Get("/batch/jobs", h.BatchHandler.ListJobs)
	v1Group.Get("/batch/jobs/{id}", h.BatchHandler.GetJobStatus)
	v1Group.Post("/batch/jobs/{id}/cancel", h.BatchHandler.CancelJob)
	v1Group.Get("/batch/files/{id}/preview", h.BatchHandler.PreviewFile)
	v1Group.Get("/batch/files/{id}/download", h.BatchHandler.DownloadFile)

	v1Group.Get("/logs", h.LogHandler.QueryLogs)
	v1Group.Get("/logs/{id}", h.LogHandler.GetLog)
	v1Group.Get("/logs/statistics", h.LogHandler.GetStatistics)
	v1Group.Delete("/logs/{id}", h.LogHandler.DeleteLog)
	v1Group.Get("/logs/export", h.LogHandler.ExportLogs)

	v1Group.Post("/fields/detect", h.FieldHandler.DetectFields)
	v1Group.Post("/fields/validate", h.FieldHandler.ValidateMappings)

	v1Group.Get("/metrics", func(w http.ResponseWriter, r *http.Request) {
		metricsCollector.ServeHTTP(w, r)
	})

	r.Static("/static", "./static")

	log.Printf("Routes registered: %d routes", r.RouteCount())
}

func waitForServer(addr string, log *logger.Logger) error {
	maxRetries := 5
	for i := 0; i < maxRetries; i++ {
		time.Sleep(100 * time.Millisecond)
		log.Debugf("Waiting for server to be ready... (%d/%d)", i+1, maxRetries)
	}
	return nil
}

func shutdown(
	ctx context.Context,
	r *router.Router,
	cfg *config.AppConfig,
	log *logger.Logger,
	keyMgr keymanager.KeyManager,
	stores *Stores,
) error {
	log.Info("Shutting down HTTP server...")
	if err := r.Shutdown(ctx); err != nil {
		log.Errorf("Error shutting down HTTP server: %v", err)
	} else {
		log.Info("HTTP server shut down successfully")
	}

	log.Info("Closing key manager...")
	if err := keyMgr.Close(); err != nil {
		log.Errorf("Error closing key manager: %v", err)
	} else {
		log.Info("Key manager closed")
	}

	log.Info("Performing cleanup...")
	cleanupCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	cutoff := time.Now().Add(-24 * time.Hour)
	if count, err := stores.LogStore.Cleanup(cutoff); err != nil {
		log.Warnf("Failed to cleanup old logs: %v", err)
	} else if count > 0 {
		log.Infof("Cleaned up %d old log entries", count)
	}

	if count, err := stores.FileStore.CleanupExpired(); err != nil {
		log.Warnf("Failed to cleanup expired files: %v", err)
	} else if count > 0 {
		log.Infof("Cleaned up %d expired files", count)
	}

	<-cleanupCtx.Done()
	log.Info("Shutdown complete")
	return nil
}