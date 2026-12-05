package commands

import (
	"context"
	"fmt"

	"go.laravel.com/console"
	"go.laravel.com/db"
	"go.laravel.com/workflow"

	"app/models"
	"app/workflows"
)

type IndexDocuments struct{}

func (*IndexDocuments) Name() string        { return "documents:index" }
func (*IndexDocuments) Description() string { return "Index completed documents for semantic search" }

func (cmd *IndexDocuments) Run(ctx context.Context, c *console.Console) error {
	const pageSize = 100
	var lastID int64
	started := 0
	for {
		documents, err := db.Select[models.Document](ctx, `
			SELECT d.* FROM documents d
			WHERE d.status = ? AND d.id > ?
			AND NOT EXISTS (SELECT 1 FROM document_chunks dc WHERE dc.document_id = d.id)
			ORDER BY d.id LIMIT ?`, models.StatusDone, lastID, pageSize)
		if err != nil {
			return err
		}
		if len(documents) == 0 {
			break
		}
		for _, document := range documents {
			lastID = document.ID
			result, err := workflow.PurgeWhenFinished().StartOnce(ctx, fmt.Sprintf("documents.rag.index.%d", document.ID), workflows.ProcessDocument{DocumentID: document.ID})
			if err != nil {
				return err
			}
			// StartOnce returns the unfinished run that already holds the key
			// instead of starting another one; do not count that as started.
			if result.Outcome == workflow.StartedNew {
				started++
			}
		}
		if len(documents) < pageSize {
			break
		}
	}
	c.Successf("Started indexing for %d document(s).", started)

	return nil
}
