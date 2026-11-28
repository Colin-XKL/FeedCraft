package controller

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"FeedCraft/internal/dao"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const inboxActiveMarkup = `<p>季度报告正文</p>` +
	`<a href="https://example.com/report" title="报告">查看报告</a>` +
	`<img src="https://example.com/chart.png" alt="趋势" title="趋势图">` +
	`<h2>结论</h2><ul><li>保留条目</li></ul>` +
	`<table><thead><tr><th>指标</th></tr></thead><tbody><tr><td>100</td></tr></tbody></table>` +
	`<pre><code>ok</code></pre><blockquote>引用</blockquote>` +
	`<strong>强调</strong><em>斜体</em><span>行内</span><div>块</div><hr><br>` +
	`<script>alert(1)</script>` +
	`<img src="https://example.com/pixel.png" onerror="alert(1)">` +
	`<a href="javascript:alert(1)">危险链接</a>` +
	`<iframe src="https://evil.example/frame"></iframe>` +
	`<style>body{background:url("javascript:alert(1)")}</style>`

func TestPublicInboxContentAndRSSStripActiveMarkup(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := inboxPushTestDatabase(t)
	require.NoError(t, db.AutoMigrate(&dao.Inbox{}, &dao.InboxItem{}))

	isPublic := true
	require.NoError(t, dao.CreateInbox(db, &dao.Inbox{
		ID:       "public-inbox",
		Title:    "公开收件箱",
		MaxItems: 10,
		IsPublic: &isPublic,
	}))
	require.NoError(t, db.Create(&dao.InboxItem{
		InboxID: "public-inbox",
		ItemID:  "report-1",
		Title:   "季度报告",
		Content: inboxActiveMarkup,
		Summary: `<script>alert(1)</script><p>摘要可见</p>`,
	}).Error)

	router := gin.New()
	router.GET("/inbox/:inbox_id/items/:article_id/content", PublicInboxItemContent)
	router.GET("/inbox/:inbox_id/rss", PublicInboxRSSFeed)

	contentRequest := httptest.NewRequest(
		http.MethodGet,
		"/inbox/public-inbox/items/report-1/content",
		nil,
	)
	contentRecorder := httptest.NewRecorder()
	router.ServeHTTP(contentRecorder, contentRequest)

	require.Equal(t, http.StatusOK, contentRecorder.Code)
	assert.Contains(t, contentRecorder.Header().Get("Content-Type"), "text/html")
	assert.Contains(t, contentRecorder.Header().Get("Content-Security-Policy"), "default-src 'none'")
	assert.Equal(t, "nosniff", contentRecorder.Header().Get("X-Content-Type-Options"))
	contentBody := contentRecorder.Body.String()
	assertInboxHTMLSafe(t, contentBody)
	assert.Contains(t, contentBody, "季度报告正文")
	assert.Contains(t, contentBody, "https://example.com/report")
	assert.Contains(t, contentBody, "https://example.com/chart.png")
	assert.Contains(t, contentBody, "<h2>结论</h2>")
	assert.Contains(t, contentBody, "<li>保留条目</li>")
	assert.Contains(t, contentBody, "<td>100</td>")
	assert.Contains(t, contentBody, "<code>ok</code>")
	assert.Contains(t, contentBody, "引用")
	assert.Contains(t, contentBody, "强调")

	rssRequest := httptest.NewRequest(http.MethodGet, "/inbox/public-inbox/rss", nil)
	rssRecorder := httptest.NewRecorder()
	router.ServeHTTP(rssRecorder, rssRequest)

	require.Equal(t, http.StatusOK, rssRecorder.Code)
	rssBody := rssRecorder.Body.String()
	assertInboxHTMLSafe(t, rssBody)
	assert.Contains(t, rssBody, "季度报告正文")
	assert.Contains(t, rssBody, "摘要可见")
	assert.NotContains(t, rssBody, "alert(1)")
}

func TestPushInboxItemsPersistsSanitizedHTML(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := inboxPushTestDatabase(t)
	require.NoError(t, db.AutoMigrate(&dao.Inbox{}, &dao.InboxItem{}))
	require.NoError(t, dao.CreateInbox(db, &dao.Inbox{
		ID:       "push-inbox",
		MaxItems: 10,
	}))

	body, err := json.Marshal([]InboxPushItem{
		{
			ID:      "pushed-1",
			Title:   "推送报告",
			Content: inboxActiveMarkup,
			Summary: `<img src=x onerror=alert(1)><p>自定义摘要</p>`,
		},
		{
			ID:      "pushed-nosummary",
			Title:   "无摘要",
			Content: `<script>alert(1)</script><p>正文开头</p>`,
		},
		{
			ID:    "pushed-long-summary",
			Title: "长摘要",
			Content: `<p>` + strings.Repeat("甲", 50) + `</p>` +
				`<a href="https://example.com/reports/quarterly-very-long-path">` + strings.Repeat("乙", 180) + `</a>`,
		},
		{
			ID:      "pushed-literal-markup",
			Title:   "字面量标记",
			Content: `<pre>&lt;script&gt;example&lt;/script&gt;</pre>`,
		},
	})
	require.NoError(t, err)

	request := httptest.NewRequest(
		http.MethodPost,
		"/api/inbox/push-inbox/items",
		bytes.NewReader(body),
	)
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	router := gin.New()
	router.POST("/api/inbox/:inbox_id/items", PushInboxItems)
	router.ServeHTTP(recorder, request)

	require.Equal(t, http.StatusCreated, recorder.Code)

	var stored dao.InboxItem
	require.NoError(t, db.Where("inbox_id = ? AND item_id = ?", "push-inbox", "pushed-1").First(&stored).Error)
	assertInboxHTMLSafe(t, stored.Content)
	assertInboxHTMLSafe(t, stored.Summary)
	assert.Contains(t, stored.Content, "季度报告正文")
	assert.Contains(t, stored.Content, "https://example.com/report")
	assert.Contains(t, stored.Summary, "自定义摘要")
	assert.NotContains(t, stored.Content, "alert(1)")
	assert.NotContains(t, stored.Summary, "alert(1)")

	var derived dao.InboxItem
	require.NoError(t, db.Where("inbox_id = ? AND item_id = ?", "push-inbox", "pushed-nosummary").First(&derived).Error)
	assertInboxHTMLSafe(t, derived.Content)
	assertInboxHTMLSafe(t, derived.Summary)
	assert.Contains(t, derived.Summary, "正文开头")
	assert.NotContains(t, derived.Summary, "alert(1)")

	var longSummary dao.InboxItem
	require.NoError(t, db.Where("inbox_id = ? AND item_id = ?", "push-inbox", "pushed-long-summary").First(&longSummary).Error)
	assert.Len(t, []rune(longSummary.Summary), 200)
	assert.Contains(t, longSummary.Summary, "乙")
	assert.NotContains(t, longSummary.Summary, "<a")
	assert.NotContains(t, longSummary.Summary, "nofollow")

	literal, err := dao.GetInboxItemByItemID(db, "push-inbox", "pushed-literal-markup")
	require.NoError(t, err)
	assert.Contains(t, literal.Summary, "example")
	assert.NotContains(t, strings.ToLower(literal.Summary), "<script")
}

func assertInboxHTMLSafe(t *testing.T, body string) {
	t.Helper()
	lower := strings.ToLower(body)
	assert.NotContains(t, lower, "<script")
	assert.NotContains(t, lower, "onerror")
	assert.NotContains(t, lower, "javascript:")
	assert.NotContains(t, lower, "<iframe")
	assert.NotContains(t, lower, "<style")
}
