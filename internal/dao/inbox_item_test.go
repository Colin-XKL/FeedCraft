package dao

import (
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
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

func TestLegacyNullUpdatedAtStillLoads(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.Exec(`
		CREATE TABLE inbox_items (
			id integer PRIMARY KEY,
			inbox_id text NOT NULL,
			item_id text NOT NULL,
			title text NOT NULL,
			url text,
			content text,
			summary text,
			author text,
			published_at datetime,
			created_at datetime
		)
	`).Error)
	published := time.Unix(1_700_000_000, 0).UTC()
	require.NoError(t, db.Exec(
		`INSERT INTO inbox_items (inbox_id, item_id, title, published_at, created_at) VALUES (?, ?, ?, ?, ?)`,
		"legacy", "item-1", "旧文章", published, published,
	).Error)

	require.NoError(t, db.AutoMigrate(&InboxItem{}))

	items, err := ListInboxItems(db, "legacy")
	require.NoError(t, err)
	require.Len(t, items, 1)
	require.True(t, items[0].UpdatedAt.IsZero())
	require.True(t, items[0].ArticleUpdatedAt().Equal(items[0].PublishedAt))
}
