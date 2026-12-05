package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createDocumentsTable(ctx context.Context) error {
	return schema.Create(ctx, "documents", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.String("title")
		table.Text("content")
		table.String("status")
		table.Text("summary").Nullable()
		table.Text("provider").Nullable()
		table.Text("error").Nullable()
		table.Timestamps()

		table.Index("user_id")
	})
}
