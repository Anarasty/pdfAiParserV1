package openrouter

import (
	"net/http"
	"strings"
	"testing"
)

func TestFileCreditMinimumExplainsKeyLimit(t *testing.T) {
	client := &Client{APIKey: "test-secret"}
	err := client.httpError(http.StatusPaymentRequired, &APIError{
		Message:  "This request requires at least $0.50 in balance for files. key=test-secret",
		Metadata: &ErrorMetadata{LimitSource: "openrouter_key_limit"},
	})
	if !strings.Contains(err.PublicMessage(), "$0.50") || !strings.Contains(err.PublicMessage(), "лимит") {
		t.Fatalf("missing file/key limit explanation: %s", err.PublicMessage())
	}
	if strings.Contains(err.PublicMessage(), "upstream=") || strings.Contains(err.Error(), "test-secret") {
		t.Fatal("private diagnostics or API key leaked")
	}
	if !strings.Contains(err.Error(), "requires at least") || !strings.Contains(err.Error(), "openrouter_key_limit") {
		t.Fatalf("original cause was lost: %s", err)
	}
}

func TestCreditErrorWithoutMetadataDoesNotAssumeEmptyBalance(t *testing.T) {
	err := (&Client{}).httpError(http.StatusPaymentRequired, nil)
	if strings.Contains(err.PublicMessage(), "недостаточно средств на балансе") {
		t.Fatal("credit status incorrectly described as empty account balance")
	}
}
