package util

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSanitizeHTMLKeepsFormatting(t *testing.T) {
	input := `<h4>标题</h4><p>正文 <strong>重点</strong></p>` +
		`<a href="https://example.com/a" title="链接">打开</a>` +
		`<img src="https://example.com/a.png" alt="图" title="图注">`
	output := SanitizeHTML(input)

	assert.Contains(t, output, "<h4>标题</h4>")
	assert.Contains(t, output, "<strong>重点</strong>")
	assert.Contains(t, output, `href="https://example.com/a"`)
	assert.Contains(t, output, `src="https://example.com/a.png"`)
	assert.Contains(t, output, `rel="nofollow"`)
}

func TestSanitizeHTMLRemovesActiveMarkup(t *testing.T) {
	cases := []string{
		`<script>alert(1)</script><p>ok</p>`,
		`<img src="https://example.com/a.png" onerror="alert(1)">`,
		`<img src="javascript:alert(1)" alt="x">`,
		`<a href=" JaVaScRiPt:alert(1)">x</a>`,
		`<a href="data:text/html,hello">x</a>`,
		`<iframe src="https://evil.example"></iframe><p>ok</p>`,
		`<style>body{background:url("javascript:alert(1)")}</style>`,
		`<svg onload="alert(1)"><script>alert(1)</script></svg><p>ok</p>`,
		`<div onclick="alert(1)">ok</div>`,
		`<math href="javascript:alert(1)">x</math>`,
	}
	for _, input := range cases {
		output := SanitizeHTML(input)
		lower := strings.ToLower(output)
		assert.NotContains(t, lower, "<script", input)
		assert.NotContains(t, lower, "onerror", input)
		assert.NotContains(t, lower, "onload", input)
		assert.NotContains(t, lower, "onclick", input)
		assert.NotContains(t, lower, "javascript:", input)
		assert.NotContains(t, lower, "data:text/html", input)
		assert.NotContains(t, lower, "<iframe", input)
		assert.NotContains(t, lower, "<style", input)
		assert.NotContains(t, lower, "<svg", input)
		assert.NotContains(t, lower, "alert(1)", input)
	}
}

func TestSanitizeHTMLPreservesMarkdownReport(t *testing.T) {
	rendered := MarkdownToHTML("# 标题\n\n正文 [链接](https://example.com/a)\n\n- 一项\n\n| 指标 | 值 |\n| --- | --- |\n| 延迟 | 10 |\n")
	output := SanitizeHTML(rendered)

	assert.Contains(t, output, "标题")
	assert.Contains(t, output, "正文")
	assert.Contains(t, output, "https://example.com/a")
	assert.Contains(t, output, "一项")
	assert.Contains(t, output, "延迟")
	assert.NotContains(t, strings.ToLower(output), "<script")
}

func TestHTMLVisibleTextIgnoresMarkup(t *testing.T) {
	input := `<p>甲甲</p><a href="https://example.com/a" rel="nofollow">乙乙</a>`
	assert.Equal(t, "甲甲乙乙", HTMLVisibleText(input))
	assert.Equal(t, "", HTMLVisibleText("  "))
}

func TestSanitizeHTMLIsIdempotent(t *testing.T) {
	input := `<p>正文</p><a href="https://example.com/a">打开</a>`
	once := SanitizeHTML(input)
	twice := SanitizeHTML(once)
	assert.Equal(t, once, twice)
	assert.Equal(t, "", SanitizeHTML(""))
}
