package model

// Pointers distinguish missing information from an explicitly printed zero.
type Invoice struct {
	ProformaCountry *string `json:"proforma_country"`
	CompanyCountry  *string `json:"company_country"`
	DocumentNumber  *string `json:"document_number"`
	Currency        *string `json:"currency"`
	TotalAmount     *string `json:"total_amount"`
}

type Usage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

type Result struct {
	Invoice  Invoice  `json:"invoice"`
	Usage    *Usage   `json:"usage"`
	Warnings []string `json:"warnings"`
}
