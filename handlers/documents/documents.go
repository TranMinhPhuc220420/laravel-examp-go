package documents

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"go.laravel.com/db"
	"go.laravel.com/event"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
	"go.laravel.com/workflow"

	"app/events"
	"app/models"
	"app/services"
	"app/workflows"
)

type StoreDocument struct {
	File *web.Upload `json:"file"`
}

func (f *StoreDocument) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.File, rule.Required, rule.Extensions("txt", "md"), rule.Max(4096)),
	)
}

func Index(r *web.Request) *web.Response {
	user := models.CurrentUser(r)

	documents, err := models.BoardDocuments(r, user.ID)
	if err != nil {
		return web.Fail(err)
	}

	// A live prop is reloaded by the browser when the event reaches its channel.
	// Only UserID matters here: it picks the channel to listen on.
	return inertia.Render("Board", inertia.Props{
		"documents":     inertia.Live(documents, events.DocumentStatusChanged{UserID: user.ID}),
		"maxInputChars": services.From(r).MaxInputChars,
	})
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[StoreDocument]()
	if err != nil {
		return web.Fail(err)
	}

	file, err := form.File.Open()
	if err != nil {
		return web.Fail(err)
	}
	defer file.Close()

	raw, err := io.ReadAll(file)
	if err != nil {
		return web.Fail(err)
	}

	// Strip a single leading UTF-8 BOM (0xEF 0xBB 0xBF) before storing.
	raw = bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf"))

	if !utf8.Valid(raw) {
		return web.Invalid("file", "The file must be valid UTF-8 text.")
	}
	if bytes.IndexByte(raw, 0) >= 0 {
		return web.Invalid("file", "The file must not contain NUL bytes.")
	}

	content := string(raw)
	if strings.TrimSpace(content) == "" {
		return web.Invalid("file", "The file must not be empty.")
	}

	maxChars := services.From(r).MaxInputChars
	// Count Unicode characters (runes), not UTF-8 bytes, so multi-byte text is measured fairly.
	if utf8.RuneCountInString(content) > maxChars {
		return web.Invalid("file", fmt.Sprintf("The file must not exceed %d characters.", maxChars))
	}

	doc := models.Document{
		UserID:  models.CurrentUser(r).ID,
		Title:   titleFromFilename(form.File.Name),
		Content: content,
		Status:  models.StatusUploaded,
	}
	err = db.Transaction(r, func(ctx context.Context) error {
		if err := model.Create(ctx, &doc); err != nil {
			return err
		}
		// Also held until commit, and registered before the run so that
		// "uploaded" is broadcast ahead of the workflow's statuses.
		if err := event.Dispatch(ctx, events.DocumentStatusChanged{
			DocumentID: doc.ID,
			UserID:     doc.UserID,
			Status:     doc.Status,
		}); err != nil {
			return err
		}
		// Inside a transaction, the run is queued only after commit so the worker
		// never looks for an uncommitted row and a rolled-back insert starts nothing.
		_, err := workflow.PurgeWhenFinished().Start(ctx, workflows.ProcessDocument{DocumentID: doc.ID})
		return err
	})
	if err != nil {
		return web.Fail(err)
	}

	return web.RedirectRoute("dashboard")
}

func Show(r *web.Request) *web.Response {
	id, err := r.PathInt("document")
	if err != nil {
		return web.Fail(err)
	}

	user := models.CurrentUser(r)
	doc, err := model.Query[models.Document]().
		WhereEq("id", id).
		WhereEq("user_id", user.ID).
		First(r)
	if db.IsNotFound(err) {
		return web.Abort(http.StatusNotFound)
	}
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Documents/Show", inertia.Props{
		"document":       inertia.Live(doc, events.DocumentStatusChanged{UserID: user.ID}),
		"summaryPartial": workflows.SummaryIsPartial(doc.Content, services.From(r).ChunkChars),
	})
}

func titleFromFilename(name string) string {
	base := filepath.Base(name)
	title := strings.TrimSuffix(base, filepath.Ext(base))
	if strings.TrimSpace(title) == "" {
		return "Untitled"
	}

	runes := []rune(title)
	if len(runes) > 255 {
		return string(runes[:255])
	}

	return title
}
