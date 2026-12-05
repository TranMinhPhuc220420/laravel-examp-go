package embeddings

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const geminiBaseURL = "https://generativelanguage.googleapis.com"

type Gemini struct {
	apiKey  string
	model   string
	client  *http.Client
	baseURL string
}

// NewGemini builds a client for the native Gemini embeddings API. An empty
// baseURL means Google's public endpoint.
func NewGemini(apiKey, model string, timeout time.Duration, baseURL string) *Gemini {
	if baseURL == "" {
		baseURL = geminiBaseURL
	}
	if model == "" {
		model = "gemini-embedding-001"
	}
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	return &Gemini{apiKey: apiKey, model: model, client: &http.Client{Timeout: timeout}, baseURL: strings.TrimRight(baseURL, "/")}
}

func (g *Gemini) Embed(ctx context.Context, texts []string, task Task) ([][]float32, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if g.apiKey == "" {
		return nil, errors.New("gemini embeddings: API key is not set")
	}
	if task != TaskDocument && task != TaskQuery {
		return nil, errors.New("gemini embeddings: unsupported task")
	}
	if len(texts) == 0 {
		return [][]float32{}, nil
	}
	requests := make([]embedRequest, len(texts))
	for i, text := range texts {
		requests[i] = embedRequest{Model: "models/" + g.model, Content: embedContent{Parts: []embedPart{{Text: text}}}, TaskType: task, OutputDimensionality: Dimensions}
	}
	body, err := json.Marshal(struct {
		Requests []embedRequest `json:"requests"`
	}{requests})
	if err != nil {
		return nil, errors.New("gemini embeddings: could not encode request")
	}
	endpoint := g.baseURL + "/v1beta/models/" + url.PathEscape(g.model) + ":batchEmbedContents"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, errors.New("gemini embeddings: could not create request")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-goog-api-key", g.apiKey)
	resp, err := g.client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, errors.New("gemini embeddings: request failed or timed out")
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("gemini embeddings: HTTP %d", resp.StatusCode)
	}
	var result struct {
		Embeddings []struct {
			Values []float32 `json:"values"`
		} `json:"embeddings"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 16<<20)).Decode(&result); err != nil {
		return nil, errors.New("gemini embeddings: invalid response")
	}
	if len(result.Embeddings) != len(texts) {
		return nil, errors.New("gemini embeddings: invalid vector count")
	}
	vectors := make([][]float32, len(result.Embeddings))
	for i, embedding := range result.Embeddings {
		if len(embedding.Values) != Dimensions {
			return nil, errors.New("gemini embeddings: invalid vector dimensions")
		}
		for _, value := range embedding.Values {
			if math.IsNaN(float64(value)) || math.IsInf(float64(value), 0) {
				return nil, errors.New("gemini embeddings: invalid vector values")
			}
		}
		vectors[i] = embedding.Values
	}
	return vectors, nil
}

type embedRequest struct {
	Model                string       `json:"model"`
	Content              embedContent `json:"content"`
	TaskType             Task         `json:"taskType"`
	OutputDimensionality int          `json:"outputDimensionality"`
}

type embedContent struct {
	Parts []embedPart `json:"parts"`
}

type embedPart struct {
	Text string `json:"text"`
}
