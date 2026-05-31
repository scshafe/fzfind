package output

import (
	"encoding/json"
	"fmt"
	"io"
)

const (
	KindFilename = "filename"
	KindContent  = "content"
)

// JSON schema:
//
//	{
//	  "matches": [{
//	    "path": string,          // slash-separated path relative to the search root
//	    "score": number,         // ranking score; larger sorts first
//	    "kind": string,          // "filename" or "content"
//	    "line": number|null,     // 1-based content line, null for filename matches
//	    "matched_text": string,  // filename for filename matches, line text for content matches
//	    "source": string         // optional remote target name; omitted for local results
//	  }],
//	  "skips": [{"path": string, "reason": string, "source": string}], // reason is "binary" or "large"
//	  "errors": [{"message": string, "source": string}]
//	}
type Document struct {
	Matches []Match `json:"matches"`
	Skips   []Skip  `json:"skips"`
	Errors  []Error `json:"errors"`
}

type Match struct {
	Path        string  `json:"path"`
	Score       float64 `json:"score"`
	Kind        string  `json:"kind"`
	Line        *int    `json:"line"`
	MatchedText string  `json:"matched_text"`
	Source      string  `json:"source,omitempty"`
}

type Skip struct {
	Path   string `json:"path"`
	Reason string `json:"reason"`
	Source string `json:"source,omitempty"`
}

type Error struct {
	Message string `json:"message"`
	Source  string `json:"source,omitempty"`
}

func RenderHuman(w io.Writer, doc Document) error {
	for _, match := range doc.Matches {
		source := ""
		if match.Source != "" {
			source = "  source=" + match.Source
		}
		if match.Line != nil {
			if _, err := fmt.Fprintf(w, "score=%8.2f  kind=%-8s  path=%s%s  line=%d:%s\n", match.Score, match.Kind, match.Path, source, *match.Line, match.MatchedText); err != nil {
				return err
			}
			continue
		}
		if _, err := fmt.Fprintf(w, "score=%8.2f  kind=%-8s  path=%s%s\n", match.Score, match.Kind, match.Path, source); err != nil {
			return err
		}
	}
	return nil
}

func RenderJSON(w io.Writer, doc Document) error {
	if doc.Matches == nil {
		doc.Matches = []Match{}
	}
	if doc.Skips == nil {
		doc.Skips = []Skip{}
	}
	if doc.Errors == nil {
		doc.Errors = []Error{}
	}
	encoder := json.NewEncoder(w)
	encoder.SetIndent("", "  ")
	return encoder.Encode(doc)
}
