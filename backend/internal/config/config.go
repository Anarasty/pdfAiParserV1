package config

import (
	"bufio"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Address, FrontendDir, APIKey, BaseURL, Model, PDFEngine string
	MaxUploadBytes                                          int64
	Timeout                                                 time.Duration
}

type envValues map[string]string

// Load reads backend/.env (or .env when started from backend). Process variables take priority.
func Load() (Config, error) {
	root := "."
	if _, err := os.Stat("backend/go.mod"); err == nil {
		root = "backend"
	}
	values, err := readEnv(filepath.Join(root, ".env"))
	if err != nil {
		return Config{}, err
	}
	c, err := buildConfig(root, values)
	if err != nil {
		return Config{}, err
	}
	if err := c.validate(); err != nil {
		return Config{}, err
	}
	return c, nil
}

func readEnv(path string) (envValues, error) {
	values := envValues{}
	file, err := os.Open(path)
	if os.IsNotExist(err) {
		return values, nil
	}
	if err != nil {
		return nil, fmt.Errorf("open .env: %w", err)
	}
	// The file is read-only; read errors are checked through scanner.Err below.
	defer func() { _ = file.Close() }()
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			return nil, fmt.Errorf("неверная строка в .env: ожидается KEY=value")
		}
		values[strings.TrimSpace(key)] = unquoteValue(strings.TrimSpace(value))
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read .env: %w", err)
	}
	return values, nil
}

func unquoteValue(value string) string {
	if len(value) < 2 || value[0] != value[len(value)-1] {
		return value
	}
	switch value[0] {
	case '\'', '"':
		return value[1 : len(value)-1]
	default:
		return value
	}
}

func (values envValues) get(key, fallback string) string {
	if value, ok := os.LookupEnv(key); ok {
		return strings.TrimSpace(value)
	}
	if value, ok := values[key]; ok {
		return value
	}
	return fallback
}

func (values envValues) boundedInt(key, fallback string, minValue, maxValue int64) (int64, error) {
	value, err := strconv.ParseInt(values.get(key, fallback), 10, 64)
	if err != nil {
		return 0, fmt.Errorf("parse %s: %w", key, err)
	}
	if value < minValue || value > maxValue {
		return 0, fmt.Errorf("%s должен быть от %d до %d", key, minValue, maxValue)
	}
	return value, nil
}

func buildConfig(root string, values envValues) (Config, error) {
	maxMB, err := values.boundedInt("MAX_UPLOAD_MB", "20", 1, 100)
	if err != nil {
		return Config{}, err
	}
	seconds, err := values.boundedInt("AI_TIMEOUT_SECONDS", "180", 1, 600)
	if err != nil {
		return Config{}, err
	}
	frontend := values.get("FRONTEND_DIR", "../frontend")
	if !filepath.IsAbs(frontend) {
		frontend = filepath.Join(root, frontend)
	}
	return Config{
		Address:        values.get("HTTP_ADDR", "127.0.0.1:8080"),
		FrontendDir:    frontend,
		APIKey:         values.get("OPENROUTER_API_KEY", ""),
		BaseURL:        strings.TrimRight(values.get("OPENROUTER_BASE_URL", "https://openrouter.ai/api/v1"), "/"),
		Model:          values.get("OPENROUTER_MODEL", ""),
		PDFEngine:      values.get("OPENROUTER_PDF_ENGINE", "cloudflare-ai"),
		MaxUploadBytes: maxMB * 1024 * 1024,
		Timeout:        time.Duration(seconds) * time.Second,
	}, nil
}

func (c Config) validate() error {
	if c.APIKey == "" || c.Model == "" {
		return fmt.Errorf("заполни OPENROUTER_API_KEY и OPENROUTER_MODEL в backend/.env")
	}
	if err := validateBaseURL(c.BaseURL); err != nil {
		return err
	}
	switch c.PDFEngine {
	case "cloudflare-ai", "mistral-ocr", "native":
	default:
		return fmt.Errorf("неизвестный OPENROUTER_PDF_ENGINE")
	}
	if _, err := os.Stat(filepath.Join(c.FrontendDir, "index.html")); err != nil {
		return fmt.Errorf("stat frontend/index.html (проверь FRONTEND_DIR): %w", err)
	}
	return nil
}

func validateBaseURL(baseURL string) error {
	u, err := url.Parse(baseURL)
	if err != nil {
		return fmt.Errorf("parse OPENROUTER_BASE_URL: %w", err)
	}
	if u.Host == "" || u.Scheme != "https" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return fmt.Errorf("OPENROUTER_BASE_URL должен быть HTTPS-адресом API")
	}
	return nil
}
