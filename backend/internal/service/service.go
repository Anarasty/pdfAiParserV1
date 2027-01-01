package service

import (
	"context"
	"fmt"

	"pdfAiParserV1/internal/model"
	"pdfAiParserV1/internal/validator"
)

type Extractor interface {
	Extract(context.Context, []byte) (string, *model.Usage, error)
}
type Service struct{ Extractor Extractor }

func New(extractor Extractor) *Service {
	return &Service{Extractor: extractor}
}

func (s *Service) Parse(ctx context.Context, pdf []byte) (model.Result, error) {
	raw, usage, err := s.Extractor.Extract(ctx, pdf)
	if err != nil {
		return model.Result{}, fmt.Errorf("extract proforma: %w", err)
	}
	invoice, warnings, err := validator.Parse(raw)
	if err != nil {
		return model.Result{}, fmt.Errorf("validate extracted proforma: %w", err)
	}
	return model.Result{Invoice: invoice, Usage: usage, Warnings: warnings}, nil
}
