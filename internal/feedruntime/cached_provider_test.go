package feedruntime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"
	"time"

	"FeedCraft/internal/model"
	"FeedCraft/internal/util"

	"github.com/alicebob/miniredis/v2"
	"github.com/stretchr/testify/require"
)

type failingFeedProvider struct{}

func (failingFeedProvider) Fetch(context.Context) (*model.CraftFeed, error) {
	return nil, errors.New("live fetch failed")
}

func TestCachedInboxSnapshotDropsActiveMarkup(t *testing.T) {
	startFeedRuntimeRedis(t)
	uri := "feedcraft://inbox/alerts"
	seedCachedFeed(t, uri, &model.CraftFeed{
		Articles: []*model.CraftArticle{{
			Title:       "报告",
			Content:     `<p>正文</p><script>alert(1)</script>`,
			Description: `<img src=x onerror=alert(1)>`,
		}},
	})

	got, err := (&CachedFeedProvider{URI: uri, Inner: failingFeedProvider{}}).Fetch(context.Background())
	require.NoError(t, err)
	require.Len(t, got.Articles, 1)
	require.Contains(t, got.Articles[0].Content, "正文")
	require.NotContains(t, got.Articles[0].Content, "<script")
	require.NotContains(t, got.Articles[0].Content, "alert(1)")
	require.NotContains(t, got.Articles[0].Description, "onerror")
}

func TestCachedExternalSnapshotKeepsPublisherHTML(t *testing.T) {
	startFeedRuntimeRedis(t)
	uri := "https://example.com/feed.xml"
	raw := `<p>story</p><script>alert(1)</script>`
	seedCachedFeed(t, uri, &model.CraftFeed{
		Articles: []*model.CraftArticle{{Content: raw}},
	})

	got, err := (&CachedFeedProvider{URI: uri, Inner: failingFeedProvider{}}).Fetch(context.Background())
	require.NoError(t, err)
	require.Len(t, got.Articles, 1)
	require.Equal(t, raw, got.Articles[0].Content)
}

func startFeedRuntimeRedis(t *testing.T) {
	t.Helper()
	server, err := miniredis.Run()
	require.NoError(t, err)
	t.Setenv("FC_REDIS_URI", fmt.Sprintf("redis://%s", server.Addr()))
	t.Cleanup(server.Close)
}

func seedCachedFeed(t *testing.T, uri string, feed *model.CraftFeed) {
	t.Helper()
	data, err := json.Marshal(feed)
	require.NoError(t, err)
	require.NoError(t, util.TryCacheSetString(subFeedResultKey(uri), string(data), time.Hour))
}
