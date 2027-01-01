package handler

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"time"

	"pdfAiParserV1/internal/service"
)

type Handler struct {
	Service        *service.Service
	MaxUploadBytes int64
	Timeout        time.Duration
	Logger         *log.Logger
}

func New(svc *service.Service, maxUploadBytes int64, timeout time.Duration, logger *log.Logger) *Handler {
	return &Handler{Service: svc, MaxUploadBytes: maxUploadBytes, Timeout: timeout, Logger: logger}
}

func (h *Handler) Parse(w http.ResponseWriter, r *http.Request) {
	defer h.cleanupUpload(r)
	pdf, uploadErr := h.readPDF(w, r)
	if uploadErr != nil {
		h.Logger.Printf("Загрузка PDF отклонена: %v", uploadErr)
		h.fail(w, uploadErr.status, uploadErr.code, uploadErr.message)
		return
	}
	h.Logger.Printf("PDF принят: размер=%d байт; AI timeout=%s", len(pdf), h.Timeout)
	ctx, cancel := context.WithTimeout(r.Context(), h.Timeout)
	defer cancel()
	result, err := h.Service.Parse(ctx, pdf)
	if err != nil {
		h.writeServiceError(w, err)
		return
	}
	h.writeJSON(w, http.StatusOK, result)
}

func (h *Handler) writeServiceError(w http.ResponseWriter, err error) {
	h.Logger.Printf("Распознавание не выполнено: %v", err)
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		h.fail(w, http.StatusGatewayTimeout, "ai_timeout", fmt.Sprintf("Время ожидания AI истекло (%s). Запрос прерван; автоматического повтора не было.", h.Timeout))
	case errors.Is(err, context.Canceled):
		return
	default:
		h.fail(w, http.StatusBadGateway, "ai_error", publicAIMessage(err))
	}
}
