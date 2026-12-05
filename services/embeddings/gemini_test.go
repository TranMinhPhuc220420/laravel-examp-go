package embeddings

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestGeminiEmbedsBatchWithTaskAndDimension(t *testing.T) {
	wantTexts := []string{"first passage", "second passage"}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1beta/models/gemini-embedding-001:batchEmbedContents" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		if r.Header.Get("x-goog-api-key") != "secret-key" || r.URL.RawQuery != "" {
			t.Errorf("API key must be sent only in its header")
		}
		var body struct {
			Requests []struct {
				Model   string `json:"model"`
				Task    string `json:"taskType"`
				Output  int    `json:"outputDimensionality"`
				Content struct {
					Parts []struct {
						Text string `json:"text"`
					} `json:"parts"`
				} `json:"content"`
			} `json:"requests"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
			return
		}
		if len(body.Requests) != len(wantTexts) {
			t.Errorf("got %d requests, want %d", len(body.Requests), len(wantTexts))
		}
		for i, request := range body.Requests {
			if request.Model != "models/gemini-embedding-001" || request.Task != string(TaskDocument) || request.Output != 768 || len(request.Content.Parts) != 1 || request.Content.Parts[0].Text != wantTexts[i] {
				t.Errorf("request %d is incorrect: %+v", i, request)
			}
		}
		_, _ = fmt.Fprintf(w, `{"embeddings":[{"values":%s},{"values":%s}]}`, vectorJSON(1), vectorJSON(2))
	}))
	defer server.Close()

	client := testGemini(server.URL, "secret-key", time.Second)
	got, err := client.Embed(t.Context(), wantTexts, TaskDocument)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || len(got[0]) != 768 || len(got[1]) != 768 || got[0][0] != 1 || got[1][0] != 2 {
		t.Fatalf("unexpected vectors: lengths %d, %d and first values %v", len(got[0]), len(got[1]), []float32{got[0][0], got[1][0]})
	}
}

func TestGeminiRejectsInvalidVectors(t *testing.T) {
	cases := map[string]string{
		"wrong count":     `{"embeddings":[]}`,
		"wrong dimension": `{"embeddings":[{"values":[0,1]}]}`,
		"empty values":    `{"embeddings":[{"values":[]}]}`,
		"infinite value":  `{"embeddings":[{"values":[1e9999]}]}`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			server := jsonServer(t, http.StatusOK, body)
			_, err := testGemini(server.URL, "key", time.Second).Embed(t.Context(), []string{"text"}, TaskQuery)
			if err == nil {
				t.Fatal("expected invalid embedding response to fail")
			}
		})
	}
}

func TestGeminiSanitizesProviderErrorsAndURLs(t *testing.T) {
	server := jsonServer(t, http.StatusTooManyRequests, `{"error":{"message":"secret text secret-key"}}`)
	_, err := testGemini(server.URL, "secret-key", time.Second).Embed(t.Context(), []string{"secret text"}, TaskDocument)
	if err == nil || err.Error() != "gemini embeddings: HTTP 429" {
		t.Fatalf("got %v", err)
	}

	_, err = testGemini("http://127.0.0.1:1/private/account", "key", time.Second).Embed(t.Context(), []string{"text"}, TaskDocument)
	if err == nil || err.Error() != "gemini embeddings: request failed or timed out" || strings.Contains(err.Error(), "private") {
		t.Fatalf("got %v", err)
	}
}

func TestGeminiHonorsCancellationTimeoutAndMissingKey(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err := testGemini("http://127.0.0.1:1", "key", time.Second).Embed(ctx, []string{"text"}, TaskQuery)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v, want context.Canceled", err)
	}

	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		time.Sleep(100 * time.Millisecond)
	}))
	defer server.Close()
	_, err = testGemini(server.URL, "key", 5*time.Millisecond).Embed(t.Context(), []string{"text"}, TaskQuery)
	if err == nil || err.Error() != "gemini embeddings: request failed or timed out" {
		t.Fatalf("got %v", err)
	}

	_, err = testGemini(server.URL, "", time.Second).Embed(t.Context(), []string{"text"}, TaskDocument)
	if err == nil || err.Error() != "gemini embeddings: API key is not set" {
		t.Fatalf("got %v", err)
	}
}

func TestMockEmbeddingsAreDeterministic(t *testing.T) {
	mock := NewMock()
	one, err := mock.Embed(t.Context(), []string{"same", "different"}, TaskDocument)
	if err != nil {
		t.Fatal(err)
	}
	two, err := mock.Embed(t.Context(), []string{"same", "different"}, TaskQuery)
	if err != nil {
		t.Fatal(err)
	}
	if len(one) != 2 || len(one[0]) != 768 || len(one[1]) != 768 || one[0][0] != two[0][0] {
		t.Fatalf("mock embeddings are not deterministic: %d vectors", len(one))
	}
}

func testGemini(baseURL, key string, timeout time.Duration) *Gemini {
	return newGemini(key, "gemini-embedding-001", timeout, baseURL)
}

func jsonServer(t *testing.T, status int, body string) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(server.Close)
	return server
}

func vectorJSON(value int) string {
	values := make([]float32, 768)
	values[0] = float32(value)
	encoded, err := json.Marshal(values)
	if err != nil || math.IsNaN(float64(values[0])) {
		panic("invalid test vector")
	}
	return string(encoded)
}
