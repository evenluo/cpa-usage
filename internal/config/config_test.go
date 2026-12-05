package config

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"cpa-usage/internal/cpa"
)

var configEnvKeys = []string{
	"APP_PORT", "APP_BASE_PATH", "WORK_DIR", "CPA_BASE_URL", "CPA_MANAGEMENT_KEY", "POLL_INTERVAL",
	"USAGE_SYNC_MODE", "REDIS_QUEUE_ADDR", "REDIS_QUEUE_TLS", "REDIS_QUEUE_BATCH_SIZE", "REDIS_QUEUE_IDLE_INTERVAL",
	"USAGE_ROLLUP_BACKFILL_BATCH_HOURS", "USAGE_ROLLUP_BACKFILL_IDLE_INTERVAL", "USAGE_ROLLUP_BACKFILL_ERROR_BACKOFF",
	"SQLITE_PATH", "BACKUP_ENABLED", "BACKUP_DIR", "BACKUP_INTERVAL", "BACKUP_RETENTION_DAYS",
	"REQUEST_TIMEOUT", "LOG_LEVEL", "LOG_FILE_ENABLED", "LOG_DIR", "LOG_RETENTION_DAYS",
	"AUTH_ENABLED", "CPA_USAGE_LOGIN_PASSWORD", "AUTH_SESSION_TTL", "TRUSTED_PROXIES", "TZ", "TLS_SKIP_VERIFY",
	"AUTH_SESSION_SECRET", "AUTH_SESSION_COOKIE_NAME", "AUTH_SESSION_COOKIE_DOMAIN", "AUTH_SESSION_COOKIE_PATH",
}

func TestMain(m *testing.M) {
	previousEnv := make(map[string]string, len(configEnvKeys))
	previousPresent := make(map[string]bool, len(configEnvKeys))
	for _, key := range configEnvKeys {
		previousEnv[key], previousPresent[key] = os.LookupEnv(key)
		if err := os.Unsetenv(key); err != nil {
			panic(err)
		}
	}
	code := m.Run()
	for _, key := range configEnvKeys {
		if previousPresent[key] {
			if err := os.Setenv(key, previousEnv[key]); err != nil {
				panic(err)
			}
			continue
		}
		if err := os.Unsetenv(key); err != nil {
			panic(err)
		}
	}
	os.Exit(code)
}

func withIsolatedEnvFiles(t *testing.T) {
	t.Helper()
	previousEnv := make(map[string]string, len(configEnvKeys))
	previousPresent := make(map[string]bool, len(configEnvKeys))
	for _, key := range configEnvKeys {
		previousEnv[key], previousPresent[key] = os.LookupEnv(key)
		if err := os.Unsetenv(key); err != nil {
			t.Fatalf("unset %s: %v", key, err)
		}
	}
	t.Cleanup(func() {
		for _, key := range configEnvKeys {
			if previousPresent[key] {
				if err := os.Setenv(key, previousEnv[key]); err != nil {
					t.Fatalf("restore %s: %v", key, err)
				}
				continue
			}
			if err := os.Unsetenv(key); err != nil {
				t.Fatalf("unset %s: %v", key, err)
			}
		}
	})
	cwd := t.TempDir()
	exeDir := t.TempDir()
	previousExecutableDir := executableDir
	previousWorkingDir, err := os.Getwd()
	if err != nil {
		t.Fatalf("get cwd: %v", err)
	}
	t.Cleanup(func() {
		executableDir = previousExecutableDir
		if err := os.Chdir(previousWorkingDir); err != nil {
			t.Fatalf("restore cwd: %v", err)
		}
	})
	if err := os.Chdir(cwd); err != nil {
		t.Fatalf("chdir: %v", err)
	}
	executableDir = func() (string, error) { return exeDir, nil }
}

