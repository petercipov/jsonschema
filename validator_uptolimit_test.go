package jsonschema_test

import (
	"strings"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

// compileUpTo compiles one schema from JSON text for the ValidateUpTo tests.
func compileUpTo(t *testing.T, schema string) *jsonschema.Schema {
	t.Helper()
	doc, err := jsonschema.UnmarshalJSON(strings.NewReader(schema))
	if err != nil {
		t.Fatal(err)
	}
	c := jsonschema.NewCompiler()
	if err := c.AddResource("schema.json", doc); err != nil {
		t.Fatal(err)
	}
	return c.MustCompile("schema.json")
}

// leaves counts the errors that have no causes: one per broken rule.
func leaves(err error) int {
	if err == nil {
		return 0
	}
	var count func(e *jsonschema.ValidationError) int
	count = func(e *jsonschema.ValidationError) int {
		if len(e.Causes) == 0 {
			return 1
		}
		n := 0
		for _, c := range e.Causes {
			n += count(c)
		}
		return n
	}
	return count(err.(*jsonschema.ValidationError))
}

// upTo is the error of ValidateUpTo alone.
func upTo(sch *jsonschema.Schema, v any, maxErrors int) error {
	_, err := sch.ValidateUpTo(v, maxErrors)
	return err
}

func manyStrings(n int) []any {
	items := make([]any, n)
	for i := range items {
		items[i] = "not a number"
	}
	return items
}

func TestValidateUpToStopsCollectingErrorsNearTheLimit(t *testing.T) {
	sch := compileUpTo(t, `{"type": "array", "items": {"type": "integer"}}`)
	items := manyStrings(10000)

	if got := leaves(sch.Validate(items)); got != 10000 {
		t.Fatalf("Validate found %d errors, want all 10000", got)
	}
	got := leaves(upTo(sch, items, 100))
	if got < 100 || got > 110 {
		t.Fatalf("ValidateUpTo(100) found %d errors, want about 100", got)
	}
}

// The limit counts the errors that name a broken rule, not those that only
// group others, such as the one a $ref adds around its target's errors.
func TestValidateUpToCountsOnlyErrorsThatNameABrokenRule(t *testing.T) {
	sch := compileUpTo(t, `{
		"type": "array",
		"items": {"$ref": "#/$defs/line"},
		"$defs": {"line": {"type": "object", "required": ["sku"]}}
	}`)
	items := make([]any, 1000)
	for i := range items {
		items[i] = map[string]any{}
	}
	got := leaves(upTo(sch, items, 100))
	if got < 100 || got > 110 {
		t.Fatalf("ValidateUpTo(100) found %d errors, want about 100", got)
	}
}

func TestValidateUpToKeepsTheFirstErrorsInOrder(t *testing.T) {
	sch := compileUpTo(t, `{"type": "array", "items": {"type": "integer"}}`)
	_, verr := sch.ValidateUpTo(manyStrings(1000), 10)
	err := verr.(*jsonschema.ValidationError)
	first := err.Causes[0]
	for len(first.Causes) > 0 {
		first = first.Causes[0]
	}
	if loc := strings.Join(first.InstanceLocation, "/"); loc != "0" {
		t.Fatalf("first error is at %q, want item 0", loc)
	}
}

func TestValidateUpToLimitsErrorsInObjectsAndNestedChecks(t *testing.T) {
	sch := compileUpTo(t, `{
		"type": "object",
		"additionalProperties": {"type": "array", "items": {"type": "integer"}},
		"propertyNames": {"maxLength": 1}
	}`)
	obj := map[string]any{}
	for _, name := range []string{"aa", "bb", "cc", "dd", "ee"} {
		obj[name] = manyStrings(1000)
	}
	if got := leaves(upTo(sch, obj, 50)); got > 60 {
		t.Fatalf("ValidateUpTo(50) found %d errors, want about 50", got)
	}
}

func TestValidateUpToLimitsErrorsOfUnevaluatedItems(t *testing.T) {
	sch := compileUpTo(t, `{
		"$schema": "https://json-schema.org/draft/2020-12/schema",
		"prefixItems": [{"type": "string"}],
		"unevaluatedItems": {"type": "integer"}
	}`)
	if got := leaves(upTo(sch, manyStrings(1000), 20)); got > 30 {
		t.Fatalf("ValidateUpTo(20) found %d errors, want about 20", got)
	}
}

func TestValidateUpToLimitsErrorsKeptByContains(t *testing.T) {
	sch := compileUpTo(t, `{"contains": {"type": "integer"}}`)
	if got := leaves(upTo(sch, manyStrings(1000), 20)); got > 30 {
		t.Fatalf("ValidateUpTo(20) found %d errors, want about 20", got)
	}
}

// The limit never changes whether a value is valid: a part of the check
// stops early only once it has failed on its own.
func TestValidateUpToNeverChangesTheVerdict(t *testing.T) {
	cases := []struct {
		name   string
		schema string
		value  any
	}{
		{"anyOf passes on the last branch",
			`{"anyOf": [{"items": {"type": "integer"}}, {"items": {"type": "integer"}}, {"type": "array"}]}`,
			manyStrings(500)},
		{"oneOf with exactly one passing branch",
			`{"oneOf": [{"items": {"type": "integer"}}, {"type": "array"}]}`,
			manyStrings(500)},
		{"oneOf with two passing branches",
			`{"oneOf": [{"items": {"type": "integer"}}, {"type": "array"}, {"maxItems": 1000}]}`,
			manyStrings(500)},
		{"not around a failing check",
			`{"not": {"items": {"type": "integer"}}}`,
			manyStrings(500)},
		{"if fails, so else applies",
			`{"if": {"items": {"type": "integer"}}, "else": {"maxItems": 1}}`,
			manyStrings(500)},
		{"contains finds a match after many misses",
			`{"contains": {"type": "integer"}}`,
			append(manyStrings(500), 1)},
		{"allOf fails",
			`{"allOf": [{"items": {"type": "integer"}}, {"type": "array"}]}`,
			manyStrings(500)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sch := compileUpTo(t, tc.schema)
			want := sch.Validate(tc.value) == nil
			for _, limit := range []int{1, 10, 100} {
				if _, err := sch.ValidateUpTo(tc.value, limit); (err == nil) != want {
					t.Fatalf("ValidateUpTo(%d) valid=%v, Validate valid=%v", limit, err == nil, want)
				}
			}
		})
	}
}

func TestValidateUpToWithNoLimitFindsEveryError(t *testing.T) {
	sch := compileUpTo(t, `{"items": {"type": "integer"}}`)
	if got := leaves(upTo(sch, manyStrings(300), 0)); got != 300 {
		t.Fatalf("ValidateUpTo(0) found %d errors, want all 300", got)
	}
}

func TestValidateUpToSaysWhenTheLimitWasReached(t *testing.T) {
	sch := compileUpTo(t, `{"items": {"type": "integer"}}`)
	if reached, _ := sch.ValidateUpTo(manyStrings(20), 20); !reached {
		t.Fatal("20 errors with a limit of 20: reached is false, want true")
	}
	if reached, _ := sch.ValidateUpTo(manyStrings(19), 20); reached {
		t.Fatal("19 errors with a limit of 20: reached is true, want false")
	}
	if reached, _ := sch.ValidateUpTo(manyStrings(300), 0); reached {
		t.Fatal("no limit: reached is true, want false")
	}
}
