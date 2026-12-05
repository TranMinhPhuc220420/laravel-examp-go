package workflows

import (
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestNormalizeText(t *testing.T) {
	got := normalizeText("  a \r\nb\r\r\r\n\nc\t\n")
	want := "a\nb\n\nc"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestShortTextIsOneChunk(t *testing.T) {
	got := splitIntoChunks("a\n\nb", 2000)
	want := []string{"a\n\nb"}
	if !slices.Equal(got, want) {
		t.Fatalf("got %#v, want %#v", got, want)
	}
}

func TestParagraphsArePackedUpToTheLimit(t *testing.T) {
	p1 := strings.Repeat("x", 900)
	p2 := strings.Repeat("x", 900)
	p3 := strings.Repeat("x", 900)
	text := p1 + "\n\n" + p2 + "\n\n" + p3

	got := splitIntoChunks(text, 2000)
	want := []string{p1 + "\n\n" + p2, p3}
	if !slices.Equal(got, want) {
		t.Fatalf("got %d chunks, want %d", len(got), len(want))
	}
	if runes := utf8.RuneCountInString(got[0]); runes != 1802 {
		t.Fatalf("first chunk has %d runes, want 1802", runes)
	}
}

func TestLongParagraphIsSplitOnRuneBoundaries(t *testing.T) {
	text := strings.Repeat("あ", 4500)
	chunks := splitIntoChunks(text, 2000)

	if len(chunks) != 3 {
		t.Fatalf("got %d chunks, want 3", len(chunks))
	}

	wantCounts := []int{2000, 2000, 500}
	for i, chunk := range chunks {
		if !utf8.ValidString(chunk) {
			t.Fatalf("chunk %d is not valid UTF-8", i)
		}
		if gotCount := utf8.RuneCountInString(chunk); gotCount != wantCounts[i] {
			t.Fatalf("chunk %d has %d runes, want %d", i, gotCount, wantCounts[i])
		}
	}

	if strings.Join(chunks, "") != text {
		t.Fatal("joined chunks do not match original text")
	}
}

func TestEmptyTextHasNoChunks(t *testing.T) {
	if got := splitIntoChunks("", 2000); got != nil {
		t.Fatalf("got %#v, want nil", got)
	}
}
