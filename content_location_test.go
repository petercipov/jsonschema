package jsonschema_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/santhosh-tekuri/jsonschema/v6/kind"
)

// compileWithContent compiles a schema with content assertions on.
func compileWithContent(t *testing.T, schema string) *jsonschema.Schema {
	t.Helper()
	doc, err := jsonschema.UnmarshalJSON(strings.NewReader(schema))
	if err != nil {
		t.Fatal(err)
	}
	c := jsonschema.NewCompiler()
	c.AssertContent()
	if err := c.AddResource("schema.json", doc); err != nil {
		t.Fatal(err)
	}
	return c.MustCompile("schema.json")
}

const jsonInText = `{"properties": {"messages": {"items": {"properties": {"body": {
	"type": "string", "contentMediaType": "application/json",
	"contentSchema": {"properties": {"lines": {"items": {"properties": {"orderId": {"type": "string"}}}}}}
}}}}}}`

func TestAMistakeInsideJSONTextIsPlacedInsideTheTextField(t *testing.T) {
	sch := compileWithContent(t, jsonInText)
	err := sch.Validate(readJSON(t, `{"messages": [{"body": "{\"lines\": [{\"orderId\": 5}]}"}]}`))
	verr, _ := err.(*jsonschema.ValidationError)
	typeErr := findErrorByKind[*kind.Type](verr)
	if typeErr == nil {
		t.Fatalf("want a type error, got %v", err)
	}
	want := []string{"messages", "0", "body", "lines", "0", "orderId"}
	if !slices.Equal(typeErr.InstanceLocation, want) {
		t.Fatalf("want the place %v, got %v", want, typeErr.InstanceLocation)
	}
}

func TestTheContentSchemaErrorStaysAtTheTextField(t *testing.T) {
	sch := compileWithContent(t, jsonInText)
	err := sch.Validate(readJSON(t, `{"messages": [{"body": "{\"lines\": [{\"orderId\": 5}]}"}]}`))
	verr, _ := err.(*jsonschema.ValidationError)
	contentErr := findErrorByKind[*kind.ContentSchema](verr)
	if contentErr == nil {
		t.Fatalf("want a contentSchema error, got %v", err)
	}
	if want := []string{"messages", "0", "body"}; !slices.Equal(contentErr.InstanceLocation, want) {
		t.Fatalf("want the place %v, got %v", want, contentErr.InstanceLocation)
	}
}
