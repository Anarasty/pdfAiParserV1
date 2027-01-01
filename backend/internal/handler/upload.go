package handler

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
)

// uploadError keeps the public response separate from the underlying I/O error.
type uploadError struct {
	status  int
	code    string
	message string
	cause   error
}

func (e *uploadError) Error() string {
	if e.cause != nil {
		return fmt.Sprintf("%s: %v", e.message, e.cause)
	}
	return e.message
}

func (e *uploadError) Unwrap() error { return e.cause }

func fileTooLarge() *uploadError {
	return &uploadError{status: http.StatusRequestEntityTooLarge, code: "file_too_large", message: "PDF превышает допустимый размер"}
}

func (h *Handler) readPDF(w http.ResponseWriter, r *http.Request) ([]byte, *uploadError) {
	r.Body = http.MaxBytesReader(w, r.Body, h.MaxUploadBytes+1024*1024)
	if err := r.ParseMultipartForm(1024 * 1024); err != nil {
		return nil, multipartError(err)
	}
	files := r.MultipartForm.File["file"]
	if len(files) != 1 || len(r.MultipartForm.File) != 1 {
		return nil, &uploadError{status: http.StatusBadRequest, code: "invalid_upload", message: "Загрузите один PDF в поле file"}
	}
	return h.readUploadedFile(files[0])
}

func multipartError(err error) *uploadError {
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		uploadErr := fileTooLarge()
		uploadErr.cause = fmt.Errorf("parse multipart upload: %w", err)
		return uploadErr
	}
	return &uploadError{
		status: http.StatusBadRequest, code: "invalid_upload",
		message: "Ожидается PDF в поле file (multipart/form-data)",
		cause:   fmt.Errorf("parse multipart upload: %w", err),
	}
}

func (h *Handler) readUploadedFile(header *multipart.FileHeader) ([]byte, *uploadError) {
	if header.Size > h.MaxUploadBytes {
		return nil, fileTooLarge()
	}
	file, err := header.Open()
	if err != nil {
		return nil, &uploadError{status: http.StatusBadRequest, code: "invalid_upload", message: "Не удалось открыть PDF", cause: fmt.Errorf("open uploaded PDF: %w", err)}
	}
	defer func() {
		if err := file.Close(); err != nil {
			h.Logger.Printf("close uploaded PDF: %v", err)
		}
	}()
	pdf, err := io.ReadAll(io.LimitReader(file, h.MaxUploadBytes+1))
	if err != nil {
		return nil, &uploadError{status: http.StatusBadRequest, code: "invalid_upload", message: "Не удалось прочитать PDF", cause: fmt.Errorf("read uploaded PDF: %w", err)}
	}
	if int64(len(pdf)) > h.MaxUploadBytes {
		return nil, fileTooLarge()
	}
	if !bytes.HasPrefix(pdf, []byte("%PDF-")) {
		return nil, &uploadError{status: http.StatusUnsupportedMediaType, code: "invalid_pdf", message: "Выберите файл в формате PDF"}
	}
	return pdf, nil
}

func (h *Handler) cleanupUpload(r *http.Request) {
	if r.MultipartForm == nil {
		return
	}
	if err := r.MultipartForm.RemoveAll(); err != nil {
		h.Logger.Printf("remove temporary upload files: %v", err)
	}
}
