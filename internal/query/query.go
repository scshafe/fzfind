package query

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
)

type Scope string

const (
	ScopeName    Scope = "name"
	ScopeContent Scope = "content"
	ScopeBoth    Scope = "both"
)

type OptionalMode string

const (
	ModeBoost OptionalMode = "boost"
	ModeAny   OptionalMode = "any"
	ModeAll   OptionalMode = "all"
)

// Clause is a compiled required or optional regex pattern.
type Clause struct {
	Pattern string
	Scope   Scope
	Weight  float64
	re      *regexp.Regexp
}

// Query is the compiled query model. Required clauses are ANDed. Optional
// clauses boost by default, or become any/all gates when requested.
type Query struct {
	Required     []Clause
	Optional     []Clause
	OptionalMode OptionalMode
}

// Candidate is the searchable text for one result candidate.
type Candidate struct {
	Name    string
	Content []string
}

type Evaluation struct {
	Score            float64
	MatchedOptionals int
}

type ScoreFunc func(pattern, text string) (int, bool)

type CompileOptions struct {
	DefaultOptionalWeight float64
}

// Compile validates and compiles CLI query clauses.
func Compile(required, optional []string, defaultScope Scope, mode OptionalMode) (*Query, error) {
	return CompileWithOptions(required, optional, defaultScope, mode, CompileOptions{DefaultOptionalWeight: 1})
}

// CompileWithOptions validates and compiles CLI query clauses with caller
// supplied search defaults.
func CompileWithOptions(required, optional []string, defaultScope Scope, mode OptionalMode, opts CompileOptions) (*Query, error) {
	if err := validateScope(defaultScope); err != nil {
		return nil, err
	}
	if err := validateMode(mode); err != nil {
		return nil, err
	}
	if math.IsNaN(opts.DefaultOptionalWeight) || math.IsInf(opts.DefaultOptionalWeight, 0) || opts.DefaultOptionalWeight < 0 {
		return nil, errors.New("default optional weight must be a non-negative finite number")
	}
	if len(required) == 0 {
		return nil, errors.New("at least one required pattern is required")
	}

	q := &Query{OptionalMode: mode}
	for _, raw := range required {
		clause, err := compileClause(raw, defaultScope, 0, false)
		if err != nil {
			return nil, fmt.Errorf("required pattern %q: %w", raw, err)
		}
		q.Required = append(q.Required, clause)
	}
	for _, raw := range optional {
		clause, err := compileClause(raw, defaultScope, opts.DefaultOptionalWeight, true)
		if err != nil {
			return nil, fmt.Errorf("optional pattern %q: %w", raw, err)
		}
		q.Optional = append(q.Optional, clause)
	}
	return q, nil
}

// Evaluate applies required gates, optional-mode gates, and optional boosts.
func (q *Query) Evaluate(candidate Candidate, baseScore float64) (Evaluation, bool) {
	for _, required := range q.Required {
		if !required.Matches(candidate) {
			return Evaluation{}, false
		}
	}

	eval := Evaluation{Score: baseScore}
	for _, optional := range q.Optional {
		if optional.Matches(candidate) {
			eval.Score += optional.Weight
			eval.MatchedOptionals++
		}
	}

	switch q.OptionalMode {
	case ModeAny:
		if len(q.Optional) > 0 && eval.MatchedOptionals == 0 {
			return Evaluation{}, false
		}
	case ModeAll:
		if eval.MatchedOptionals != len(q.Optional) {
			return Evaluation{}, false
		}
	}
	return eval, true
}

// BaseScore returns the summed fuzzy score for required clauses against the
// fields they are scoped to. Regex-only patterns fall back to a small positive
// base once the regex gate has matched.
func (q *Query) BaseScore(candidate Candidate, score ScoreFunc) float64 {
	total := 0
	for _, required := range q.Required {
		best := required.BestScore(candidate, score)
		if best == 0 && required.Matches(candidate) {
			best = 1
		}
		total += best
	}
	return float64(total)
}

func (c Clause) Matches(candidate Candidate) bool {
	for _, text := range c.texts(candidate) {
		if c.re.MatchString(text) {
			return true
		}
	}
	return false
}

func (c Clause) BestScore(candidate Candidate, score ScoreFunc) int {
	best := 0
	for _, text := range c.texts(candidate) {
		if !c.re.MatchString(text) {
			continue
		}
		if got, ok := score(c.Pattern, text); ok && got > best {
			best = got
		}
	}
	return best
}

func (c Clause) texts(candidate Candidate) []string {
	switch c.Scope {
	case ScopeName:
		return []string{candidate.Name}
	case ScopeContent:
		return candidate.Content
	default:
		texts := make([]string, 0, 1+len(candidate.Content))
		texts = append(texts, candidate.Name)
		texts = append(texts, candidate.Content...)
		return texts
	}
}

func compileClause(raw string, defaultScope Scope, defaultWeight float64, allowWeight bool) (Clause, error) {
	pattern := strings.TrimSpace(raw)
	if pattern == "" {
		return Clause{}, errors.New("pattern is empty")
	}

	scope := defaultScope
	if rest, ok := strings.CutPrefix(pattern, string(ScopeName)+":"); ok {
		scope = ScopeName
		pattern = rest
	} else if rest, ok := strings.CutPrefix(pattern, string(ScopeContent)+":"); ok {
		scope = ScopeContent
		pattern = rest
	}
	if pattern == "" {
		return Clause{}, errors.New("pattern is empty")
	}

	weight := defaultWeight
	if allowWeight {
		if idx := strings.LastIndex(pattern, ":"); idx >= 0 {
			before, after := pattern[:idx], pattern[idx+1:]
			if parsed, err := strconv.ParseFloat(after, 64); err == nil {
				if parsed < 0 {
					return Clause{}, errors.New("weight must be non-negative")
				}
				pattern = before
				weight = parsed
			}
		}
	}
	if pattern == "" {
		return Clause{}, errors.New("pattern is empty")
	}

	re, err := regexp.Compile(pattern)
	if err != nil {
		return Clause{}, err
	}
	return Clause{Pattern: pattern, Scope: scope, Weight: weight, re: re}, nil
}

func validateScope(scope Scope) error {
	switch scope {
	case ScopeName, ScopeContent, ScopeBoth:
		return nil
	default:
		return fmt.Errorf("invalid scope %q", scope)
	}
}

func validateMode(mode OptionalMode) error {
	switch mode {
	case ModeBoost, ModeAny, ModeAll:
		return nil
	default:
		return fmt.Errorf("invalid optional mode %q", mode)
	}
}
