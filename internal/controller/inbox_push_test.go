package controller

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"FeedCraft/internal/dao"
	"FeedCraft/internal/util"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestPushInboxItemsRejectsXMLInvalidControlCharacters(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := inboxPushTestDatabase(t)
	require.NoError(t, db.AutoMigrate(&dao.Inbox{}, &dao.InboxItem{}))
	require.NoError(t, dao.CreateInbox(db, &dao.Inbox{
		ID:       "xml-validation-inbox",
		MaxItems: 10,
	}))

	body, err := json.Marshal([]InboxPushItem{{
		ID:      "invalid-control-character",
		Title:   "Invalid XML",
		Content: "前缀\u0005after",
	}})
	require.NoError(t, err)

	request := httptest.NewRequest(
		http.MethodPost,
		"/api/inbox/xml-validation-inbox/items",
		bytes.NewReader(body),
	)
	recorder := httptest.NewRecorder()
	router := gin.New()
	router.POST("/api/inbox/:inbox_id/items", PushInboxItems)
	router.ServeHTTP(recorder, request)

	assert.Equal(t, http.StatusBadRequest, recorder.Code)
	assert.Contains(t, recorder.Body.String(), "content")
	assert.Contains(t, recorder.Body.String(), "U+0005")
	assert.Contains(t, recorder.Body.String(), "character 3")
	assert.Contains(t, recorder.Body.String(), "UTF-8 byte offset 6")

	var count int64
	require.NoError(t, db.Model(&dao.InboxItem{}).Count(&count).Error)
	assert.Zero(t, count)
}

func TestRepushWithoutTimestampKeepsPublishTime(t *testing.T) {
	db := setupInboxPushTimeline(t, "timeline-inbox")
	const (
		oldPublished   int64 = 1_700_000_000
		freshPublished int64 = 1_700_001_000
	)

	pushInboxItems(t, "timeline-inbox", []InboxPushItem{{
		ID:        "old-report",
		Title:     "旧报告",
		Content:   "原文",
		Timestamp: float64(oldPublished),
	}})
	original := mustLoadInboxItem(t, db, "timeline-inbox", "old-report")

	time.Sleep(20 * time.Millisecond)
	pushInboxItems(t, "timeline-inbox", []InboxPushItem{{
		ID:        "fresh-report",
		Title:     "新报告",
		Content:   "刚发布",
		Timestamp: float64(freshPublished),
	}})
	beforeRepublish := time.Now().Add(-time.Second)
	pushInboxItems(t, "timeline-inbox", []InboxPushItem{{
		ID:      "old-report",
		Title:   "旧报告",
		Content: "修正错别字",
	}})
	afterRepublish := time.Now().Add(time.Second)

	updated := mustLoadInboxItem(t, db, "timeline-inbox", "old-report")
	assert.Equal(t, "修正错别字", updated.Content)
	assert.Equal(t, oldPublished, updated.PublishedAt.Unix())
	assert.True(t, updated.CreatedAt.Equal(original.CreatedAt), "created_at changed from %s to %s", original.CreatedAt, updated.CreatedAt)
	assert.False(t, updated.UpdatedAt.Before(beforeRepublish), "updated_at %s is before %s", updated.UpdatedAt, beforeRepublish)
	assert.False(t, updated.UpdatedAt.After(afterRepublish), "updated_at %s is after %s", updated.UpdatedAt, afterRepublish)

	items, err := dao.ListInboxItems(db, "timeline-inbox")
	require.NoError(t, err)
	require.Len(t, items, 2)
	assert.Equal(t, []string{"fresh-report", "old-report"}, []string{items[0].ItemID, items[1].ItemID})

	rss := inboxRSS(t, "timeline-inbox")
	freshIndex := strings.Index(rss, "<guid>fresh-report</guid>")
	oldIndex := strings.Index(rss, "<guid>old-report</guid>")
	require.GreaterOrEqual(t, freshIndex, 0)
	require.GreaterOrEqual(t, oldIndex, 0)
	assert.Less(t, freshIndex, oldIndex)
	oldSection := rss[oldIndex:]
	assert.Contains(t, oldSection, updated.PublishedAt.Format(time.RFC1123Z))
	assert.NotContains(t, oldSection, time.Unix(freshPublished, 0).Format(time.RFC1123Z))
}

func TestRepushWithTimestampReordersByPublishTime(t *testing.T) {
	db := setupInboxPushTimeline(t, "reorder-inbox")
	pushInboxItems(t, "reorder-inbox", []InboxPushItem{{
		ID:        "old-report",
		Title:     "旧报告",
		Timestamp: 1_700_000_000,
	}})
	original := mustLoadInboxItem(t, db, "reorder-inbox", "old-report")
	pushInboxItems(t, "reorder-inbox", []InboxPushItem{{
		ID:        "fresh-report",
		Title:     "新报告",
		Timestamp: 1_700_001_000,
	}})
	pushInboxItems(t, "reorder-inbox", []InboxPushItem{{
		ID:        "old-report",
		Title:     "旧报告已改发布时间",
		Timestamp: 1_700_003_000,
	}})

	updated := mustLoadInboxItem(t, db, "reorder-inbox", "old-report")
	assert.Equal(t, int64(1_700_003_000), updated.PublishedAt.Unix())
	assert.True(t, updated.CreatedAt.Equal(original.CreatedAt))

	items, err := dao.ListInboxItems(db, "reorder-inbox")
	require.NoError(t, err)
	require.Len(t, items, 2)
	assert.Equal(t, []string{"old-report", "fresh-report"}, []string{items[0].ItemID, items[1].ItemID})
}

