package util

import (
	"strings"
	"sync"

	"github.com/PuerkitoBio/goquery"
	"github.com/microcosm-cc/bluemonday"
)

var (
	htmlPolicyOnce sync.Once
	htmlPolicy     *bluemonday.Policy
)

func articleHTMLPolicy() *bluemonday.Policy {
	htmlPolicyOnce.Do(func() {
		policy := bluemonday.NewPolicy()
		policy.AllowElements(
			"p",
			"h1", "h2", "h3", "h4", "h5", "h6",
			"ul", "ol", "li",
			"table", "thead", "tbody", "tr", "td", "th",
			"pre", "code", "blockquote",
			"strong", "em", "br", "hr", "span", "div",
			"a", "img",
		)
		policy.AllowAttrs("href").OnElements("a")
		policy.AllowAttrs("title").OnElements("a", "img")
		policy.AllowAttrs("src", "alt").OnElements("img")
		// http, https, mailto, and relative URLs only. Also adds rel="nofollow".
		policy.AllowStandardURLs()
		// These elements can carry executable markup that should not survive as text.
		policy.SkipElementsContent("svg", "math", "textarea", "template", "xmp")
		htmlPolicy = policy
	})
	return htmlPolicy
}

// SanitizeHTML keeps report formatting and removes active markup such as
// scripts, event handlers, and non-http(s) URLs.
func SanitizeHTML(raw string) string {
	if raw == "" {
		return ""
	}
	return articleHTMLPolicy().Sanitize(raw)
}

// HTMLVisibleText returns the readable text of an HTML fragment.
// Tags and collapsed whitespace are removed so a length limit counts characters a reader sees.
func HTMLVisibleText(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(trimmed))
	if err != nil {
		return trimmed
	}
	return strings.Join(strings.Fields(doc.Text()), " ")
}
