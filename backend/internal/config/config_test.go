package config

import (
	"bufio"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestLoadFromProjectRoot(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	if err := os.MkdirAll("backend", 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll("frontend", 0700); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{
		"backend/go.mod":      "module test\n",
		"frontend/index.html": "test",
		"backend/.env":        "OPENROUTER_API_KEY='file-secret'\nOPENROUTER_MODEL=deepseek/test\nFRONTEND_DIR=../frontend\nMAX_UPLOAD_MB=10\nAI_TIMEOUT_SECONDS=30\n",
	} {
		if err := os.WriteFile(name, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("OPENROUTER_API_KEY", "env-secret")
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if c.APIKey != "env-secret" || c.Model != "deepseek/test" || c.MaxUploadBytes != 10*1024*1024 || c.FrontendDir != filepath.Clean("frontend") {
		t.Fatal("incorrect configuration")
	}
	t.Chdir(filepath.Join(root, "backend"))
	if _, err := Load(); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MAX_UPLOAD_MB", "0")
	if _, err := Load(); err == nil {
		t.Fatal("invalid limit accepted")
	}
}

func TestConfigErrorsPreserveCauses(t *testing.T) {
	t.Run("open env", func(t *testing.T) {
		_, err := readEnv("invalid\x00.env")
		var pathErr *os.PathError
		if !errors.As(err, &pathErr) {
			t.Fatalf("lost file error: %v", err)
		}
	})
	t.Run("scan env", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), ".env")
		if err := os.WriteFile(path, []byte(strings.Repeat("x", 70*1024)), 0600); err != nil {
			t.Fatal(err)
		}
		_, err := readEnv(path)
		if !errors.Is(err, bufio.ErrTooLong) {
			t.Fatalf("lost scanner error: %v", err)
		}
	})
	t.Run("parse integer", func(t *testing.T) {
		t.Setenv("MAX_UPLOAD_MB", "not-a-number")
		_, err := (envValues{}).boundedInt("MAX_UPLOAD_MB", "20", 1, 100)
		var numberErr *strconv.NumError
		if !errors.As(err, &numberErr) || !errors.Is(err, strconv.ErrSyntax) {
			t.Fatalf("lost number error: %v", err)
		}
	})
	t.Run("parse URL", func(t *testing.T) {
		err := validateBaseURL("https://example.com:bad")
		var urlErr *url.Error
		if !errors.As(err, &urlErr) {
			t.Fatalf("lost URL error: %v", err)
		}
	})
	t.Run("frontend missing", func(t *testing.T) {
		c := Config{APIKey: "test", Model: "test", BaseURL: "https://example.com", PDFEngine: "native", FrontendDir: t.TempDir()}
		if err := c.validate(); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("lost missing file error: %v", err)
		}
	})
}