func TestLoadFromEnvAppliesDefaults(t *testing.T) {
	t.Setenv("CPA_BASE_URL", "http://127.0.0.1:"+cpa.ManagementRedisDefaultPort)
	t.Setenv("CPA_MANAGEMENT_KEY", "secret")

	cfg, err := Load(LoadOptions{})
	if err != nil {
		t.Fatalf("LoadFromEnv returned error: %v", err)
	}

	if cfg.AppPort != "8080" {
		t.Fatalf("expected default app port 8080, got %s", cfg.AppPort)
	}
	if cfg.AppBasePath != "" {
		t.Fatalf("expected default app base path to be empty, got %q", cfg.AppBasePath)
	}
	if cfg.TrustedProxies != nil {
		t.Fatalf("expected trusted proxies to be unset by default, got %v", cfg.TrustedProxies)
	}
	if !cfg.BackupEnabled {
		t.Fatal("expected backup to be enabled by default")
	}
	if cfg.WorkDir != filepath.Join(".", "data") {
		t.Fatalf("expected default work dir ./data, got %s", cfg.WorkDir)
	}
	if cfg.BackupDir != filepath.Join("data", "backups") {
		t.Fatalf("expected default backup dir data/backups, got %s", cfg.BackupDir)
	}
	if cfg.BackupInterval != 24*time.Hour {
		t.Fatalf("expected default backup interval 24h, got %s", cfg.BackupInterval)
	}
	if cfg.BackupRetentionDays != 7 {
		t.Fatalf("expected default backup retention 7 days, got %d", cfg.BackupRetentionDays)
	}
	if cfg.RequestTimeout != 30*time.Second {
		t.Fatalf("expected default request timeout 30s, got %s", cfg.RequestTimeout)
	}
	if cfg.SQLitePath != filepath.Join("data", "app.db") {
		t.Fatalf("expected default sqlite path data/app.db, got %s", cfg.SQLitePath)
	}
	if cfg.AuthEnabled {
		t.Fatal("expected auth to be disabled by default")
	}
	if cfg.AuthSessionTTL != 7*24*time.Hour {
		t.Fatalf("expected default auth session ttl 168h, got %s", cfg.AuthSessionTTL)
	}
	if cfg.AuthSessionSecret != "" {
		t.Fatalf("expected default auth session secret to be empty, got %q", cfg.AuthSessionSecret)
	}
	if cfg.AuthSessionCookieName != "cpa_usage_session" {
		t.Fatalf("expected default auth session cookie name cpa_usage_session, got %q", cfg.AuthSessionCookieName)
	}
	if cfg.AuthSessionCookieDomain != "" || cfg.AuthSessionCookiePath != "" {
		t.Fatalf("expected default auth session cookie scope to be empty, got domain=%q path=%q", cfg.AuthSessionCookieDomain, cfg.AuthSessionCookiePath)
	}
	if cfg.TLSSkipVerify {
		t.Fatal("expected TLS skip verify to be disabled by default")
	}
	if cfg.RedisQueueTLS {
		t.Fatal("expected redis queue TLS to be disabled by default")
	}
	if cfg.RedisQueueAddr != "" {
		t.Fatalf("expected default redis queue addr to be empty, got %q", cfg.RedisQueueAddr)
	}
	if cfg.RedisQueueKey != RedisQueueKeyDefault {
		t.Fatalf("expected default redis queue key usage, got %s", cfg.RedisQueueKey)
	}
	if cfg.RedisQueueBatchSize != 1000 {
		t.Fatalf("expected default redis queue batch size 1000, got %d", cfg.RedisQueueBatchSize)
	}
	if cfg.RedisQueueIdleInterval != time.Second {
		t.Fatalf("expected default redis queue idle interval 1s, got %s", cfg.RedisQueueIdleInterval)
	}
	if cfg.RedisQueueErrorBackoff != RedisQueueErrorBackoffDefault {
		t.Fatalf("expected default redis queue error backoff 10s, got %s", cfg.RedisQueueErrorBackoff)
	}
	if cfg.MetadataSyncInterval != MetadataSyncIntervalDefault {
		t.Fatalf("expected default metadata sync interval 30s, got %s", cfg.MetadataSyncInterval)
	}
	if cfg.UsageRollupBackfillBatchHours != UsageRollupBackfillBatchHoursDefault {
		t.Fatalf("expected default rollup backfill batch hours %d, got %d", UsageRollupBackfillBatchHoursDefault, cfg.UsageRollupBackfillBatchHours)
	}
	if cfg.UsageRollupBackfillIdleInterval != UsageRollupBackfillIdleIntervalDefault {
		t.Fatalf("expected default rollup backfill idle interval %s, got %s", UsageRollupBackfillIdleIntervalDefault, cfg.UsageRollupBackfillIdleInterval)
	}
	if cfg.UsageRollupBackfillErrorBackoff != UsageRollupBackfillErrorBackoffDefault {
		t.Fatalf("expected default rollup backfill error backoff %s, got %s", UsageRollupBackfillErrorBackoffDefault, cfg.UsageRollupBackfillErrorBackoff)
	}
	if !cfg.LogFileEnabled {
		t.Fatal("expected log file output to be enabled by default")
	}
	if cfg.LogDir != filepath.Join("data", "logs") {
		t.Fatalf("expected default log dir data/logs, got %s", cfg.LogDir)
	}
	if cfg.LogRetentionDays != 7 {
		t.Fatalf("expected default log retention 7 days, got %d", cfg.LogRetentionDays)
	}
}

