package jsonschema_test

import (
	"strings"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/santhosh-tekuri/jsonschema/v6/kind"
)

// compileWithMax compiles one schema from JSON text, with a limit of
// maxErrors errors (0 for none).
func compileWithMax(t *testing.T, schema string, maxErrors int) *jsonschema.Schema {
	t.Helper()
	doc, err := jsonschema.UnmarshalJSON(strings.NewReader(schema))
	if err != nil {
		t.Fatal(err)
	}
	c := jsonschema.NewCompiler()
	c.MaxErrors(maxErrors)
	if err := c.AddResource("schema.json", doc); err != nil {
		t.Fatal(err)
	}
	return c.MustCompile("schema.json")
}

// leaves counts the errors that have no causes: one per broken rule. The
// error that says the limit was reached is not one.
func leaves(err error) int {
	if err == nil {
		return 0
	}
	var count func(e *jsonschema.ValidationError) int
	count = func(e *jsonschema.ValidationError) int {
		if _, ok := e.ErrorKind.(*kind.ErrorLimit); ok {
			return 0
		}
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

// limitReached says the error ends with the one that says the limit was
// reached.
func limitReached(err error) bool {
	verr, ok := err.(*jsonschema.ValidationError)
	if !ok || len(verr.Causes) == 0 {
		return false
	}
	_, ok = verr.Causes[len(verr.Causes)-1].ErrorKind.(*kind.ErrorLimit)
	return ok
}

func manyStrings(n int) []any {
	items := make([]any, n)
	for i := range items {
		items[i] = "not a number"
	}
	return items
}

func TestMaxErrorsStopsCollectingErrorsNearTheLimit(t *testing.T) {
	schema := `{"type": "array", "items": {"type": "integer"}}`
	items := manyStrings(10000)

	if got := leaves(compileWithMax(t, schema, 0).Validate(items)); got != 10000 {
		t.Fatalf("with no limit Validate found %d errors, want all 10000", got)
	}
	got := leaves(compileWithMax(t, schema, 100).Validate(items))
	if got < 100 || got > 110 {
		t.Fatalf("MaxErrors(100) found %d errors, want about 100", got)
	}
}

// The limit counts the errors that name a broken rule, not those that only
// group others, such as the one a $ref adds around its target's errors.
func TestMaxErrorsCountsOnlyErrorsThatNameABrokenRule(t *testing.T) {
	sch := compileWithMax(t, `{
		"type": "array",
		"items": {"$ref": "#/$defs/line"},
		"$defs": {"line": {"type": "object", "required": ["sku"]}}
	}`, 100)
	items := make([]any, 1000)
	for i := range items {
		items[i] = map[string]any{}
	}
	got := leaves(sch.Validate(items))
	if got < 100 || got > 110 {
		t.Fatalf("MaxErrors(100) found %d errors, want about 100", got)
	}
}

func TestMaxErrorsKeepsTheFirstErrorsInOrder(t *testing.T) {
	sch := compileWithMax(t, `{"type": "array", "items": {"type": "integer"}}`, 10)
	err := sch.Validate(manyStrings(1000)).(*jsonschema.ValidationError)
	first := err.Causes[0]
	for len(first.Causes) > 0 {
		first = first.Causes[0]
	}
	if loc := strings.Join(first.InstanceLocation, "/"); loc != "0" {
		t.Fatalf("first error is at %q, want item 0", loc)
	}
}

func TestMaxErrorsLimitsErrorsInObjectsAndNestedChecks(t *testing.T) {
	sch := compileWithMax(t, `{
		"type": "object",
		"additionalProperties": {"type": "array", "items": {"type": "integer"}},
		"propertyNames": {"maxLength": 1}
	}`, 50)
	obj := map[string]any{}
	for _, name := range []string{"aa", "bb", "cc", "dd", "ee"} {
		obj[name] = manyStrings(1000)
	}
	if got := leaves(sch.Validate(obj)); got > 60 {
		t.Fatalf("MaxErrors(50) found %d errors, want about 50", got)
	}
}

func TestMaxErrorsLimitsErrorsOfUnevaluatedItems(t *testing.T) {
	sch := compileWithMax(t, `{
		"$schema": "https://json-schema.org/draft/2020-12/schema",
		"prefixItems": [{"type": "string"}],
		"unevaluatedItems": {"type": "integer"}
	}`, 20)
	if got := leaves(sch.Validate(manyStrings(1000))); got > 30 {
		t.Fatalf("MaxErrors(20) found %d errors, want about 20", got)
	}
}

func TestMaxErrorsLimitsErrorsKeptByContains(t *testing.T) {
	sch := compileWithMax(t, `{"contains": {"type": "integer"}}`, 20)
	if got := leaves(sch.Validate(manyStrings(1000))); got > 30 {
		t.Fatalf("MaxErrors(20) found %d errors, want about 20", got)
	}
}

// The limit never changes whether a value is valid: a part of the check
// stops early only once it has failed on its own.
func TestMaxErrorsNeverChangesTheVerdict(t *testing.T) {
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
			want := compileWithMax(t, tc.schema, 0).Validate(tc.value) == nil
			for _, limit := range []int{1, 10, 100} {
				if err := compileWithMax(t, tc.schema, limit).Validate(tc.value); (err == nil) != want {
					t.Fatalf("MaxErrors(%d) valid=%v, with no limit valid=%v", limit, err == nil, want)
				}
			}
		})
	}
}

func TestMaxErrorsSaysWhenTheLimitWasReached(t *testing.T) {
	sch := compileWithMax(t, `{"items": {"type": "integer"}}`, 20)
	err := sch.Validate(manyStrings(20))
	if !limitReached(err) {
		t.Fatal("20 errors with a limit of 20: no error says the limit was reached")
	}
	last := err.(*jsonschema.ValidationError).Causes[20]
	if got := last.ErrorKind.(*kind.ErrorLimit).Max; got != 20 {
		t.Fatalf("the limit error says %d, want 20", got)
	}
	if limitReached(sch.Validate(manyStrings(19))) {
		t.Fatal("19 errors with a limit of 20: an error says the limit was reached")
	}
	if limitReached(compileWithMax(t, `{"items": {"type": "integer"}}`, 0).Validate(manyStrings(300))) {
		t.Fatal("no limit: an error says the limit was reached")
	}
}
