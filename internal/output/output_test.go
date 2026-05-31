package output

import (
	"bytes"
	"encoding/json"
	"reflect"
	"testing"
)

func TestRenderHumanGolden(t *testing.T) {
	line := 7
	doc := Document{Matches: []Match{
		{Path: "cmd/fuzzy_finder.go", Score: 12.5, Kind: KindFilename, MatchedText: "fuzzy_finder.go"},
		{Path: "docs/guide.txt", Score: 9, Kind: KindContent, Line: &line, MatchedText: "find this needle"},
	}}
	var buf bytes.Buffer

	if err := RenderHuman(&buf, doc); err != nil {
		t.Fatal(err)
	}

	const want = "score=   12.50  kind=filename  path=cmd/fuzzy_finder.go\n" +
		"score=    9.00  kind=content   path=docs/guide.txt  line=7:find this needle\n"
	if got := buf.String(); got != want {
		t.Fatalf("human output = %q, want %q", got, want)
	}
}

func TestRenderJSONSchemaFields(t *testing.T) {
	line := 2
	doc := Document{
		Matches: []Match{{Path: "docs/guide.txt", Score: 42, Kind: KindContent, Line: &line, MatchedText: "needle"}},
		Skips:   []Skip{{Path: "image.bin", Reason: "binary"}},
		Errors:  []Error{{Message: "boom"}},
	}
	var buf bytes.Buffer

	if err := RenderJSON(&buf, doc); err != nil {
		t.Fatal(err)
	}

	var got Document
	if err := json.Unmarshal(buf.Bytes(), &got); err != nil {
		t.Fatalf("json output is invalid: %v\n%s", err, buf.String())
	}
	if !reflect.DeepEqual(got, doc) {
		t.Fatalf("json document = %+v, want %+v", got, doc)
	}
	if !bytes.Contains(buf.Bytes(), []byte("matched_text")) || !bytes.Contains(buf.Bytes(), []byte("errors")) {
		t.Fatalf("json output missing documented fields: %s", buf.String())
	}
}
