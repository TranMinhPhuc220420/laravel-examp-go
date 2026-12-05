package feature_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"app/database/factories"
	"app/services/embeddings"
	"app/services/llm"
	"app/services/rag"
	"app/tests"
	"go.laravel.com/db"
)

func TestGuestsCannotOpenDocumentQuestions(t *testing.T) {
	client := tests.New(t).WithoutRedirects()
	client.Get("/ask").AssertRedirect("/login")
	// A JSON request is not redirected: the framework answers 401 instead.
	client.PostJSON("/questions", map[string]any{"question": "hello"}).AssertStatus(401)
}

func TestQuestionPageDoesNotExposeDocumentContentOrVectors(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	createDoc(client, user, "private question context")
	client.ActingAs(&user).Get("/ask").AssertOK().AssertInertia("Questions/Index").
		AssertPropMissing("documents").AssertPropMissing("content").AssertPropMissing("embedding").AssertDontSee("private question context")
}

func TestQuestionRejectsMoreThanOneThousandCharacters(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	client.ActingAs(&user).PostJSON("/questions", map[string]any{"question": strings.Repeat("あ", 1001)}).AssertInvalid("question")
}

func TestQuestionRequestCannotChooseAnOwner(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	// The explicit owner field is not part of the validated form and cannot become an authorization input.
	response := client.ActingAs(&user).PostJSON("/questions", map[string]any{"question": "unanswerable", "user_id": user.ID + 1})
	response.AssertStatus(200)
	response.AssertJSONPath("sources", []any{})
}

func TestQuestionSearchIsScopedToTheOwner(t *testing.T) {
	client := tests.New(t)
	owner := client.Create(factories.User)
	other := client.Create(factories.User)
	owned := createDoc(client, owner, "owned evidence")
	foreign := createDoc(client, other, "foreign secret evidence")
	queryVector := axisVector(0)
	insertChunk(t, client, owned.ID, "owned evidence", nearVector())
	insertChunk(t, client, foreign.ID, "foreign secret evidence", queryVector)
	generator := &captureGenerator{}
	answer, err := (rag.Questions{
		Embedder: fixedEmbedder{vector: queryVector}, Generator: generator, MaxDistance: 0.65,
	}).Answer(client.Context(), owner.ID, "question")
	if err != nil {
		t.Fatal(err)
	}
	if generator.user == "" || strings.Contains(generator.user, "foreign secret evidence") || !strings.Contains(generator.user, "owned evidence") {
		t.Fatalf("unexpected evidence sent to generator: %q", generator.user)
	}
	if len(answer.Sources) != 1 || answer.Sources[0].DocumentID != owned.ID {
		t.Fatalf("unexpected citations: %+v", answer.Sources)
	}
}

func TestNoEvidenceDoesNotCallGenerator(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	generator := &captureGenerator{}
	answer, err := (rag.Questions{Embedder: fixedEmbedder{vector: axisVector(0)}, Generator: generator}).Answer(client.Context(), user.ID, "question")
	if err != nil {
		t.Fatal(err)
	}
	if generator.calls != 0 || len(answer.Sources) != 0 || answer.Provider != "" {
		t.Fatalf("unexpected answer %+v; generator calls=%d", answer, generator.calls)
	}
}

type fixedEmbedder struct{ vector []float32 }

func (e fixedEmbedder) Embed(context.Context, []string, embeddings.Task) ([][]float32, error) {
	return [][]float32{e.vector}, nil
}

type captureGenerator struct {
	user  string
	calls int
}

func (g *captureGenerator) Generate(_ context.Context, _, user string) (llm.Generation, error) {
	g.user = user
	g.calls++
	return llm.Generation{Text: "supported [1] and unknown [9]", Provider: "test"}, nil
}

func axisVector(axis int) []float32 {
	vector := make([]float32, embeddings.Dimensions)
	vector[axis] = 1
	return vector
}

func nearVector() []float32 {
	vector := make([]float32, embeddings.Dimensions)
	vector[0], vector[1] = 0.8, 0.6
	return vector
}

func insertChunk(t *testing.T, client interface{ Context() context.Context }, documentID int64, content string, vector []float32) {
	t.Helper()
	var literal strings.Builder
	literal.WriteByte('[')
	for i, value := range vector {
		if i > 0 {
			literal.WriteByte(',')
		}
		literal.WriteString(fmt.Sprint(value))
	}
	literal.WriteByte(']')
	if _, err := db.Exec(client.Context(), "INSERT INTO document_chunks (document_id, chunk_index, content, embedding, embedding_model, created_at, updated_at) VALUES (?, 0, ?, ?::vector(768), 'test', now(), now())", documentID, content, literal.String()); err != nil {
		t.Fatal(err)
	}
}
