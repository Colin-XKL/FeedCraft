package dao

import (
	"strings"
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestListInboxItemsSanitizesStoredHTML(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&Inbox{}, &InboxItem{}))
	require.NoError(t, db.Create(&InboxItem{
		InboxID: "stored",
		ItemID:  "item-1",
		Title:   "已入库",
		Content: `<p>可见正文</p><script>alert(1)</script>`,
		Summary: `<img src=x onerror=alert(1)>`,
	}).Error)

	items, err := ListInboxItems(db, "stored")
	require.NoError(t, err)
	require.Len(t, items, 1)
	require.Contains(t, items[0].Content, "可见正文")
	require.NotContains(t, strings.ToLower(items[0].Content), "<script")
	require.NotContains(t, strings.ToLower(items[0].Summary), "onerror")
	require.NotContains(t, items[0].Content, "alert(1)")

	var stored InboxItem
	require.NoError(t, db.Where("item_id = ?", "item-1").First(&stored).Error)
	require.Contains(t, stored.Content, "<script")
}
