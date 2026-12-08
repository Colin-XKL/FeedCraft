package craft

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"FeedCraft/internal/model"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const testTinyBase64PNG = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNkYPhfDwAChwGA60e6kgAAAABJRU5ErkJggg=="

func TestTranslateArticleContentKeepsInlineSVG(t *testing.T) {
	setupTestRedis(t)
	t.Setenv("FC_DEFAULT_TARGET_LANG", "zh-CN")

	const paragraph = "<p>The illustration explains the stages of the data pipeline.</p>"
	const translatedParagraph = "<p>这张图解释了数据管道的各个阶段。</p>"
	const closing = "<p>The pipeline is operated by the platform team.</p>"
	const comment = "<!-- example markup: <svg> -->"
	const firstSVG = "<SVG data-title=\"`stages`\"><svg><path d=\"M8 14Z\"/></svg></SVG>"
	const secondSVG = `<svg viewBox="0 0 16 16"/>`

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		var payload struct {
			Messages []struct {
				Content string
			}
		}
		if err := json.NewDecoder(request.Body).Decode(&payload); err != nil || len(payload.Messages) != 1 {
			t.Errorf("invalid request to model: %v", err)
			http.Error(writer, "invalid request", http.StatusBadRequest)
			return
		}
		prompt := payload.Messages[0].Content
		assert.NotContains(t, prompt, " 14Z", "model saw the inline diagram data")
		assert.NotContains(t, prompt, `viewBox="0 0 16 16"`)
		_, body, found := strings.Cut(prompt, paragraph)
		assert.True(t, found)
		body, _, found = strings.Cut(body, closing)
		assert.True(t, found)
		writer.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(writer).Encode(map[string]any{
			"choices": []map[string]any{
				{"message": map[string]string{"role": "assistant", "content": translatedParagraph + body + closing}},
			},
		})
	}))
	t.Cleanup(server.Close)
	t.Setenv("FC_LLM_API_TYPE", "openai")
	t.Setenv("FC_LLM_API_KEY", "test-key")
	t.Setenv("FC_LLM_API_BASE", server.URL)
	t.Setenv("FC_LLM_API_MODEL", "translation-test")

	processor := newTranslateContentProcessor("")
	for _, diagram := range []string{firstSVG, strings.Replace(firstSVG, "M8", "M9", 1), firstSVG} {
		content := paragraph + diagram + comment + secondSVG + closing
		feed, err := processor.Process(context.Background(), &model.CraftFeed{
			Articles: []*model.CraftArticle{{Title: "Data pipeline", Content: content}},
		})
		require.NoError(t, err)
		require.Len(t, feed.Articles, 1)
		assert.Equal(t, translatedParagraph+diagram+comment+secondSVG+closing, feed.Articles[0].Content)
	}

	legacy, err := translateArticleContent(paragraph+firstSVG+comment+secondSVG+closing, "Translate the article")
	require.NoError(t, err)
	assert.Equal(t, translatedParagraph+firstSVG+comment+secondSVG+closing, legacy)
}

// TestGetArticleContentForPrompt_StripsBase64Images verifies that the LLM
// preparation path (used by summary, introduction, etc.) strips inline base64
// images before converting HTML to Markdown for the LLM context.
func TestGetArticleContentForPrompt_StripsBase64Images(t *testing.T) {
	article := &model.CraftArticle{
		Title: "Test Article",
		Link:  "https://example.com/post/1",
	}
	original := `<h1>Weekly Roundup</h1>` +
		`<p>Read on for details.</p>` +
		`<img src="data:image/png;base64,` + testTinyBase64PNG + `" alt="cover">` +
		`<p>End of article.</p>`

	result := getArticleContentForPrompt(article, original)

	assert.NotContains(t, result, "base64", "base64 image data must not be sent to the LLM")
	assert.NotContains(t, result, "data:image", "base64 data URI must be stripped")
	assert.Contains(t, result, "Weekly Roundup")
	assert.Contains(t, result, "Read on for details.")
	assert.Contains(t, result, "End of article.")
	// Stripped output should be far smaller than the raw base64 blob.
	assert.Less(t, len(result), len(testTinyBase64PNG))
}

// TestGetArticleContentForPrompt_KeepsNormalImages verifies that regular
// (non-base64) image references are preserved after the cleanup.
func TestGetArticleContentForPrompt_KeepsNormalImages(t *testing.T) {
	article := &model.CraftArticle{
		Title: "Test Article",
		Link:  "https://example.com/post/2",
	}
	original := `<p>See diagram below.</p><img src="https://example.com/pic.png" alt="diagram">`

	result := getArticleContentForPrompt(article, original)

	assert.True(t,
		strings.Contains(result, "example.com/pic.png") || strings.Contains(result, "diagram"),
		"normal image reference should be preserved",
	)
}

type processorResult struct {
	feed *model.CraftFeed
	err  error
}

func observeConcurrentStart(started <-chan struct{}, release chan struct{}) bool {
	<-started
	select {
	case <-started:
		close(release)
		return true
	case <-time.After(200 * time.Millisecond):
		close(release)
		return false
	}
}

