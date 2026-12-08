package adapter

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"golang.org/x/net/html"
)

type inlineSVGPlaceholders struct {
	prefix string
	markup []string
}

func (diagrams inlineSVGPlaceholders) marker(number int) string {
	return diagrams.prefix + strconv.Itoa(number) + "]]"
}

func protectInlineSVG(content, prompt string) (string, inlineSVGPlaceholders) {
	diagrams := inlineSVGPlaceholders{prefix: "[[FEEDCRAFT_INLINE_SVG_"}
	for strings.Contains(content, diagrams.prefix) || strings.Contains(prompt, diagrams.prefix) {
		diagrams.prefix += "_"
	}
	var marked strings.Builder
	var offset, diagramStart, previousEnd, depth int
	tokenizer := html.NewTokenizer(strings.NewReader(content))
	for token := tokenizer.Next(); token != html.ErrorToken; token = tokenizer.Next() {
		tokenStart := offset
		offset += len(tokenizer.Raw())
		switch token {
		case html.StartTagToken, html.EndTagToken, html.SelfClosingTagToken:
			name, _ := tokenizer.TagName()
			if string(name) != "svg" {
				if depth > 0 && (token == html.SelfClosingTagToken || string(name) == "title") {
					tokenizer.NextIsNotRawText()
				}
				continue
			}
		default:
			continue
		}

		switch token {
		case html.StartTagToken:
			if depth == 0 {
				diagramStart = tokenStart
				tokenizer.AllowCDATA(true)
			}
			depth++
			continue
		case html.EndTagToken:
			if depth == 0 {
				continue
			}
			depth--
			if depth > 0 {
				continue
			}
			tokenizer.AllowCDATA(false)
		case html.SelfClosingTagToken:
			if depth > 0 {
				continue
			}
			diagramStart = tokenStart
		}

		diagrams.markup = append(diagrams.markup, content[diagramStart:offset])
		marked.WriteString(content[previousEnd:diagramStart])
		marked.WriteString(diagrams.marker(len(diagrams.markup)))
		previousEnd = offset
	}
	if len(diagrams.markup) == 0 {
		return content, diagrams
	}
	marked.WriteString(content[previousEnd:])
	return marked.String(), diagrams
}

func (diagrams inlineSVGPlaceholders) restore(translation string) (string, error) {
	var restored strings.Builder
	remaining := translation
	for index, diagram := range diagrams.markup {
		marker := diagrams.marker(index + 1)
		start := strings.Index(remaining, diagrams.prefix)
		if start < 0 || !strings.HasPrefix(remaining[start:], marker) {
			return "", fmt.Errorf("LLM response did not preserve inline SVG placeholder %s in order", marker)
		}
		restored.WriteString(remaining[:start])
		restored.WriteString(diagram)
		remaining = remaining[start+len(marker):]
	}
	if strings.Contains(remaining, diagrams.prefix) {
		return "", errors.New("LLM response contained extra inline SVG placeholders")
	}
	restored.WriteString(remaining)
	return restored.String(), nil
}
