package validator

import (
	"encoding/json"
	"errors"
	"testing"

	"pdfAiParserV1/internal/model"
)

func TestParsePreservesJSONErrors(t *testing.T) {
	_, _, err := Parse(`{`)
	var syntaxErr *json.SyntaxError
	if !errors.As(err, &syntaxErr) {
		t.Fatalf("lost JSON syntax error: %v", err)
	}
	_, _, err = Parse(`{"proforma_country":42,"company_country":null,"document_number":null,"currency":null,"total_amount":null}`)
	var typeErr *json.UnmarshalTypeError
	if !errors.As(err, &typeErr) {
		t.Fatalf("lost JSON type error: %v", err)
	}
}

func parseTestInvoice(t *testing.T, overrides map[string]any) (model.Invoice, []string) {
	t.Helper()
	fields := map[string]any{
		"proforma_country": "IT", "company_country": "UA", "document_number": "PI-001",
		"currency": "EUR", "total_amount": "638.00",
	}
	for key, value := range overrides {
		fields[key] = value
	}
	raw, err := json.Marshal(fields)
	if err != nil {
		t.Fatal(err)
	}
	invoice, warnings, err := Parse(string(raw))
	if err != nil {
		t.Fatal(err)
	}
	return invoice, warnings
}

func TestParseNormalizesHeaderFields(t *testing.T) {
	invoice, warnings := parseTestInvoice(t, map[string]any{
		"proforma_country": " it ", "company_country": " ua ", "document_number": " PI-001 ",
		"currency": " eur ", "total_amount": " 638.00 ",
	})
	if len(warnings) != 0 {
		t.Fatalf("unexpected warnings: %v", warnings)
	}
	if *invoice.ProformaCountry != "IT" || *invoice.CompanyCountry != "UA" || *invoice.Currency != "EUR" || *invoice.DocumentNumber != "PI-001" || *invoice.TotalAmount != "638.00" {
		t.Fatalf("incorrect normalization: %+v", invoice)
	}
}

func TestParseRejectsUnknownCodes(t *testing.T) {
	for _, test := range []struct {
		field, value string
		warnings     int
	}{
		{"proforma_country", "ZZ", 1}, {"company_country", "UK", 1},
		{"currency", "ZZZ", 2}, {"currency", "XXX", 2}, {"currency", "XTS", 2}, {"currency", "XAU", 2},
	} {
		t.Run(test.field+"="+test.value, func(t *testing.T) {
			invoice, warnings := parseTestInvoice(t, map[string]any{test.field: test.value})
			fields := map[string]*string{"proforma_country": invoice.ProformaCountry, "company_country": invoice.CompanyCountry, "currency": invoice.Currency}
			if fields[test.field] != nil || len(warnings) != test.warnings {
				t.Fatalf("invalid code accepted or wrong warnings: %+v %v", invoice, warnings)
			}
			if test.field == "currency" && invoice.TotalAmount != nil {
				t.Fatal("amount precision accepted without a valid currency")
			}
		})
	}
}

func TestParseAmountPrecision(t *testing.T) {
	for _, test := range []struct {
		currency, amount string
		valid            bool
	}{
		{"EUR", "0", true}, {"EUR", "638.00", true}, {"EUR", "1.234", false},
		{"JPY", "638", true}, {"JPY", "638.01", false}, {"JPY", "638.00", false},
		{"KWD", "1.234", true}, {"KWD", "1.2345", false},
		{"CLF", "1.2345", true}, {"CLF", "1.23456", false},
		{"EUR", "-1.00", false}, {"EUR", "1,23", false}, {"EUR", "1,234.00", false},
		{"EUR", "1e2", false}, {"EUR", "NaN", false}, {"EUR", ".5", false},
	} {
		t.Run(test.currency+" "+test.amount, func(t *testing.T) {
			invoice, warnings := parseTestInvoice(t, map[string]any{"currency": test.currency, "total_amount": test.amount})
			if (invoice.TotalAmount != nil) != test.valid {
				t.Fatalf("valid=%v, expected=%v", invoice.TotalAmount != nil, test.valid)
			}
			if test.valid {
				if *invoice.TotalAmount != test.amount || len(warnings) != 0 {
					t.Fatal("valid amount was changed or flagged")
				}
			} else if len(warnings) != 1 {
				t.Fatalf("missing amount warning: %v", warnings)
			}
		})
	}
}

func TestDecodeInvoiceDistinguishesMissingKeyAndNull(t *testing.T) {
	raw := `{"proforma_country":null,"company_country":null,"document_number":null,"currency":null,"total_amount":null}`
	_, warnings, err := Parse(raw)
	if err != nil || len(warnings) != 5 {
		t.Fatalf("explicit null should produce warnings, not a schema error: %v %v", err, warnings)
	}
	for _, raw := range []string{
		`{"proforma_country":null,"company_country":null,"document_number":null,"currency":null}`,
		`{"proforma_country":null,"company_country":null,"document_number":null,"currency":null,"total_amount":null,"extra":null}`,
		`null`,
	} {
		if _, _, err := Parse(raw); err == nil {
			t.Fatalf("invalid contract was accepted: %s", raw)
		}
	}
}
