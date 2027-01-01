package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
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

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
func fail(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]any{"error": map[string]string{"code": code, "message": message}})
}

func (h *Handler) Parse(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, h.MaxUploadBytes+1024*1024)
	defer func() {
		if r.MultipartForm != nil {
			if err := r.MultipartForm.RemoveAll(); err != nil {
				h.Logger.Print("Не удалось удалить временные файлы загрузки")
			}
		}
	}()
	if err := r.ParseMultipartForm(1024 * 1024); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			fail(w, 413, "file_too_large", "PDF превышает допустимый размер")
		} else {
			fail(w, 400, "invalid_upload", "Ожидается PDF в поле file (multipart/form-data)")
		}
		return
	}
	files := r.MultipartForm.File["file"]
	if len(files) != 1 || len(r.MultipartForm.File) != 1 {
		fail(w, 400, "invalid_upload", "Загрузите один PDF в поле file")
		return
	}
	if files[0].Size > h.MaxUploadBytes {
		fail(w, 413, "file_too_large", "PDF превышает допустимый размер")
		return
	}
	file, err := files[0].Open()
	if err != nil {
		fail(w, 400, "invalid_upload", "Не удалось открыть PDF")
		return
	}
	// Read errors are handled below; closing a read-only upload cannot lose writes.
	defer func() { _ = file.Close() }()
	pdf, err := io.ReadAll(io.LimitReader(file, h.MaxUploadBytes+1))
	if err != nil {
		fail(w, 400, "invalid_upload", "Не удалось прочитать PDF")
		return
	}
	if int64(len(pdf)) > h.MaxUploadBytes {
		fail(w, 413, "file_too_large", "PDF превышает допустимый размер")
		return
	}
	if !bytes.HasPrefix(pdf, []byte("%PDF-")) {
		fail(w, 415, "invalid_pdf", "Выберите файл в формате PDF")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), h.Timeout)
	defer cancel()
	result, err := h.Service.Parse(ctx, pdf)
	if err != nil {
		h.Logger.Printf("Распознавание не выполнено: %s", err)
		if errors.Is(err, context.DeadlineExceeded) {
			fail(w, 504, "ai_timeout", "Время ожидания AI истекло. Можно повторить запрос вручную.")
		} else if errors.Is(err, context.Canceled) {
			return
		} else {
			fail(w, 502, "ai_error", err.Error())
		}
		return
	}
	writeJSON(w, 200, result)
}