func TestLoadReadsSpecifiedEnvFile(t *testing.T) {
	withIsolatedEnvFiles(t)
	envDir := t.TempDir()
	envPath := filepath.Join(envDir, "custom.env")
	if err := os.WriteFile(envPath, []byte("CPA_BASE_URL=https://from-file.example.com\nCPA_MANAGEMENT_KEY=from-file\nAPP_PORT=9091\nWORK_DIR=./custom-data\n"), 0o600); err != nil {
		t.Fatalf("write env file: %v", err)
	}

	cfg, err := Load(LoadOptions{EnvFile: envPath})
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}

	if cfg.CPABaseURL != "https://from-file.example.com" || cfg.CPAManagementKey != "from-file" || cfg.AppPort != "9091" || cfg.WorkDir != filepath.Join(envDir, "custom-data") || cfg.SQLitePath != filepath.Join(envDir, "custom-data", "app.db") || cfg.LogDir != filepath.Join(envDir, "custom-data", "logs") || cfg.BackupDir != filepath.Join(envDir, "custom-data", "backups") {
		t.Fatalf("expected config values from specified env file, got %+v", cfg)
	}
}

func TestLoadResolvesRelativeEnvFilePathBase(t *testing.T) {
	withIsolatedEnvFiles(t)
	cwd := t.TempDir()
	previousWorkingDir, err := os.Getwd()
	if err != nil {
		t.Fatalf("get cwd: %v", err)
	}
	t.Cleanup(func() {
		if err := os.Chdir(previousWorkingDir); err != nil {
			t.Fatalf("restore cwd: %v", err)
		}
	})
	if err := os.Chdir(cwd); err != nil {
		t.Fatalf("chdir: %v", err)
	}
	if err := os.Mkdir("config", 0o755); err != nil {
		t.Fatalf("mkdir config: %v", err)
	}
	if err := os.WriteFile(filepath.Join("config", "app.env"), []byte("CPA_BASE_URL=https://relative-env.example.com\nCPA_MANAGEMENT_KEY=relative\nWORK_DIR=./data\n"), 0o600); err != nil {
		t.Fatalf("write env file: %v", err)
	}

	cfg, err := Load(LoadOptions{EnvFile: filepath.Join("config", "app.env")})
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}

	envFileAbsolutePath, err := filepath.Abs(filepath.Join("config", "app.env"))
	if err != nil {
		t.Fatalf("resolve env file path: %v", err)
	}
	expectedWorkDir := filepath.Join(filepath.Dir(envFileAbsolutePath), "data")
	if cfg.WorkDir != expectedWorkDir || cfg.SQLitePath != filepath.Join(expectedWorkDir, "app.db") || cfg.LogDir != filepath.Join(expectedWorkDir, "logs") || cfg.BackupDir != filepath.Join(expectedWorkDir, "backups") {
		t.Fatalf("expected paths under %q, got %+v", expectedWorkDir, cfg)
	}
}

func TestLoadIgnoresLegacyPathOverrides(t *testing.T) {
	withIsolatedEnvFiles(t)
	envDir := t.TempDir()
	envPath := filepath.Join(envDir, "legacy.env")
	content := "CPA_BASE_URL=https://legacy.example.com\nCPA_MANAGEMENT_KEY=legacy\nWORK_DIR=./work\nSQLITE_PATH=./legacy/app.db\nLOG_DIR=./legacy/logs\nBACKUP_DIR=./legacy/backups\n"
	if err := os.WriteFile(envPath, []byte(content), 0o600); err != nil {
		t.Fatalf("write env file: %v", err)
	}

	cfg, err := Load(LoadOptions{EnvFile: envPath})
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}

	expectedWorkDir := filepath.Join(envDir, "work")
	if cfg.WorkDir != expectedWorkDir || cfg.SQLitePath != filepath.Join(expectedWorkDir, "app.db") || cfg.LogDir != filepath.Join(expectedWorkDir, "logs") || cfg.BackupDir != filepath.Join(expectedWorkDir, "backups") {
		t.Fatalf("expected legacy path overrides to be ignored, got %+v", cfg)
	}
}

