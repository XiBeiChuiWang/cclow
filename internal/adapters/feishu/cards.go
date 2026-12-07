package feishu

import (
	"encoding/json"
	"strings"
	"unicode/utf8"
)

type replyPart struct {
	kind    string
	content string
}

type cardElement map[string]any

func markdown(content string) cardElement {
	return cardElement{"tag": "markdown", "content": content}
}

func plainText(content string) cardElement {
	return cardElement{"tag": "plain_text", "content": content}
}

func cardContent(elements ...cardElement) string {
	body, _ := json.Marshal(map[string]any{
		"schema": "2.0",
		"body":   map[string]any{"elements": elements},
	})
	return string(body)
}

func cardReplies(text string, images []cardElement) []replyPart {
	var parts []replyPart
	add := func(content string) {
		parts = append(parts, replyPart{kind: "interactive", content: content})
	}
	// Feishu limits the full reply payload to 30 KB. Content is encoded
	// twice, as card JSON and then as a string in the reply request.
	fits := func(content string) bool {
		encoded, _ := json.Marshal(content)
		return len(encoded) <= 29000
	}
	for _, chunk := range splitCardText(text, 24000) {
		content := cardContent(markdown(chunk))
		if fits(content) {
			add(content)
			continue
		}
		for _, small := range splitCardText(chunk, 3800) {
			add(cardContent(markdown(small)))
		}
	}
	if len(images) != 0 && len(parts) == 1 && len(images) <= 8 {
		content := cardContent(append([]cardElement{markdown(text)}, images...)...)
		if fits(content) {
			parts[0].content = content
			return parts
		}
	}
	for len(images) > 0 {
		count := min(8, len(images))
		add(cardContent(images[:count]...))
		images = images[count:]
	}
	return parts
}

func splitCardText(text string, maxBytes int) []string {
	var parts []string
	for len(text) > maxBytes {
		end := maxBytes
		for !utf8.RuneStart(text[end]) {
			end--
		}
		if line := strings.LastIndexByte(text[:end], '\n'); line > end/2 {
			end = line + 1
		}
		parts = append(parts, text[:end])
		text = text[end:]
	}
	return append(parts, text)
}
