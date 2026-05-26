package config

import (
	"fmt"
	"net"
	"net/url"
	"strings"
	"time"

	"github.com/ilyakaznacheev/cleanenv"
)

var placeholderFragments = []string{
	"change-me",
	"changeme",
	"replace-me",
	"placeholder",
	"your-",
}

type Config struct {
	HTTP  HTTP  `env-prefix:"HTTP_"`
	DB    DB    `env-prefix:"DB_"`
	Redis Redis `env-prefix:"REDIS_"`
}

type HTTP struct {
	Port              int           `env:"PORT"                env-default:"8080"`
	ReadTimeout       time.Duration `env:"READ_TIMEOUT"        env-default:"15s"`
	WriteTimeout      time.Duration `env:"WRITE_TIMEOUT"       env-default:"15s"`
	ShutdownTimeout   time.Duration `env:"SHUTDOWN_TIMEOUT"    env-default:"30s"`
	AllowedOrigins    []string      `env:"ALLOWED_ORIGINS"     env-separator:","`
	TrustedProxyCIDRs []string      `env:"TRUSTED_PROXY_CIDRS" env-separator:","`
}

type DB struct {
	DSN  string `env:"DSN"       env-required:"true"`
	Host string `env:"HOST"      env-default:"postgres"`
	Port int    `env:"PORT"      env-default:"5432"`
	Name string `env:"NAME"      env-default:"remember"`
	User string `env:"USER"      env-default:"postgres"`
	Pass string `env:"PASS"      env-default:"postgres"`
}

type Redis struct {
	Addr     string `env:"ADDR"     env-default:"localhost:6379"`
	Password string `env:"PASSWORD"`
	DB       int    `env:"DB"       env-default:"0"`
}

func Load() (*Config, error) {
	var cfg Config
	if err := cleanenv.ReadEnv(&cfg); err != nil {
		return nil, fmt.Errorf("config - Load - cleanenv.ReadEnv: %w", err)
	}
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("config - Load - validate: %w", err)
	}
	return &cfg, nil
}

func (c *Config) Validate() error {
	if c == nil {
		return fmt.Errorf("nil config")
	}
	if err := validateHTTP(&c.HTTP); err != nil {
		return err
	}
	if err := validateDB(c.DB); err != nil {
		return err
	}
	if err := validateRedis(c.Redis); err != nil {
		return err
	}
	return nil
}

func validateHTTP(cfg *HTTP) error {
	if cfg == nil {
		return fmt.Errorf("HTTP config must not be nil")
	}
	if cfg.Port < 1 || cfg.Port > 65535 {
		return fmt.Errorf("HTTP_PORT must be between 1 and 65535")
	}
	if err := positiveDuration("HTTP_READ_TIMEOUT", cfg.ReadTimeout); err != nil {
		return err
	}
	if err := positiveDuration("HTTP_WRITE_TIMEOUT", cfg.WriteTimeout); err != nil {
		return err
	}
	if err := positiveDuration("HTTP_SHUTDOWN_TIMEOUT", cfg.ShutdownTimeout); err != nil {
		return err
	}
	origins, err := normalizeAllowedOrigins("HTTP_ALLOWED_ORIGINS", cfg.AllowedOrigins)
	if err != nil {
		return err
	}
	cfg.AllowedOrigins = origins
	cidrs, err := normalizeTrustedProxyCIDRs("HTTP_TRUSTED_PROXY_CIDRS", cfg.TrustedProxyCIDRs)
	if err != nil {
		return err
	}
	cfg.TrustedProxyCIDRs = cidrs
	return nil
}

func validateDB(cfg DB) error {
	if err := validateDBDSN(cfg.DSN); err != nil {
		return err
	}
	if cfg.Host == "" {
		return fmt.Errorf("DB_HOST must not be empty")
	}
	if cfg.Port < 1 || cfg.Port > 65535 {
		return fmt.Errorf("DB_PORT must be between 1 and 65535")
	}
	if cfg.Name == "" {
		return fmt.Errorf("DB_NAME must not be empty")
	}
	if cfg.User == "" {
		return fmt.Errorf("DB_USER must not be empty")
	}
	if cfg.Pass == "" {
		return fmt.Errorf("DB_PASS must not be empty")
	}
	return nil
}

func validateDBDSN(dsn string) error {
	if strings.TrimSpace(dsn) == "" {
		return fmt.Errorf("DB_DSN must not be empty")
	}
	if hasPlaceholder(dsn) {
		return fmt.Errorf("DB_DSN must not use a placeholder value")
	}
	return nil
}

func validateRedis(cfg Redis) error {
	if strings.TrimSpace(cfg.Addr) == "" {
		return fmt.Errorf("REDIS_ADDR must not be empty")
	}
	if cfg.DB < 0 {
		return fmt.Errorf("REDIS_DB must be non-negative")
	}
	if cfg.Password != "" && hasPlaceholder(cfg.Password) {
		return fmt.Errorf("REDIS_PASSWORD must not use a placeholder value")
	}
	return nil
}

func positiveDuration(name string, value time.Duration) error {
	if value <= 0 {
		return fmt.Errorf("%s must be positive", name)
	}
	return nil
}

func normalizeAllowedOrigins(name string, origins []string) ([]string, error) {
	normalized := make([]string, 0, len(origins))
	seen := make(map[string]struct{}, len(origins))
	for _, raw := range origins {
		origin := strings.TrimSpace(raw)
		if origin == "" {
			continue
		}
		if origin == "*" {
			return nil, fmt.Errorf("%s must not use wildcard origin", name)
		}
		parsed, err := url.Parse(origin)
		if err != nil || parsed.Host == "" {
			return nil, fmt.Errorf("%s contains invalid origin %q", name, origin)
		}
		if parsed.Scheme != "http" && parsed.Scheme != "https" {
			return nil, fmt.Errorf("%s origin %q must use http or https", name, origin)
		}
		if parsed.Path != "" || parsed.RawQuery != "" || parsed.Fragment != "" {
			return nil, fmt.Errorf("%s origin %q must not contain path, query, or fragment", name, origin)
		}
		if _, ok := seen[origin]; ok {
			continue
		}
		seen[origin] = struct{}{}
		normalized = append(normalized, origin)
	}
	return normalized, nil
}

func normalizeTrustedProxyCIDRs(name string, cidrs []string) ([]string, error) {
	normalized := make([]string, 0, len(cidrs))
	seen := make(map[string]struct{}, len(cidrs))
	for _, raw := range cidrs {
		cidr := strings.TrimSpace(raw)
		if cidr == "" {
			continue
		}
		_, network, err := net.ParseCIDR(cidr)
		if err != nil {
			return nil, fmt.Errorf("%s contains invalid CIDR %q", name, cidr)
		}
		canonical := network.String()
		if _, ok := seen[canonical]; ok {
			continue
		}
		seen[canonical] = struct{}{}
		normalized = append(normalized, canonical)
	}
	return normalized, nil
}

func hasPlaceholder(value string) bool {
	normalized := strings.ToLower(strings.TrimSpace(value))
	for _, fragment := range placeholderFragments {
		if strings.Contains(normalized, fragment) {
			return true
		}
	}
	return false
}

func MustLoad() *Config {
	cfg, err := Load()
	if err != nil {
		panic(err)
	}
	return cfg
}