func TestLoadRejectsMissingSpecifiedEnvFile(t *testing.T) {
	missingPath := filepath.Join(t.TempDir(), "missing.env")

	_, err := Load(LoadOptions{EnvFile: missingPath})
	if err == nil || !strings.Contains(err.Error(), "stat env file") {
		t.Fatalf("expected missing specified env file error, got %v", err)
	}
}

func TestLoadFallsBackToExecutableDirEnv(t *testing.T) {
	withIsolatedEnvFiles(t)
	exeDir, err := executableDir()
	if err != nil {
		t.Fatalf("get executable dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(exeDir, ".env"), []byte("CPA_BASE_URL=https://from-exe.example.com\nCPA_MANAGEMENT_KEY=from-exe\nWORK_DIR=./data\n"), 0o600); err != nil {
		t.Fatalf("write executable env file: %v", err)
	}

	cfg, err := Load(LoadOptions{})
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}

	if cfg.CPABaseURL != "https://from-exe.example.com" || cfg.CPAManagementKey != "from-exe" || cfg.WorkDir != filepath.Join(exeDir, "data") || cfg.SQLitePath != filepath.Join(exeDir, "data", "app.db") || cfg.LogDir != filepath.Join(exeDir, "data", "logs") || cfg.BackupDir != filepath.Join(exeDir, "data", "backups") {
		t.Fatalf("expected config values from executable dir env, got %+v", cfg)
	}
}

func TestDefaultTimeZoneIsLoadable(t *testing.T) {
	location, err := time.LoadLocation(DefaultTimeZone)
	if err != nil {
		t.Fatalf("expected default timezone %s to be loadable: %v", DefaultTimeZone, err)
	}
	if location.String() != DefaultTimeZone {
		t.Fatalf("expected location %s, got %s", DefaultTimeZone, location)
	}
}

func TestLoadFromEnvAppliesDefaultTimeZone(t *testing.T) {
	previousLocal := time.Local
	t.Cleanup(func() { time.Local = previousLocal })
	t.Setenv("TZ", "")
	t.Setenv("CPA_BASE_URL", "http://127.0.0.1:"+cpa.ManagementRedisDefaultPort)
	t.Setenv("CPA_MANAGEMENT_KEY", "secret")

	_, err := Load(LoadOptions{})
	if err != nil {
		t.Fatalf("LoadFromEnv returned error: %v", err)
	}

	if time.Local.String() != "Asia/Shanghai" {
		t.Fatalf("expected default local timezone Asia/Shanghai, got %s", time.Local)
	}
}

func TestLoadFromEnvHonorsExplicitTimeZone(t *testing.T) {
	previousLocal := time.Local
	t.Cleanup(func() { time.Local = previousLocal })
	t.Setenv("TZ", "UTC")
	t.Setenv("CPA_BASE_URL", "http://127.0.0.1:"+cpa.ManagementRedisDefaultPort)
	t.Setenv("CPA_MANAGEMENT_KEY", "secret")

	_, err := Load(LoadOptions{})
	if err != nil {
		t.Fatalf("LoadFromEnv returned error: %v", err)
	}

	if time.Local.String() != "UTC" {
		t.Fatalf("expected explicit local timezone UTC, got %s", time.Local)
	}
}

func TestLoadFromEnvHonorsExplicitIANATimeZone(t *testing.T) {
	previousLocal := time.Local
	t.Cleanup(func() { time.Local = previousLocal })
	t.Setenv("TZ", "America/New_York")
	t.Setenv("CPA_BASE_URL", "http://127.0.0.1:"+cpa.ManagementRedisDefaultPort)
	t.Setenv("CPA_MANAGEMENT_KEY", "secret")

	_, err := Load(LoadOptions{})
	if err != nil {
		t.Fatalf("LoadFromEnv returned error: %v", err)
	}

	if time.Local.String() != "America/New_York" {
		t.Fatalf("expected explicit local timezone America/New_York, got %s", time.Local)
	}
}