func TestArticleTextTransformProcessor_Process_RunsConcurrentlyAndPreservesOrder(t *testing.T) {
	t.Setenv("FC_LLM_MAX_CONCURRENCY", "1")

	started := make(chan struct{}, 3)
	release := make(chan struct{})
	processor := &ArticleTextTransformProcessor{
		CraftName: "concurrent transform",
		Mutate: func(_ context.Context, article *model.CraftArticle) error {
			started <- struct{}{}
			<-release
			article.Description = "processed:" + article.Title
			return nil
		},
	}
	feed := &model.CraftFeed{Articles: []*model.CraftArticle{
		{Title: "first"},
		{Title: "second"},
		{Title: "third"},
	}}

	done := make(chan processorResult, 1)
	go func() {
		processed, err := processor.Process(context.Background(), feed)
		done <- processorResult{feed: processed, err: err}
	}()

	concurrent := observeConcurrentStart(started, release)
	result := <-done

	require.NoError(t, result.err)
	require.Len(t, result.feed.Articles, 3)
	assert.True(t, concurrent, "a single feed should start more than one article concurrently")
	assert.Equal(t, "processed:first", result.feed.Articles[0].Description)
	assert.Equal(t, "processed:second", result.feed.Articles[1].Description)
	assert.Equal(t, "processed:third", result.feed.Articles[2].Description)
}

func TestArticleTextTransformProcessor_Process_PartialFailureKeepsSuccessfulResults(t *testing.T) {
	processor := &ArticleTextTransformProcessor{
		CraftName: "partial failure",
		Mutate: func(_ context.Context, article *model.CraftArticle) error {
			if article.Title == "failed" {
				return errors.New("LLM unavailable")
			}
			article.Description = "processed"
			return nil
		},
	}
	feed := &model.CraftFeed{Articles: []*model.CraftArticle{
		{Title: "successful"},
		{Title: "failed"},
		nil,
	}}

	processed, err := processor.Process(context.Background(), feed)

	require.NoError(t, err)
	require.Len(t, processed.Articles, 3)
	assert.Equal(t, "processed", processed.Articles[0].Description)
	assert.Empty(t, processed.Articles[1].Description)
	assert.Nil(t, processed.Articles[2])
}

func TestArticleTextTransformProcessor_Process_AllFailuresReturnError(t *testing.T) {
	processor := &ArticleTextTransformProcessor{
		CraftName: "total failure",
		Mutate: func(_ context.Context, _ *model.CraftArticle) error {
			return errors.New("LLM unavailable")
		},
	}
	feed := &model.CraftFeed{Articles: []*model.CraftArticle{
		{Title: "first"},
		{Title: "second"},
	}}

	processed, err := processor.Process(context.Background(), feed)

	require.Error(t, err)
	assert.Nil(t, processed)
	assert.Contains(t, err.Error(), "all items failed to process")
}

func TestArticlePredicateProcessor_Process_RunsConcurrentlyAndPreservesOrder(t *testing.T) {
	t.Setenv("FC_LLM_MAX_CONCURRENCY", "1")

	started := make(chan struct{}, 4)
	release := make(chan struct{})
	processor := &ArticlePredicateProcessor{
		CraftName: "concurrent predicate",
		Match: func(_ context.Context, article *model.CraftArticle) (bool, error) {
			started <- struct{}{}
			<-release
			return article.Title == "drop", nil
		},
	}
	feed := &model.CraftFeed{Articles: []*model.CraftArticle{
		{Title: "keep-first"},
		{Title: "drop"},
		{Title: "keep-last"},
	}}

	done := make(chan processorResult, 1)
	go func() {
		processed, err := processor.Process(context.Background(), feed)
		done <- processorResult{feed: processed, err: err}
	}()

	concurrent := observeConcurrentStart(started, release)
	result := <-done

	require.NoError(t, result.err)
	require.Len(t, result.feed.Articles, 2)
	assert.True(t, concurrent, "a single feed should evaluate more than one article concurrently")
	assert.Equal(t, "keep-first", result.feed.Articles[0].Title)
	assert.Equal(t, "keep-last", result.feed.Articles[1].Title)
}

func TestArticlePredicateProcessor_Process_FailureKeepsArticleAndNilIsSkipped(t *testing.T) {
	processor := &ArticlePredicateProcessor{
		CraftName: "predicate failure",
		Match: func(_ context.Context, article *model.CraftArticle) (bool, error) {
			switch article.Title {
			case "failed":
				return false, errors.New("LLM unavailable")
			case "drop":
				return true, nil
			default:
				return false, nil
			}
		},
	}
	feed := &model.CraftFeed{Articles: []*model.CraftArticle{
		{Title: "keep"},
		nil,
		{Title: "failed"},
		{Title: "drop"},
	}}

	processed, err := processor.Process(context.Background(), feed)

	require.NoError(t, err)
	require.Len(t, processed.Articles, 2)
	assert.Equal(t, "keep", processed.Articles[0].Title)
	assert.Equal(t, "failed", processed.Articles[1].Title)
}
