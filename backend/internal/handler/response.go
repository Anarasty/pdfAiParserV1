package handler

import (
	"encoding/json"
	"errors"
	"net/http"
)

type ErrorResponse struct {
	Error ErrorDetails `json:"error"`
}

type ErrorDetails struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (h *Handler) writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		// Headers may already be sent; do not attempt to write a second error response.
		h.Logger.Printf("encode JSON response (HTTP %d): %v", status, err)
	}
}

func (h *Handler) fail(w http.ResponseWriter, status int, code, message string) {
	h.writeJSON(w, status, ErrorResponse{Error: ErrorDetails{Code: code, Message: message}})
}

func publicAIMessage(err error) string {
	var upstream interface {
		error
		PublicMessage() string
	}
	if errors.As(err, &upstream) {
		return upstream.PublicMessage()
	}
	return "Не удалось распознать PDF. Проверьте документ; подробности ошибки — в консоли сервера."
}
