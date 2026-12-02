package llm

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/option"
	"github.com/openai/openai-go/v3/shared"

	"jokefactory/src/core/domain"
	"jokefactory/src/core/domain/scoring"
	"jokefactory/src/core/ports"
	"jokefactory/src/infra/config"
)

const writerSystemPrompt = `You are a comedy writer. Write ONE original, clean, classroom-safe joke and a short
title for it that match EVERY target category you are given, as a careful judge would classify it.
Each target names one category from that dimension's allowed list; the other categories are listed so
you can see what the target is NOT. The title must fit the joke's subject exactly.
Respond ONLY with JSON matching the provided schema.`

// AzureWriter writes the instructor's example ideal joke with the same Azure
// deployment that grades the class's jokes.
type AzureWriter struct {
	client     openai.Client
	deployment string
}

// NewAzureWriter builds an IdealJokeWriter for the configured deployment.
func NewAzureWriter(cfg config.LLMConfig) *AzureWriter {
	return &AzureWriter{
		client:     openai.NewClient(option.WithBaseURL(cfg.BaseURL), option.WithAPIKey(cfg.APIKey)),
		deployment: cfg.Deployment,
	}
}

var _ ports.IdealJokeWriter = (*AzureWriter)(nil)

// lengthTarget turns the Length category into the word range the code uses
// to classify length (scoring.ClassifyLength), since Length is never graded by the LLM.
func lengthTarget(cat string) string {
	switch cat {
	case scoring.LengthShort:
		return fmt.Sprintf("Short: at most %d words in the joke text", scoring.LengthShortMax)
	case scoring.LengthMedium:
		return fmt.Sprintf("Medium: %d to %d words in the joke text", scoring.LengthShortMax+1, scoring.LengthMediumMax)
	default:
		return fmt.Sprintf("Long: at least %d words in the joke text", scoring.LengthMediumMax+1)
	}
}

func buildWriterPrompt(profile domain.IdealProfile) string {
	var b strings.Builder
	b.WriteString("Targets:\n")
	_, _ = fmt.Fprintf(&b, "- length: %s\n", lengthTarget(profile[domain.DimLength]))
	for _, dim := range scoring.LLMDimensions() {
		if dim == domain.DimTitleFit {
			continue
		}
		_, _ = fmt.Fprintf(&b, "- %s: %q (allowed: %s)\n",
			jsonKey[dim], profile[dim], strings.Join(scoring.Specs[dim].Categories, ", "))
	}
	b.WriteString("- title: a short title that fits the joke perfectly\n")
	return b.String()
}

func (w *AzureWriter) WriteIdealJoke(ctx context.Context, profile domain.IdealProfile) (ports.IdealJokeDraft, error) {
	resp, err := w.client.Chat.Completions.New(ctx, openai.ChatCompletionNewParams{
		Model: w.deployment,
		Messages: []openai.ChatCompletionMessageParamUnion{
			openai.SystemMessage(writerSystemPrompt),
			openai.UserMessage(buildWriterPrompt(profile)),
		},
		ResponseFormat: openai.ChatCompletionNewParamsResponseFormatUnion{
			OfJSONSchema: &shared.ResponseFormatJSONSchemaParam{
				JSONSchema: shared.ResponseFormatJSONSchemaJSONSchemaParam{
					Name:   "ideal_joke",
					Strict: openai.Bool(true),
					Schema: map[string]any{
						jsonSchemaType: "object",
						"properties": map[string]any{
							"title": map[string]any{jsonSchemaType: "string"},
							"text":  map[string]any{jsonSchemaType: "string"},
						},
						"required":             []string{"title", "text"},
						"additionalProperties": false,
					},
				},
			},
		},
	})
	if err != nil {
		return ports.IdealJokeDraft{}, fmt.Errorf("openai chat completion: %w", err)
	}
	if len(resp.Choices) == 0 || resp.Choices[0].Message.Content == "" {
		return ports.IdealJokeDraft{}, fmt.Errorf("openai chat completion: empty reply")
	}
	var out struct {
		Title string `json:"title"`
		Text  string `json:"text"`
	}
	if err := json.Unmarshal([]byte(resp.Choices[0].Message.Content), &out); err != nil {
		return ports.IdealJokeDraft{}, fmt.Errorf("parse ideal joke json: %w", err)
	}
	title, text := strings.TrimSpace(out.Title), strings.TrimSpace(out.Text)
	if title == "" || text == "" {
		return ports.IdealJokeDraft{}, fmt.Errorf("ideal joke: empty title or text")
	}
	return ports.IdealJokeDraft{Title: title, Text: text}, nil
}
