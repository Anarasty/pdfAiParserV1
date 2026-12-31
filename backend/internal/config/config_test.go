package config

import (
	"os"
	"path/filepath"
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
