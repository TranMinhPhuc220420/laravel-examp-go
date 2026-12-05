package feature_test

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/workflowtest"

	"app/database/factories"
	"app/models"
	"app/services/embeddings"
	"app/tests"
	"app/workflows"
)

func TestALiveDocumentUsesTheFallbackProvider(t *testing.T) {
	gemini := llmServer(t, http.StatusTooManyRequests, `{}`)
	groq := llmServer(t, http.StatusOK, `{"id":"1","object":"chat.completion","created":0,"model":"m","choices":[{"index":0,"finish_reason":"stop","message":{"role":"assistant","content":"Live summary."}}]}`)
	embedding := llmServer(t, http.StatusOK, `{"embeddings":[{"values":[1`+strings.Repeat(",0", embeddings.Dimensions-1)+`]}]}`)
	client := tests.New(t, laraveltest.Env(map[string]string{
		"RAG_EMBEDDING_BASE_URL": embedding,
		"LLM_DRIVER":             "live", "LLM_PROVIDERS": "gemini,groq",
		"LLM_GEMINI_API_KEY": "test", "LLM_GEMINI_MODEL": "test", "LLM_GEMINI_BASE_URL": gemini,
		"LLM_GROQ_API_KEY": "test", "LLM_GROQ_MODEL": "test", "LLM_GROQ_BASE_URL": groq,
	}))
	user := client.Create(factories.User)
	doc := createDoc(client, user, "sample document")
	workflowtest.Start(client, workflows.ProcessDocument{DocumentID: doc.ID}).AssertCompleted()
	client.AssertDatabaseHas("documents", db.Values{
		"id": doc.ID, "status": models.StatusDone, "summary": "Live summary.", "provider": "groq",
	})
}

func llmServer(t *testing.T, status int, body string) string {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = fmt.Fprint(w, body)
	}))
	t.Cleanup(server.Close)
	return server.URL
}
