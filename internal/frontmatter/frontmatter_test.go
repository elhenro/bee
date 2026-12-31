package frontmatter

import (
	"strings"
	"testing"
)

type testStep struct {
	ID      string            `yaml:"id"`
	Tool    string            `yaml:"tool"`
	Args    map[string]any    `yaml:"args"`
	Tools   []string          `yaml:"tools"`
	Prompt  string            `yaml:"prompt"`
	OnFail  string            `yaml:"on_failure"`
	Enabled bool              `yaml:"enabled"`
	Extra   map[string]string `yaml:"extra"`
}

type testDoc struct {
	Name  string     `yaml:"name"`
	Tools []string   `yaml:"tools"`
	Steps []testStep `yaml:"steps"`
}

func TestUnmarshalSubset(t *testing.T) {
	src := `name: tidy
tools: [bash, "read", find]
steps:
  - id: read
    tool: read
    enabled: true
    args:
      path: main.go
      pattern: "$1"
    extra:
      command: "go fmt ./..."
  - id: explain
    tool: bash
    tools: [bash, edit]
    on_failure: escalate
    prompt: |
      line one
      {{step}}

      line three
`
	var got testDoc
	if err := Unmarshal([]byte(src), &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if got.Name != "tidy" || len(got.Tools) != 3 || got.Tools[1] != "read" {
		t.Fatalf("top-level mismatch: %+v", got)
	}
	if len(got.Steps) != 2 {
		t.Fatalf("want 2 steps, got %d", len(got.Steps))
	}
	s0 := got.Steps[0]
	if !s0.Enabled || s0.Args["path"] != "main.go" || s0.Args["pattern"] != "$1" {
		t.Errorf("nested block args mismatch: %+v", s0)
	}
	if s0.Extra["command"] != "go fmt ./..." {
		t.Errorf("quoted map value lost: %+v", s0.Extra)
	}
	s1 := got.Steps[1]
	if len(s1.Tools) != 2 || s1.Tools[1] != "edit" || s1.OnFail != "escalate" {
		t.Errorf("inline list/field mismatch: %+v", s1)
	}
	wantPrompt := "line one\n{{step}}\n\nline three\n"
	if s1.Prompt != wantPrompt {
		t.Errorf("block scalar = %q, want %q", s1.Prompt, wantPrompt)
	}
}

func TestUnmarshalQuotedAndFlowMap(t *testing.T) {
	src := `name: "quoted: name"
tools: ['a,b', "c d"]
steps:
  - id: s1
    args: {path: NOTE, content: "{{args}}", count: 2}
    prompt: "has \"quote\"\nand newline"
`
	var got testDoc
	if err := Unmarshal([]byte(src), &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if got.Name != "quoted: name" || len(got.Tools) != 2 || got.Tools[0] != "a,b" {
		t.Fatalf("quoted values mismatch: %+v", got)
	}
	if len(got.Steps) != 1 {
		t.Fatalf("want 1 step, got %d", len(got.Steps))
	}
	st := got.Steps[0]
	if st.Args["path"] != "NOTE" || st.Args["content"] != "{{args}}" {
		t.Errorf("flow map mismatch: %+v", st.Args)
	}
	if st.Prompt != "has \"quote\"\nand newline" {
		t.Errorf("escape decoding mismatch: %q", st.Prompt)
	}
}

func TestUnmarshalRejectsInvalid(t *testing.T) {
	cases := map[string]string{
		"unterminated double quote": "name: \"oops\n",
		"unterminated single quote": "name: 'oops\n",
		"colon in plain value":      "name: a: b\n",
		"missing colon":             "name\n",
		"unterminated flow list":    "tools: [a, b\n",
		"empty plain sequence item": "tools: [a, , b]\n",
	}
	for name, src := range cases {
		var got testDoc
		if err := Unmarshal([]byte(src), &got); err == nil {
			t.Errorf("%s: expected error, got %+v", name, got)
		}
	}
}

func TestQuoteRoundTrip(t *testing.T) {
	values := []string{
		"", "plain", "has: colon", `has "quote"`, "with\nnewline",
		"- leading dash", "? question", "-", "null", "~", "yes", "123",
		"a # b", "{{argv.0}}", "echo 'hi'", "go fmt ./...",
	}
	for _, in := range values {
		src := "v: " + Quote(in) + "\n"
		var got struct {
			V string `yaml:"v"`
		}
		if err := Unmarshal([]byte(src), &got); err != nil {
			t.Errorf("Quote(%q) -> %q: %v", in, Quote(in), err)
			continue
		}
		if got.V != in {
			t.Errorf("Quote(%q) round-tripped to %q (encoded %q)", in, got.V, Quote(in))
		}
	}
}

func TestBlockScalarStripsCommonIndent(t *testing.T) {
	var got struct {
		Prompt string `yaml:"prompt"`
	}
	src := "prompt: |-\n    a\n      b\n    c\n"
	if err := Unmarshal([]byte(src), &got); err != nil {
		t.Fatal(err)
	}
	if want := "a\n  b\nc"; got.Prompt != want {
		t.Errorf("prompt = %q, want %q", got.Prompt, want)
	}
	if strings.Contains(got.Prompt, "    ") {
		t.Errorf("indent not stripped: %q", got.Prompt)
	}
}

func TestSequenceItemExtraSpacesKeepMappingAlignment(t *testing.T) {
	var got struct {
		Steps []struct {
			ID   string `yaml:"id"`
			Tool string `yaml:"tool"`
		} `yaml:"steps"`
	}
	src := "steps:\n  -   id: a\n      tool: read\n  - id: b\n    tool: bash\n"
	if err := Unmarshal([]byte(src), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Steps) != 2 || got.Steps[0].ID != "a" || got.Steps[0].Tool != "read" || got.Steps[1].ID != "b" || got.Steps[1].Tool != "bash" {
		t.Fatalf("steps = %+v", got.Steps)
	}
}
