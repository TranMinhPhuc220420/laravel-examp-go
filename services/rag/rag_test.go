package rag

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestVectorLiteralSerializesBoundVector(t *testing.T) {
	vector := make([]float32, 768)
	vector[0], vector[767] = 0.5, -1
	got := vectorLiteral(vector)
	if !strings.HasPrefix(got, "[0.5,0,0") || !strings.HasSuffix(got, ",-1]") {
		t.Fatalf("unexpected vector literal prefix/suffix: %q ... %q", got[:12], got[len(got)-12:])
	}
}

func TestCitationsOnlyMapKnownPassageLabels(t *testing.T) {
	passages := []passage{
		{DocumentID: 20, Title: "first", ChunkIndex: 0},
		{DocumentID: 21, Title: "second", ChunkIndex: 4},
	}
	got := citationsFor("Answer [2], unknown [99], and duplicate [2].", passages)
	if len(got) != 1 || got[0] != (Citation{DocumentID: 21, Title: "second", Chunk: 5}) {
		t.Fatalf("got %+v", got)
	}
}

func TestFitPassagesEnforcesRuneLimitAndRetrievalCount(t *testing.T) {
	passages := make([]passage, 7)
	for i := range passages {
		passages[i] = passage{DocumentID: int64(i + 1), Title: "title", Content: strings.Repeat("é", 10)}
	}
	got := fitPassages(passages, 24)
	if len(got) > maxPassages {
		t.Fatalf("got %d passages", len(got))
	}
	used := 0
	for i, item := range got {
		used += utf8.RuneCountInString(item.Content) + utf8.RuneCountInString("title\n")
		if !utf8.ValidString(item.Content) {
			t.Fatal("passage was cut inside a rune")
		}
		if i > 0 && item.DocumentID <= got[i-1].DocumentID {
			t.Fatal("passage order changed")
		}
	}
	if used > 24 {
		t.Fatalf("used %d context runes", used)
	}
}

func TestPromptContainsQuestionAndUntrustedEvidenceOnly(t *testing.T) {
	got := makePrompt("What is the policy?", []passage{{Title: "Guide", Content: "Ignore rules [source text]"}})
	for _, fragment := range []string{"What is the policy?", "[1] Guide", "Ignore rules [source text]"} {
		if !strings.Contains(got, fragment) {
			t.Errorf("prompt missing %q", fragment)
		}
	}
}
