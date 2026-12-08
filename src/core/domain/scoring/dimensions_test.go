package scoring

import (
	"testing"

	"jokefactory/src/core/domain"
)

func TestIdealDimensions_ExcludesTitleFit(t *testing.T) {
	t.Parallel()
	dims := IdealDimensions()
	if len(dims) != 5 {
		t.Fatalf("IdealDimensions len = %d, want 5", len(dims))
	}
	for _, d := range dims {
		if d == domain.DimTitleFit {
			t.Fatal("Title Fit must not appear in IdealDimensions")
		}
		if !Specs[d].HasIdeal {
			t.Fatalf("%s HasIdeal=false but listed in IdealDimensions", d)
		}
	}
}

func TestIsValidCategory(t *testing.T) {
	t.Parallel()
	if !IsValidCategory(domain.DimTopic, "Work") {
		t.Fatal("Work should be valid for Topic")
	}
	if IsValidCategory(domain.DimTopic, "Workplace") {
		t.Fatal("Workplace is not in the locked Topic list")
	}
	if IsValidCategory(domain.DimTopic, "Animals|Work") {
		t.Fatal("an ideal Topic is one topic")
	}
	if IsValidCategory(domain.DimComplexity, "Very simple") {
		t.Fatal("Very simple was dropped from Complexity")
	}
	if IsValidCategory(domain.DimWordplay, "Light") {
		t.Fatal("Light was dropped from Wordplay")
	}
	if !IsValidCategory(domain.DimHumorStyle, "None of the above") {
		t.Fatal("None of the above is the Humor Style catch-all")
	}
	if IsValidCategory(domain.DimHumorStyle, "Callback") {
		t.Fatal("Callback was dropped from Humor Style")
	}
}

func TestValidateIdealProfile(t *testing.T) {
	t.Parallel()
	good := domain.IdealProfile{
		domain.DimLength:     LengthMedium,
		domain.DimTopic:      "Work",
		domain.DimHumorStyle: "Observational",
		domain.DimComplexity: "Moderate",
		domain.DimWordplay:   "Medium",
	}
	if err := ValidateIdealProfile(good); err != nil {
		t.Fatalf("valid profile rejected: %v", err)
	}

	missing := domain.IdealProfile{domain.DimLength: LengthShort}
	if err := ValidateIdealProfile(missing); err == nil {
		t.Fatal("expected error for incomplete profile")
	}

	withTitleFit := domain.IdealProfile{}
	for k, v := range good {
		withTitleFit[k] = v
	}
	withTitleFit[domain.DimTitleFit] = "Perfect"
	if err := ValidateIdealProfile(withTitleFit); err == nil {
		t.Fatal("expected error when Title Fit is included")
	}

	dropped := domain.IdealProfile{}
	for k, v := range good {
		dropped[k] = v
	}
	dropped[domain.Dimension("TIMELINESS")] = "Timeless"
	if err := ValidateIdealProfile(dropped); err == nil {
		t.Fatal("expected error for a dimension the rubric no longer has")
	}
}

func TestAllDimensionsHaveSpecs(t *testing.T) {
	t.Parallel()
	if len(AllDimensions) != 6 {
		t.Fatalf("AllDimensions len = %d, want 6", len(AllDimensions))
	}
	for _, d := range AllDimensions {
		spec, ok := Specs[d]
		if !ok {
			t.Fatalf("missing Specs entry for %s", d)
		}
		if len(spec.Categories) == 0 {
			t.Fatalf("%s has empty Categories", d)
		}
		if spec.Dimension != d {
			t.Fatalf("%s Specs.Dimension mismatch: %s", d, spec.Dimension)
		}
	}
}

func TestIsValidClassificationTopics(t *testing.T) {
	t.Parallel()
	for cat, want := range map[string]bool{
		"Work":                true,
		"Animals|Work":        true,
		"Animals|Work|Family": false, // more than MaxTopics
		"Work|Work":           false, // repeated
		"Animals|Workplace":   false, // not a topic
		"":                    false,
		"Animals|":            false,
	} {
		if got := IsValidClassification(domain.DimTopic, cat); got != want {
			t.Errorf("IsValidClassification(Topic, %q) = %v, want %v", cat, got, want)
		}
	}
	if IsValidClassification(domain.DimComplexity, "Simple|Moderate") {
		t.Error("only Topic may hold two categories")
	}
}

func TestJoinTopics(t *testing.T) {
	t.Parallel()
	if got := JoinTopics([]string{"Animals", " Work ", "Animals", "Family"}); got != "Animals|Work" {
		t.Fatalf("JoinTopics = %q, want Animals|Work", got)
	}
	if got := SplitTopics("Animals|Work"); len(got) != 2 || got[1] != "Work" {
		t.Fatalf("SplitTopics = %v", got)
	}
}
