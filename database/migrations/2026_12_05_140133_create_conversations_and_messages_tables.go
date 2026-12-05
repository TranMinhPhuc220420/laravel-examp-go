package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createConversationsAndMessagesTables(ctx context.Context) error {
	if err := schema.Create(ctx, "conversations", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.String("title")
		table.Timestamps()

		table.Index("user_id", "updated_at")
	}); err != nil {
		return err
	}

	return schema.Create(ctx, "messages", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("conversation_id").Constrained().CascadeOnDelete()
		table.String("role")
		table.Text("content")
		table.JSONB("sources").Default("[]")
		table.String("provider").Nullable()
		table.Timestamps()

		table.Index("conversation_id", "id")
	})
}