func TestNewItemWithoutTimestampUsesCurrentTime(t *testing.T) {
	db := setupInboxPushTimeline(t, "new-item-inbox")
	before := time.Now().Add(-time.Second)
	pushInboxItems(t, "new-item-inbox", []InboxPushItem{{
		ID:      "fresh-item",
		Title:   "新文章",
		Content: "正文",
	}})
	after := time.Now().Add(time.Second)

	item := mustLoadInboxItem(t, db, "new-item-inbox", "fresh-item")
	assert.False(t, item.PublishedAt.Before(before), "published_at %s is before %s", item.PublishedAt, before)
	assert.False(t, item.PublishedAt.After(after), "published_at %s is after %s", item.PublishedAt, after)
	assert.False(t, item.CreatedAt.Before(before), "created_at %s is before %s", item.CreatedAt, before)
	assert.False(t, item.CreatedAt.After(after), "created_at %s is after %s", item.CreatedAt, after)
	assert.False(t, item.UpdatedAt.Before(before), "updated_at %s is before %s", item.UpdatedAt, before)
	assert.False(t, item.UpdatedAt.After(after), "updated_at %s is after %s", item.UpdatedAt, after)
}

func TestIdenticalRepushKeepsUpdatedAt(t *testing.T) {
	db := setupInboxPushTimeline(t, "retry-inbox")
	item := InboxPushItem{
		ID:        "same-report",
		Title:     "同一篇",
		Content:   "正文没有变化",
		Author:    "editor",
		Timestamp: 1_700_000_000,
	}
	pushInboxItems(t, "retry-inbox", []InboxPushItem{item})
	original := mustLoadInboxItem(t, db, "retry-inbox", "same-report")

	time.Sleep(20 * time.Millisecond)
	item.Timestamp = 0
	pushInboxItems(t, "retry-inbox", []InboxPushItem{item})

	again := mustLoadInboxItem(t, db, "retry-inbox", "same-report")
	assert.True(t, again.UpdatedAt.Equal(original.UpdatedAt), "updated_at changed from %s to %s", original.UpdatedAt, again.UpdatedAt)
	assert.True(t, again.CreatedAt.Equal(original.CreatedAt))
	assert.Equal(t, original.PublishedAt.Unix(), again.PublishedAt.Unix())
}

func TestLaterInsertWithOlderTimestampSortsBehindNewerPublication(t *testing.T) {
	db := setupInboxPushTimeline(t, "backdate-inbox")
	pushInboxItems(t, "backdate-inbox", []InboxPushItem{{
		ID:        "later-news",
		Title:     "较新的报道",
		Timestamp: 1_700_002_000,
	}})
	pushInboxItems(t, "backdate-inbox", []InboxPushItem{{
		ID:        "earlier-news",
		Title:     "补推的旧报道",
		Timestamp: 1_700_000_000,
	}})

	items, err := dao.ListInboxItems(db, "backdate-inbox")
	require.NoError(t, err)
	require.Len(t, items, 2)
	assert.Equal(t, []string{"later-news", "earlier-news"}, []string{items[0].ItemID, items[1].ItemID})
}

func setupInboxPushTimeline(t *testing.T, inboxID string) *gorm.DB {
	t.Helper()
	gin.SetMode(gin.TestMode)
	db := inboxPushTestDatabase(t)
	require.NoError(t, db.AutoMigrate(&dao.Inbox{}, &dao.InboxItem{}))
	require.NoError(t, dao.CreateInbox(db, &dao.Inbox{
		ID:       inboxID,
		Title:    "Timeline",
		MaxItems: 10,
	}))
	return db
}

func pushInboxItems(t *testing.T, inboxID string, items []InboxPushItem) {
	t.Helper()
	body, err := json.Marshal(items)
	require.NoError(t, err)
	request := httptest.NewRequest(http.MethodPost, "/api/inbox/"+inboxID+"/items", bytes.NewReader(body))
	recorder := httptest.NewRecorder()
	router := gin.New()
	router.POST("/api/inbox/:inbox_id/items", PushInboxItems)
	router.ServeHTTP(recorder, request)
	require.Equal(t, http.StatusCreated, recorder.Code, recorder.Body.String())
}

func mustLoadInboxItem(t *testing.T, db *gorm.DB, inboxID, itemID string) dao.InboxItem {
	t.Helper()
	item, err := dao.GetInboxItemByItemID(db, inboxID, itemID)
	require.NoError(t, err)
	require.NotNil(t, item)
	return *item
}

func inboxRSS(t *testing.T, inboxID string) string {
	t.Helper()
	request := httptest.NewRequest(http.MethodGet, "/inbox/"+inboxID+"/rss", nil)
	recorder := httptest.NewRecorder()
	router := gin.New()
	router.GET("/inbox/:inbox_id/rss", PublicInboxRSSFeed)
	router.ServeHTTP(recorder, request)
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	return recorder.Body.String()
}

func inboxPushTestDatabase(t *testing.T) *gorm.DB {
	t.Helper()

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	util.SetDatabaseForTest(db)
	return db
}
