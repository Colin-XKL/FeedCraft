package dao

import (
	"testing"
	"time"
)

func TestInboxItemArticleUpdatedAt(t *testing.T) {
	published := time.Unix(1_700_000_000, 0)
	created := time.Unix(1_700_000_100, 0)
	updated := time.Unix(1_700_000_200, 0)

	t.Run("prefers updated_at", func(t *testing.T) {
		item := &InboxItem{PublishedAt: published, CreatedAt: created, UpdatedAt: updated}
		if got := item.ArticleUpdatedAt(); !got.Equal(updated) {
			t.Fatalf("ArticleUpdatedAt() = %s, want %s", got, updated)
		}
	})

	t.Run("falls back to published_at", func(t *testing.T) {
		item := &InboxItem{PublishedAt: published, CreatedAt: created}
		if got := item.ArticleUpdatedAt(); !got.Equal(published) {
			t.Fatalf("ArticleUpdatedAt() = %s, want %s", got, published)
		}
	})

	t.Run("falls back to created_at", func(t *testing.T) {
		item := &InboxItem{CreatedAt: created}
		if got := item.ArticleUpdatedAt(); !got.Equal(created) {
			t.Fatalf("ArticleUpdatedAt() = %s, want %s", got, created)
		}
	})

	t.Run("nil item", func(t *testing.T) {
		var item *InboxItem
		if got := item.ArticleUpdatedAt(); !got.IsZero() {
			t.Fatalf("ArticleUpdatedAt() = %s, want zero", got)
		}
	})
}