func TestLoadFromEnvRejectsInvalidTimeZone(t *testing.T) {
	previousLocal := time.Local
	t.Cleanup(func() { time.Local = previousLocal })
	t.Setenv("TZ", "Not/AZone")
	t.Setenv("CPA_BASE_URL", "http://127.0.0.1:"+cpa.ManagementRedisDefaultPort)
	t.Setenv("CPA_MANAGEMENT_KEY", "secret")

	_, err := Load(LoadOptions{})
	if err == nil || !strings.Contains(err.Error(), "TZ is invalid") {
		t.Fatalf("expected invalid TZ error, got %v", err)
	}
}

func TestLoadFromEnvRequiresCriticalValues(t *testing.T) {
	withIsolatedEnvFiles(t)

	t.Run("missing base url", func(t *testing.T) {
		t.Setenv("CPA_MANAGEMENT_KEY", "secret")

		_, err := Load(LoadOptions{})
		if err == nil || err.Error() != "CPA_BASE_URL is required" {
			t.Fatalf("expected CPA_BASE_URL required error, got %v", err)
		}
	})

	t.Run("missing management key", func(t *testing.T) {
		t.Setenv("CPA_BASE_URL", "http://127.0.0.1:"+cpa.ManagementRedisDefaultPort)

		_, err := Load(LoadOptions{})
		if err == nil || err.Error() != "CPA_MANAGEMENT_KEY is required" {
			t.Fatalf("expected CPA_MANAGEMENT_KEY required error, got %v", err)
		}
	})

	t.Run("missing login password when auth enabled", func(t *testing.T) {
		t.Setenv("CPA_BASE_URL", "http://127.0.0.1:"+cpa.ManagementRedisDefaultPort)
		t.Setenv("CPA_MANAGEMENT_KEY", "secret")
		t.Setenv("AUTH_ENABLED", "true")

		_, err := Load(LoadOptions{})
		if err == nil || err.Error() != "CPA_USAGE_LOGIN_PASSWORD is required when AUTH_ENABLED is true" {
			t.Fatalf("expected CPA_USAGE_LOGIN_PASSWORD required error, got %v", err)
		}
	})

	t.Run("short auth session secret when auth enabled", func(t *testing.T) {
		t.Setenv("CPA_BASE_URL", "http://127.0.0.1:"+cpa.ManagementRedisDefaultPort)
		t.Setenv("CPA_MANAGEMENT_KEY", "secret")
		t.Setenv("AUTH_ENABLED", "true")
		t.Setenv("CPA_USAGE_LOGIN_PASSWORD", "secret")
		t.Setenv("AUTH_SESSION_SECRET", "short")

		_, err := Load(LoadOptions{})
		if err == nil || err.Error() != "AUTH_SESSION_SECRET must be at least 32 characters when set" {
			t.Fatalf("expected AUTH_SESSION_SECRET length error, got %v", err)
		}
	})

	t.Run("invalid auth session cookie path", func(t *testing.T) {
		t.Setenv("CPA_BASE_URL", "http://127.0.0.1:"+cpa.ManagementRedisDefaultPort)
		t.Setenv("CPA_MANAGEMENT_KEY", "secret")
		t.Setenv("AUTH_SESSION_COOKIE_PATH", "usage")

		_, err := Load(LoadOptions{})
		if err == nil || err.Error() != "AUTH_SESSION_COOKIE_PATH is invalid: must start with '/'" {
			t.Fatalf("expected AUTH_SESSION_COOKIE_PATH validation error, got %v", err)
		}
	})
}

func TestLoadFromEnvIgnoresRemovedLegacySyncEnvVars(t *testing.T) {
	t.Setenv("CPA_BASE_URL", "http://127.0.0.1:"+cpa.ManagementRedisDefaultPort)
	t.Setenv("CPA_MANAGEMENT_KEY", "secret")
	t.Setenv("USAGE_SYNC_MODE", "invalid")
	t.Setenv("POLL_INTERVAL", "not-a-duration")

	_, err := Load(LoadOptions{})
	if err != nil {
		t.Fatalf("LoadFromEnv should ignore removed legacy sync env vars, got error: %v", err)
	}
}

func TestLoadFromEnvUsesRedisQueueAddrOverride(t *testing.T) {
	t.Setenv("CPA_BASE_URL", "https://cpa.example.com")
	t.Setenv("CPA_MANAGEMENT_KEY", "secret")
	t.Setenv("REDIS_QUEUE_ADDR", "redis-stream.example.com:6380")

	cfg, err := Load(LoadOptions{})
	if err != nil {
		t.Fatalf("LoadFromEnv returned error: %v", err)
	}

	if cfg.RedisQueueAddr != "redis-stream.example.com:6380" {
		t.Fatalf("expected redis queue addr override, got %q", cfg.RedisQueueAddr)
	}
}

