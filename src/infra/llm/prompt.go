package llm

import (
	"fmt"
	"strings"

	"jokefactory/src/core/domain"
	"jokefactory/src/core/domain/scoring"
	"jokefactory/src/core/ports"
)

const (
	systemPrompt = `You are a precise joke classifier. You will be given one or more jokes (each with a title)
and a set of dimensions, each with an allowed list of categories. For EACH joke, judge it on its own,
from its title and text only. Do not invent categories. Respond ONLY with JSON matching the provided schema.

"topics": the subject or subjects the joke is about, most fitting first. Give one topic, or two when
the joke is clearly about both (a dog at the office: Animals and Work). Never more than two.
"humor_style", "complexity", "wordplay" and "title_fit": choose EXACTLY ONE category from the allowed list.
Judge "humor_style" by the main thing that makes the joke funny:
  Pun: a play on a word's double meaning or sound.
  Observational: a recognizable truth about everyday life ("ever notice how...").
  Irony: saying the opposite of what is meant, or an outcome opposite to what you would expect.
  Absurdity: deliberately ridiculous or surreal logic.
  Exaggeration: something stretched far past reality.
  Self-deprecating: the teller is the butt of the joke.
  Anti-joke: sets up a punchline, then gives a flat, literal answer instead.
  None of the above: none of these styles fits.
Judge "wordplay" as None (no play on words), Medium (one pun or double meaning that supports the
joke) or Heavy (the joke rests on puns or word tricks).
Judge "title_fit" by how well the title names what the joke is about:
  Perfect: the title names the joke's subject or sets up its punchline exactly.
  Strong: the title names the subject, but loosely or generically.
  Moderate: the title fits only part of the joke, or only its setting.
  Weak: the title names a side detail, not the joke's subject.
  Mismatch: the title has nothing to do with the joke.
"joke_count": how many separate jokes the text contains. A joke with a setup and a punchline,
even over several sentences or lines, is 1. Two or more independent jokes run together, each
with its own punchline, count separately.`

	jsonSchemaType = "type"

	// topicsKey and jokeCountKey are the response fields that do not map one
	// to one onto a single-category dimension.
	topicsKey    = "topics"
	jokeCountKey = "joke_count"
)

// jsonKey maps the single-category LLM dimensions to their response property
// names. Topic is answered as a list under topicsKey.
var jsonKey = map[domain.Dimension]string{
	domain.DimTopic:      "topic",
	domain.DimHumorStyle: "humor_style",
	domain.DimComplexity: "complexity",
	domain.DimWordplay:   "wordplay",
	domain.DimTitleFit:   "title_fit",
}

func buildUserPrompt(jokes []ports.JokeInput) string {
	var b strings.Builder
	b.WriteString("Classify each joke below.\n\nAllowed categories per dimension:\n")
	for _, dim := range scoring.LLMDimensions() {
		key := jsonKey[dim]
		if dim == domain.DimTopic {
			key = topicsKey
		}
		_, _ = fmt.Fprintf(&b, "- %s (%s): [%s]\n",
			key, dim, strings.Join(scoring.Specs[dim].Categories, ", "))
	}
	b.WriteString("\nJokes:\n")
	for i, j := range jokes {
		_, _ = fmt.Fprintf(&b, "%d) joke_id=%d\n   title: %q\n   text: %q\n",
			i+1, j.JokeID, j.Title, j.Text)
	}
	return b.String()
}

// batchResponseSchema is the JSON Schema for a multi-joke classification reply.
func batchResponseSchema() map[string]any {
	jokeProps := map[string]any{
		"joke_id":    map[string]any{jsonSchemaType: "integer"},
		jokeCountKey: map[string]any{jsonSchemaType: "integer"},
	}
	required := []string{"joke_id", jokeCountKey}
	for _, dim := range scoring.LLMDimensions() {
		enum := map[string]any{
			jsonSchemaType: "string",
			"enum":         scoring.Specs[dim].Categories,
		}
		if dim == domain.DimTopic {
			// The cap of scoring.MaxTopics is enforced when the reply is read:
			// strict structured output does not accept maxItems everywhere.
			jokeProps[topicsKey] = map[string]any{jsonSchemaType: "array", "items": enum}
			required = append(required, topicsKey)
			continue
		}
		jokeProps[jsonKey[dim]] = enum
		required = append(required, jsonKey[dim])
	}
	return map[string]any{
		jsonSchemaType: "object",
		"properties": map[string]any{
			"jokes": map[string]any{
				jsonSchemaType: "array",
				"items": map[string]any{
					jsonSchemaType:         "object",
					"properties":           jokeProps,
					"required":             required,
					"additionalProperties": false,
				},
			},
		},
		"required":             []string{"jokes"},
		"additionalProperties": false,
	}
}
