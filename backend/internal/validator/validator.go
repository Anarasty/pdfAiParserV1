package validator

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"pdfAiParserV1/internal/model"
)

var country = regexp.MustCompile(`^[A-Z]{2}$`)
var currency = regexp.MustCompile(`^[A-Z]{3}$`)
var amount = regexp.MustCompile(`^[0-9]+(?:\.[0-9]{1,2})?$`)

// Parse rejects malformed output; missing values remain explicit nulls for manual review.
func Parse(raw string) (model.Invoice, []string, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal([]byte(raw), &fields); err != nil || fields == nil {
		return model.Invoice{}, nil, fmt.Errorf("AI вернул некорректный JSON")
	}
	keys := []string{"proforma_country", "company_country", "document_number", "currency", "total_amount"}
	if len(fields) != len(keys) {
		return model.Invoice{}, nil, fmt.Errorf("AI вернул неверный набор полей")
	}
	for _, key := range keys {
		if _, ok := fields[key]; !ok {
			return model.Invoice{}, nil, fmt.Errorf("AI вернул неверный набор полей")
		}
	}
	var invoice model.Invoice
	if err := json.Unmarshal([]byte(raw), &invoice); err != nil {
		return invoice, nil, fmt.Errorf("AI вернул неверные типы полей")
	}
	warnings := []string{}
	checks := []struct {
		value   **string
		label   string
		pattern *regexp.Regexp
	}{
		{&invoice.ProformaCountry, "Страна проформы", country},
		{&invoice.CompanyCountry, "Страна компании", country},
		{&invoice.DocumentNumber, "Номер проформы", nil},
		{&invoice.Currency, "Валюта", currency},
		{&invoice.TotalAmount, "Сумма проформы", amount},
	}
	for _, check := range checks {
		if *check.value != nil {
			value := strings.TrimSpace(**check.value)
			if check.pattern != nil && check.pattern != amount {
				value = strings.ToUpper(value)
			}
			if value == "" || len(value) > 120 || check.pattern != nil && !check.pattern.MatchString(value) {
				*check.value = nil
			} else {
				*check.value = &value
			}
		}
		if *check.value == nil {
			warnings = append(warnings, check.label+": не удалось определить, заполните вручную.")
		}
	}
	return invoice, warnings, nil
}