func TestLoadFromEnvIgnoresRemovedRedisQueueKeyOverride(t *testing.T) {
	t.Setenv("CPA_BASE_URL", "https://cpa.example.com")
	t.Setenv("CPA_MANAGEMENT_KEY", "secret")
	t.Setenv("REDIS_QUEUE_KEY", "custom-queue")

	cfg, err := Load(LoadOptions{})
	if err != nil {
		t.Fatalf("LoadFromEnv returned error: %v", err)
	}
	if cfg.RedisQueueKey != RedisQueueKeyDefault {
		t.Fatalf("expected removed redis queue key override to be ignored, got %q", cfg.RedisQueueKey)
	}
}

func TestLoadFromEnvRejectsNonPositiveRedisQueueBatchSize(t *testing.T) {
	t.Setenv("CPA_BASE_URL", "http://127.0.0.1:"+cpa.ManagementRedisDefaultPort)
	t.Setenv("CPA_MANAGEMENT_KEY", "secret")
	t.Setenv("REDIS_QUEUE_BATCH_SIZE", "0")

	_, err := Load(LoadOptions{})
	if err == nil || err.Error() != "REDIS_QUEUE_BATCH_SIZE must be positive" {
		t.Fatalf("expected REDIS_QUEUE_BATCH_SIZE validation error, got %v", err)
	}
}

func TestLoadFromEnvParsesOverrides(t *testing.T) {
	t.Setenv("CPA_BASE_URL", "http://127.0.0.1:"+cpa.ManagementRedisDefaultPort)
	t.Setenv("CPA_MANAGEMENT_KEY", "secret")
	t.Setenv("WORK_DIR", "/tmp/work")
	t.Setenv("APP_PORT", "9090")
	t.Setenv("APP_BASE_PATH", "/cpa/")
	t.Setenv("BACKUP_ENABLED", "false")
	t.Setenv("BACKUP_INTERVAL", "2h")
	t.Setenv("BACKUP_RETENTION_DAYS", "7")
	t.Setenv("REQUEST_TIMEOUT", "15s")
	t.Setenv("LOG_LEVEL", "debug")
	t.Setenv("LOG_FILE_ENABLED", "false")
	t.Setenv("LOG_RETENTION_DAYS", "14")
	t.Setenv("AUTH_ENABLED", "true")
	t.Setenv("CPA_USAGE_LOGIN_PASSWORD", "top-secret")
	t.Setenv("AUTH_SESSION_SECRET", "0123456789abcdef0123456789abcdef")
	t.Setenv("AUTH_SESSION_COOKIE_NAME", "shared_cpa_session")
	t.Setenv("AUTH_SESSION_COOKIE_DOMAIN", "cpa.example.com")
	t.Setenv("AUTH_SESSION_COOKIE_PATH", "/")
	t.Setenv("AUTH_SESSION_TTL", "12h")
	t.Setenv("TRUSTED_PROXIES", "198.51.100.10, 10.0.0.0/8")
	t.Setenv("REDIS_QUEUE_IDLE_INTERVAL", "2s")
	t.Setenv("USAGE_ROLLUP_BACKFILL_BATCH_HOURS", "12")
	t.Setenv("USAGE_ROLLUP_BACKFILL_IDLE_INTERVAL", "3s")
	t.Setenv("USAGE_ROLLUP_BACKFILL_ERROR_BACKOFF", "45s")
	t.Setenv("TLS_SKIP_VERIFY", "true")
	t.Setenv("REDIS_QUEUE_TLS", "true")

	cfg, err := Load(LoadOptions{})
	if err != nil {
		t.Fatalf("LoadFromEnv returned error: %v", err)
	}

	if !cfg.TLSSkipVerify {
		t.Fatal("expected TLS skip verify to be enabled when set to true")
	}
	if !cfg.RedisQueueTLS {
		t.Fatal("expected redis queue TLS to be enabled when set to true")
	}
	if cfg.AppPort != "9090" || cfg.AppBasePath != "/cpa" || cfg.WorkDir != "/tmp/work" || cfg.SQLitePath != filepath.Join("/tmp/work", "app.db") || cfg.BackupEnabled || cfg.BackupDir != filepath.Join("/tmp/work", "backups") || cfg.BackupInterval != 2*time.Hour || cfg.BackupRetentionDays != 7 || cfg.RequestTimeout != 15*time.Second || cfg.LogLevel != "debug" || cfg.LogFileEnabled || cfg.LogDir != filepath.Join("/tmp/work", "logs") || cfg.LogRetentionDays != 14 || !cfg.AuthEnabled || cfg.LoginPassword != "top-secret" || cfg.AuthSessionTTL != 12*time.Hour || cfg.AuthSessionSecret != "0123456789abcdef0123456789abcdef" || cfg.AuthSessionCookieName != "shared_cpa_session" || cfg.AuthSessionCookieDomain != "cpa.example.com" || cfg.AuthSessionCookiePath != "/" || cfg.RedisQueueIdleInterval != 2*time.Second || cfg.UsageRollupBackfillBatchHours != 12 || cfg.UsageRollupBackfillIdleInterval != 3*time.Second || cfg.UsageRollupBackfillErrorBackoff != 45*time.Second {
		t.Fatalf("unexpected config override result: %+v", cfg)
	}
	if !slices.Equal(cfg.TrustedProxies, []string{"198.51.100.10", "10.0.0.0/8"}) {
		t.Fatalf("expected trusted proxies override, got %v", cfg.TrustedProxies)
	}
}

