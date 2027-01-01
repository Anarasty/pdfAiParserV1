package validator

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"pdfAiParserV1/internal/model"
)

var decimalAmount = regexp.MustCompile(`^[0-9]+(?:\.[0-9]+)?$`)

// Parse decodes the expected keys and validates the five proforma header fields.
func Parse(raw string) (model.Invoice, []string, error) {
	invoice, err := decodeInvoice(raw)
	if err != nil {
		return model.Invoice{}, nil, err
	}
	warnings := validateInvoice(&invoice)
	return invoice, warnings, nil
}

func decodeInvoice(raw string) (model.Invoice, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal([]byte(raw), &fields); err != nil {
		return model.Invoice{}, fmt.Errorf("decode extracted JSON: %w", err)
	}
	if fields == nil {
		return model.Invoice{}, errors.New("AI вернул некорректный JSON")
	}
	keys := []string{"proforma_country", "company_country", "document_number", "currency", "total_amount"}
	if len(fields) != len(keys) {
		return model.Invoice{}, errors.New("AI вернул неверный набор полей")
	}
	for _, key := range keys {
		if _, ok := fields[key]; !ok {
			return model.Invoice{}, errors.New("AI вернул неверный набор полей")
		}
	}
	// Decode twice to distinguish a missing key from an explicitly supplied null.
	var invoice model.Invoice
	if err := json.Unmarshal([]byte(raw), &invoice); err != nil {
		return model.Invoice{}, fmt.Errorf("decode extracted invoice: %w", err)
	}
	return invoice, nil
}

func validateInvoice(invoice *model.Invoice) []string {
	invoice.ProformaCountry = validateCountry(invoice.ProformaCountry)
	invoice.CompanyCountry = validateCountry(invoice.CompanyCountry)
	invoice.DocumentNumber = validateDocumentNumber(invoice.DocumentNumber)
	invoice.Currency = validateCurrency(invoice.Currency)
	invoice.TotalAmount = validateAmount(invoice.TotalAmount, invoice.Currency)
	warnings := []string{}
	if invoice.ProformaCountry == nil {
		warnings = append(warnings, "Страна проформы: не удалось определить, заполните вручную.")
	}
	if invoice.CompanyCountry == nil {
		warnings = append(warnings, "Страна компании: не удалось определить, заполните вручную.")
	}
	if invoice.DocumentNumber == nil {
		warnings = append(warnings, "Номер проформы: не удалось определить, заполните вручную.")
	}
	if invoice.Currency == nil {
		warnings = append(warnings, "Валюта: не удалось определить действующий код, заполните вручную.")
	}
	if invoice.TotalAmount == nil {
		warnings = append(warnings, "Сумма проформы: не удалось проверить значение и точность для валюты, заполните вручную.")
	}
	return warnings
}

func validateCountry(value *string) *string {
	if value == nil {
		return nil
	}
	code := strings.ToUpper(strings.TrimSpace(*value))
	if _, ok := countryCodes[code]; !ok {
		return nil
	}
	return &code
}

func validateCurrency(value *string) *string {
	if value == nil {
		return nil
	}
	code := strings.ToUpper(strings.TrimSpace(*value))
	if _, ok := currencyMinorUnits[code]; !ok {
		return nil
	}
	return &code
}

func validateDocumentNumber(value *string) *string {
	if value == nil {
		return nil
	}
	number := strings.TrimSpace(*value)
	if number == "" || len(number) > 120 {
		return nil
	}
	return &number
}

func validateAmount(value, currency *string) *string {
	if value == nil || currency == nil {
		return nil
	}
	digits, known := currencyMinorUnits[*currency]
	if !known {
		return nil
	}
	amount := strings.TrimSpace(*value)
	if len(amount) > 120 || !decimalAmount.MatchString(amount) {
		return nil
	}
	_, fraction, _ := strings.Cut(amount, ".")
	if len(fraction) > digits {
		return nil
	}
	return &amount
}
