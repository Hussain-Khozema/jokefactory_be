package llm

import (
	"strings"
	"testing"

	"jokefactory/src/core/domain"
	"jokefactory/src/core/ports"
)

func TestValidateBatchResponseReadsTopicsAndJokeCount(t *testing.T) {
	jokes := []ports.JokeInput{{JokeID: 7, Text: "t", Title: "T"}}
	row := func(topics []any, count any) batchLLMResponse {
		return batchLLMResponse{Jokes: []map[string]any{{
			"joke_id": float64(7), "topics": topics, "joke_count": count,
			"complexity": "Simple", "wordplay": "None", "title_fit": "Strong",
		}}}
	}

	out, err := validateBatchResponse(jokes, row([]any{"Animals", "Work", "Animals", "Food"}, float64(2)))
	if err != nil {
		t.Fatal(err)
	}
	if got := out[0].Categories[domain.DimTopic]; got != "Animals|Work" {
		t.Fatalf("topic = %q; want the first two distinct topics", got)
	}
	if out[0].JokeCount != 2 {
		t.Fatalf("joke_count = %d; want 2", out[0].JokeCount)
	}

	for name, bad := range map[string]batchLLMResponse{
		"no topics":      row([]any{}, float64(1)),
		"unknown topic":  row([]any{"Weather"}, float64(1)),
		"zero jokes":     row([]any{"Work"}, float64(0)),
		"missing count":  row([]any{"Work"}, nil),
		"not a category": {Jokes: []map[string]any{{"joke_id": float64(7), "topics": []any{"Work"}, "joke_count": float64(1), "complexity": "Very simple", "wordplay": "None", "title_fit": "Strong"}}},
	} {
		if _, err := validateBatchResponse(jokes, bad); err == nil {
			t.Errorf("%s: accepted; want an error", name)
		}
	}
}

func TestPromptHasNoTimelinessAndAsksForTopicsAndCount(t *testing.T) {
	prompt := systemPrompt + buildUserPrompt([]ports.JokeInput{{JokeID: 1, Text: "x", Title: "y"}})
	for _, want := range []string{"topics", "joke_count", "Perfect:", "Mismatch:"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("prompt lacks %q", want)
		}
	}
	if strings.Contains(strings.ToLower(prompt), "timeliness") {
		t.Error("prompt still mentions timeliness")
	}
	props := batchResponseSchema()["properties"].(map[string]any)["jokes"].(map[string]any)["items"].(map[string]any)["properties"].(map[string]any)
	if _, ok := props["timeliness"]; ok {
		t.Error("schema still asks for timeliness")
	}
	if props["topics"].(map[string]any)["type"] != "array" {
		t.Error("topics must be an array")
	}
}