func TestLoadFromEnvRejectsNonPositiveBackupInterval(t *testing.T) {
	for _, value := range []string{"0s", "-1h"} {
		t.Run(value, func(t *testing.T) {
			t.Setenv("CPA_BASE_URL", "http://127.0.0.1:"+cpa.ManagementRedisDefaultPort)
			t.Setenv("CPA_MANAGEMENT_KEY", "secret")
			t.Setenv("BACKUP_INTERVAL", value)

			_, err := Load(LoadOptions{})
			if err == nil || err.Error() != "BACKUP_INTERVAL must be positive" {
				t.Fatalf("expected BACKUP_INTERVAL validation error, got %v", err)
			}
		})
	}
}

func TestLoadFromEnvRejectsNonPositiveRequestTimeout(t *testing.T) {
	for _, value := range []string{"0s", "-1s"} {
		t.Run(value, func(t *testing.T) {
			t.Setenv("CPA_BASE_URL", "http://127.0.0.1:"+cpa.ManagementRedisDefaultPort)
			t.Setenv("CPA_MANAGEMENT_KEY", "secret")
			t.Setenv("REQUEST_TIMEOUT", value)

			_, err := Load(LoadOptions{})
			if err == nil || err.Error() != "REQUEST_TIMEOUT must be positive" {
				t.Fatalf("expected REQUEST_TIMEOUT validation error, got %v", err)
			}
		})
	}
}

func TestLoadFromEnvRejectsNegativeBackupRetentionDays(t *testing.T) {
	t.Setenv("CPA_BASE_URL", "http://127.0.0.1:"+cpa.ManagementRedisDefaultPort)
	t.Setenv("CPA_MANAGEMENT_KEY", "secret")
	t.Setenv("BACKUP_RETENTION_DAYS", "-1")

	_, err := Load(LoadOptions{})
	if err == nil || err.Error() != "BACKUP_RETENTION_DAYS must be non-negative" {
		t.Fatalf("expected BACKUP_RETENTION_DAYS validation error, got %v", err)
	}
}

func TestLoadFromEnvRejectsNegativeLogRetentionDays(t *testing.T) {
	t.Setenv("CPA_BASE_URL", "http://127.0.0.1:"+cpa.ManagementRedisDefaultPort)
	t.Setenv("CPA_MANAGEMENT_KEY", "secret")
	t.Setenv("LOG_RETENTION_DAYS", "-1")

	_, err := Load(LoadOptions{})
	if err == nil || err.Error() != "LOG_RETENTION_DAYS must be non-negative" {
		t.Fatalf("expected LOG_RETENTION_DAYS validation error, got %v", err)
	}
}

func TestLoadFromEnvRejectsNonPositiveRedisQueueIdleInterval(t *testing.T) {
	t.Setenv("CPA_BASE_URL", "http://127.0.0.1:"+cpa.ManagementRedisDefaultPort)
	t.Setenv("CPA_MANAGEMENT_KEY", "secret")
	t.Setenv("REDIS_QUEUE_IDLE_INTERVAL", "0s")

	_, err := Load(LoadOptions{})
	if err == nil || err.Error() != "REDIS_QUEUE_IDLE_INTERVAL must be positive" {
		t.Fatalf("expected REDIS_QUEUE_IDLE_INTERVAL validation error, got %v", err)
	}
}

