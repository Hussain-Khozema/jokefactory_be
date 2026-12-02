package dto

import "jokefactory/src/core/usecase"

// IdealExample is the instructor's example ideal joke for a started round.
// Status is WRITING, READY or FAILED; title, text and true_fit are set when READY.
type IdealExample struct {
	Status  string   `json:"status"`
	Title   string   `json:"title,omitempty"`
	Text    string   `json:"text,omitempty"`
	TrueFit *float64 `json:"true_fit,omitempty"`
}

func ToIdealExample(ex *usecase.IdealExample) *IdealExample {
	if ex == nil {
		return nil
	}
	out := &IdealExample{Status: ex.Status}
	if ex.Status == usecase.IdealExampleReady {
		fit := ex.TrueFit
		out.Title, out.Text, out.TrueFit = ex.Title, ex.Text, &fit
	}
	return out
}
