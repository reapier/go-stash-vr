package appconfig

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config holds the runtime configuration. It deliberately keeps the same
// environment variable names as the legacy stash-vr-companion service.
type Config struct {
	APIURL                  string
	APIKey                  string
	RefreshMinutes          int
	DisableCertVerification bool
	SessionSecret           string
}

const (
	DefaultAPIURL         = "http://localhost:9999/graphql"
	DefaultRefreshMinutes = 5
)

// Load reads configuration from the process environment. If a .env file is
// present in the working directory it is loaded first, without overriding
// variables already present in the environment.
func Load() Config {
	_ = LoadDotEnv(".env")

	cfg := Config{
		APIURL:                  envOr("API_URL", DefaultAPIURL),
		APIKey:                  os.Getenv("API_KEY"),
		RefreshMinutes:          DefaultRefreshMinutes,
		DisableCertVerification: ParseBool(os.Getenv("DISABLE_CERT_VERIFICATION")),
		SessionSecret:           os.Getenv("SESSION_SECRET"),
	}
	if raw := strings.TrimSpace(os.Getenv("REFRESH_MINUTES")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			cfg.RefreshMinutes = n
		}
	}
	if cfg.SessionSecret == "" {
		cfg.SessionSecret = DeriveSessionSecret(cfg.APIKey)
	}
	return cfg
}

func (c Config) RefreshInterval() time.Duration {
	if c.RefreshMinutes <= 0 {
		return DefaultRefreshMinutes * time.Minute
	}
	return time.Duration(c.RefreshMinutes) * time.Minute
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// ParseBool treats the usual textual truthy values as true. Unlike the
// Python app, "false" and "0" are not treated as truthy.
func ParseBool(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "yes", "on", "y", "t":
		return true
	default:
		return false
	}
}

// DeriveSessionSecret returns a stable signing key derived from the API key so
// sessions survive restarts without a separate mandatory secret.
func DeriveSessionSecret(apiKey string) string {
	sum := sha256.Sum256([]byte("go-stash-vr-session-secret:" + apiKey))
	return hex.EncodeToString(sum[:])
}

// LoadDotEnv parses a simple KEY=VALUE file. Existing process environment
// variables take precedence. Lines may be blank, comments, or use an optional
// "export " prefix; matching single or double quotes around a value are
// stripped. It returns nil if the file does not exist.
func LoadDotEnv(path string) error {
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		key, val, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		if key == "" {
			continue
		}
		val = strings.TrimSpace(val)
		if len(val) >= 2 {
			if (val[0] == '"' && val[len(val)-1] == '"') ||
				(val[0] == '\'' && val[len(val)-1] == '\'') {
				val = val[1 : len(val)-1]
			}
		}
		if _, exists := os.LookupEnv(key); exists {
			continue
		}
		if err := os.Setenv(key, val); err != nil {
			return err
		}
	}
	return scanner.Err()
}
