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

// Load reads backend/.env (or .env when started from backend). Process variables take priority.
func Load() (Config, error) {
	root := "."
	if _, err := os.Stat("backend/go.mod"); err == nil {
		root = "backend"
	}
	values := map[string]string{}
	file, err := os.Open(filepath.Join(root, ".env"))
	if err != nil && !os.IsNotExist(err) {
		return Config{}, fmt.Errorf("не удалось открыть .env")
	}
	if err == nil {
		defer file.Close()
		scanner := bufio.NewScanner(file)
		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			key, value, ok := strings.Cut(line, "=")
			if !ok {
				return Config{}, fmt.Errorf("неверная строка в .env: ожидается KEY=value")
			}
			value = strings.TrimSpace(value)
			if len(value) >= 2 && (value[0] == '"' && value[len(value)-1] == '"' || value[0] == '\'' && value[len(value)-1] == '\'') {
				value = value[1 : len(value)-1]
			}
			values[strings.TrimSpace(key)] = value
		}
		if scanner.Err() != nil {
			return Config{}, fmt.Errorf("не удалось прочитать .env")
		}
	}
	get := func(key, fallback string) string {
		if value, ok := os.LookupEnv(key); ok {
			return strings.TrimSpace(value)
		}
		if value, ok := values[key]; ok {
			return value
		}
		return fallback
	}
	maxMB, err := strconv.ParseInt(get("MAX_UPLOAD_MB", "20"), 10, 64)
	if err != nil || maxMB < 1 || maxMB > 100 {
		return Config{}, fmt.Errorf("MAX_UPLOAD_MB должен быть от 1 до 100")
	}
	seconds, err := strconv.Atoi(get("AI_TIMEOUT_SECONDS", "60"))
	if err != nil || seconds < 1 || seconds > 600 {
		return Config{}, fmt.Errorf("AI_TIMEOUT_SECONDS должен быть от 1 до 600")
	}
	frontend := get("FRONTEND_DIR", "../frontend")
	if !filepath.IsAbs(frontend) {
		frontend = filepath.Join(root, frontend)
	}
	c := Config{Address: get("HTTP_ADDR", "127.0.0.1:8080"), FrontendDir: frontend, APIKey: get("OPENROUTER_API_KEY", ""), BaseURL: strings.TrimRight(get("OPENROUTER_BASE_URL", "https://openrouter.ai/api/v1"), "/"), Model: get("OPENROUTER_MODEL", ""), PDFEngine: get("OPENROUTER_PDF_ENGINE", "cloudflare-ai"), MaxUploadBytes: maxMB * 1024 * 1024, Timeout: time.Duration(seconds) * time.Second}
	if c.APIKey == "" || c.Model == "" {
		return Config{}, fmt.Errorf("заполни OPENROUTER_API_KEY и OPENROUTER_MODEL в backend/.env")
	}
	u, err := url.Parse(c.BaseURL)
	if err != nil || u.Host == "" || u.Scheme != "https" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return Config{}, fmt.Errorf("OPENROUTER_BASE_URL должен быть HTTPS-адресом API")
	}
	if c.PDFEngine != "cloudflare-ai" && c.PDFEngine != "mistral-ocr" && c.PDFEngine != "native" {
		return Config{}, fmt.Errorf("неизвестный OPENROUTER_PDF_ENGINE")
	}
	if _, err := os.Stat(filepath.Join(c.FrontendDir, "index.html")); err != nil {
		return Config{}, fmt.Errorf("не найден frontend/index.html: проверь FRONTEND_DIR")
	}
	return c, nil
}