func TestLoadFromEnvRejectsNonPositiveUsageRollupBackfillConfig(t *testing.T) {
	for _, testCase := range []struct {
		name    string
		key     string
		value   string
		message string
	}{
		{name: "batch hours", key: "USAGE_ROLLUP_BACKFILL_BATCH_HOURS", value: "0", message: "USAGE_ROLLUP_BACKFILL_BATCH_HOURS must be positive"},
		{name: "idle interval", key: "USAGE_ROLLUP_BACKFILL_IDLE_INTERVAL", value: "0s", message: "USAGE_ROLLUP_BACKFILL_IDLE_INTERVAL must be positive"},
		{name: "error backoff", key: "USAGE_ROLLUP_BACKFILL_ERROR_BACKOFF", value: "-1s", message: "USAGE_ROLLUP_BACKFILL_ERROR_BACKOFF must be positive"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Setenv("CPA_BASE_URL", "http://127.0.0.1:"+cpa.ManagementRedisDefaultPort)
			t.Setenv("CPA_MANAGEMENT_KEY", "secret")
			t.Setenv(testCase.key, testCase.value)

			_, err := Load(LoadOptions{})
			if err == nil || err.Error() != testCase.message {
				t.Fatalf("expected %s validation error, got %v", testCase.key, err)
			}
		})
	}
}

func TestLoadFromEnvIgnoresRemovedRedisDrainEnvOverrides(t *testing.T) {
	t.Setenv("CPA_BASE_URL", "http://127.0.0.1:"+cpa.ManagementRedisDefaultPort)
	t.Setenv("CPA_MANAGEMENT_KEY", "secret")
	t.Setenv("REDIS_QUEUE_ERROR_BACKOFF", "20s")
	t.Setenv("REDIS_METADATA_SYNC_INTERVAL", "45s")

	cfg, err := Load(LoadOptions{})
	if err != nil {
		t.Fatalf("LoadFromEnv returned error: %v", err)
	}
	if cfg.RedisQueueErrorBackoff != RedisQueueErrorBackoffDefault || cfg.MetadataSyncInterval != MetadataSyncIntervalDefault {
		t.Fatalf("expected removed env overrides to be ignored, got error_backoff=%s metadata_interval=%s", cfg.RedisQueueErrorBackoff, cfg.MetadataSyncInterval)
	}
}

func TestLoadFromEnvRejectsInvalidBasePath(t *testing.T) {
	t.Setenv("CPA_BASE_URL", "http://127.0.0.1:"+cpa.ManagementRedisDefaultPort)
	t.Setenv("CPA_MANAGEMENT_KEY", "secret")
	t.Setenv("APP_BASE_PATH", "cpa")

	_, err := Load(LoadOptions{})
	if err == nil || err.Error() != "APP_BASE_PATH is invalid: must start with '/'" {
		t.Fatalf("expected APP_BASE_PATH validation error, got %v", err)
	}
}

func TestLoadFromEnvRejectsNonPositiveAuthSessionTTL(t *testing.T) {
	t.Setenv("CPA_BASE_URL", "http://127.0.0.1:"+cpa.ManagementRedisDefaultPort)
	t.Setenv("CPA_MANAGEMENT_KEY", "secret")
	t.Setenv("AUTH_SESSION_TTL", "0s")

	_, err := Load(LoadOptions{})
	if err == nil || err.Error() != "AUTH_SESSION_TTL must be positive" {
		t.Fatalf("expected AUTH_SESSION_TTL validation error, got %v", err)
	}
}

func TestLoadFromEnvRejectsInvalidTrustedProxies(t *testing.T) {
	t.Setenv("CPA_BASE_URL", "http://127.0.0.1:"+cpa.ManagementRedisDefaultPort)
	t.Setenv("CPA_MANAGEMENT_KEY", "secret")
	t.Setenv("TRUSTED_PROXIES", "not-an-ip")

	_, err := Load(LoadOptions{})
	if err == nil || err.Error() != "TRUSTED_PROXIES must contain only IP addresses or CIDR ranges" {
		t.Fatalf("expected TRUSTED_PROXIES validation error, got %v", err)
	}
}
