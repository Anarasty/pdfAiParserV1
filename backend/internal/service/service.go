package service

import (
	"context"

	"pdfAiParserV1/internal/model"
	"pdfAiParserV1/internal/validator"
)

type Extractor interface {
	Extract(context.Context, []byte) (string, *model.Usage, error)
}
type Service struct{ Extractor Extractor }

func (s *Service) Parse(ctx context.Context, pdf []byte) (model.Result, error) {
	raw, usage, err := s.Extractor.Extract(ctx, pdf)
	if err != nil {
		return model.Result{}, err
	}
	invoice, warnings, err := validator.Parse(raw)
	if err != nil {
		return model.Result{}, err
	}
	return model.Result{Invoice: invoice, Usage: usage, Warnings: warnings}, nil
}
