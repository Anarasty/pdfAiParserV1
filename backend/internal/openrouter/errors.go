package openrouter

import (
	"net/http"
	"regexp"
	"strings"
)

var apiKeyPattern = regexp.MustCompile(`\bsk-[A-Za-z0-9_-]+\b`)

func (c *Client) httpError(status int, upstream *APIError) *HTTPError {
	result := &HTTPError{StatusCode: status, Message: publicHTTPMessage(status)}
	if upstream == nil {
		return result
	}
	result.ProviderMessage = c.redactErrorDetail(upstream.Message)
	if upstream.Metadata == nil {
		return result
	}
	result.LimitSource = c.redactErrorDetail(upstream.Metadata.LimitSource)
	switch upstream.Metadata.LimitSource {
	case "openrouter_key_limit":
		result.Message = "OpenRouter отклонил запрос по лимиту API-ключа. Проверьте доступный лимит этого ключа, даже если баланс аккаунта положительный."
		if strings.Contains(upstream.Message, "at least $0.50 in balance for files") {
			result.Message = "Для PDF OpenRouter требует минимум $0.50 доступного лимита API-ключа. Проверьте и увеличьте недельный лимит ключа в настройках OpenRouter."
		}
	case "openrouter_in_flight_budget":
		result.Message = "OpenRouter временно исчерпал бюджет выполняющихся запросов. Дождитесь их завершения перед ручным повтором."
	}
	return result
}

func publicHTTPMessage(status int) string {
	switch status {
	case http.StatusUnauthorized, http.StatusForbidden:
		return "OpenRouter отклонил доступ: проверьте API-ключ, права и лимиты"
	case http.StatusPaymentRequired:
		return "OpenRouter отклонил запрос по кредитному ограничению: проверьте лимит API-ключа и баланс аккаунта"
	case http.StatusTooManyRequests:
		return "Лимит запросов OpenRouter, попробуйте позже"
	case http.StatusBadRequest, http.StatusNotFound, http.StatusUnprocessableEntity:
		return "OpenRouter отклонил запрос: проверьте модель и поддержку PDF/JSON"
	default:
		return "Ошибка OpenRouter, попробуйте позже"
	}
}

func (c *Client) redactErrorDetail(value string) string {
	if c.APIKey != "" {
		value = strings.ReplaceAll(value, c.APIKey, "[REDACTED]")
	}
	value = apiKeyPattern.ReplaceAllString(value, "[REDACTED]")
	value = strings.Join(strings.Fields(value), " ")
	runes := []rune(value)
	if len(runes) > 2048 {
		value = string(runes[:2048]) + "…"
	}
	return value
}
