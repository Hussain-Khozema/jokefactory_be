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
	if !IsValidCategory(domain.DimTimeliness, "Current events") {
		t.Fatal("Current events should be valid for Timeliness")
	}
	if IsValidCategory(domain.DimComplexity, "Very simple") {
		t.Fatal("Very simple was dropped from Complexity")
	}
	if IsValidCategory(domain.DimWordplay, "Light") {
		t.Fatal("Light was dropped from Wordplay")
	}
}

func TestValidateIdealProfile(t *testing.T) {
	t.Parallel()
	good := domain.IdealProfile{
		domain.DimLength:     LengthMedium,
		domain.DimTopic:      "Work",
		domain.DimComplexity: "Moderate",
		domain.DimWordplay:   "Medium",
		domain.DimTimeliness: "Timeless",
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
	dropped[domain.Dimension("HUMOR_STYLE")] = "Pun"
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
