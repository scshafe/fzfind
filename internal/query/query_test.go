package query

import "testing"

func TestCompileRejectsInvalidRegex(t *testing.T) {
	if _, err := Compile([]string{"["}, nil, ScopeBoth, ModeBoost); err == nil {
		t.Fatal("Compile() succeeded with invalid required regex")
	}
	if _, err := Compile([]string{"ok"}, []string{"["}, ScopeBoth, ModeBoost); err == nil {
		t.Fatal("Compile() succeeded with invalid optional regex")
	}
}

func TestCompileParsesOptionalWeightsAndScopes(t *testing.T) {
	q, err := Compile([]string{"name:handler"}, []string{"content:TODO:2.5", "fast"}, ScopeBoth, ModeBoost)
	if err != nil {
		t.Fatal(err)
	}

	if got := q.Required[0]; got.Pattern != "handler" || got.Scope != ScopeName {
		t.Fatalf("required clause = %+v, want name-scoped handler", got)
	}
	if got := q.Optional[0]; got.Pattern != "TODO" || got.Scope != ScopeContent || got.Weight != 2.5 {
		t.Fatalf("weighted optional = %+v, want content TODO weight 2.5", got)
	}
	if got := q.Optional[1]; got.Pattern != "fast" || got.Scope != ScopeBoth || got.Weight != 1 {
		t.Fatalf("default optional = %+v, want both fast weight 1", got)
	}
}

func TestCompileWithOptionsUsesDefaultOptionalWeight(t *testing.T) {
	q, err := CompileWithOptions([]string{"alpha"}, []string{"beta"}, ScopeBoth, ModeBoost, CompileOptions{DefaultOptionalWeight: 4})
	if err != nil {
		t.Fatal(err)
	}

	if got := q.Optional[0].Weight; got != 4 {
		t.Fatalf("default optional weight = %v, want 4", got)
	}
}

func TestEvaluateRequiredClausesAreAndedBeforeOptionals(t *testing.T) {
	q, err := Compile([]string{"alpha", "beta"}, []string{"gamma"}, ScopeBoth, ModeAny)
	if err != nil {
		t.Fatal(err)
	}

	if _, ok := q.Evaluate(Candidate{Name: "alpha gamma"}, 10); ok {
		t.Fatal("Evaluate() passed without matching every required clause")
	}
	if _, ok := q.Evaluate(Candidate{Name: "alpha beta"}, 10); ok {
		t.Fatal("Evaluate() passed optional-mode any without an optional match")
	}
	if _, ok := q.Evaluate(Candidate{Name: "alpha beta gamma"}, 10); !ok {
		t.Fatal("Evaluate() rejected required AND plus optional OR match")
	}
}

func TestEvaluateOptionalModesAndWeightedRanking(t *testing.T) {
	boost, err := Compile([]string{"handler"}, []string{"fast:2", "safe:0.5"}, ScopeBoth, ModeBoost)
	if err != nil {
		t.Fatal(err)
	}
	eval, ok := boost.Evaluate(Candidate{Name: "handler fast"}, 10)
	if !ok {
		t.Fatal("boost mode excluded a candidate missing one optional")
	}
	if eval.Score != 12 || eval.MatchedOptionals != 1 {
		t.Fatalf("boost eval = %+v, want score 12 with one optional", eval)
	}

	all, err := Compile([]string{"handler"}, []string{"fast", "safe"}, ScopeBoth, ModeAll)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := all.Evaluate(Candidate{Name: "handler fast"}, 10); ok {
		t.Fatal("all mode passed without every optional")
	}
}

func TestEvaluateScopeMatchesNameOrContent(t *testing.T) {
	q, err := Compile([]string{"name:guide", "content:needle"}, []string{"content:nearby:3"}, ScopeBoth, ModeBoost)
	if err != nil {
		t.Fatal(err)
	}

	eval, ok := q.Evaluate(Candidate{Name: "guide.txt", Content: []string{"needle is nearby"}}, 5)
	if !ok {
		t.Fatal("Evaluate() rejected scoped name/content match")
	}
	if eval.Score != 8 {
		t.Fatalf("score = %v, want 8", eval.Score)
	}
	if _, ok := q.Evaluate(Candidate{Name: "notes.txt", Content: []string{"guide needle nearby"}}, 5); ok {
		t.Fatal("Evaluate() let name-scoped required match content")
	}
}

func TestCompileRejectsInvalidModeScopeAndNegativeWeight(t *testing.T) {
	if _, err := Compile([]string{"ok"}, nil, Scope("bad"), ModeBoost); err == nil {
		t.Fatal("Compile() accepted invalid scope")
	}
	if _, err := Compile([]string{"ok"}, nil, ScopeBoth, OptionalMode("bad")); err == nil {
		t.Fatal("Compile() accepted invalid optional mode")
	}
	if _, err := Compile([]string{"ok"}, []string{"bonus:-1"}, ScopeBoth, ModeBoost); err == nil {
		t.Fatal("Compile() accepted negative optional weight")
	}
}
