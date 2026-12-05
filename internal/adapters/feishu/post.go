package feishu

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"

	"gitlab.yosein.com/shawn/cclow/internal/domain"
)

const maxMessageAttachments = 8

type inboxAttachment struct {
	Kind string `json:"kind"`
	Key  string `json:"key"`
	Name string `json:"name,omitempty"`
}

type postNode struct {
	Tag      string `json:"tag"`
	Text     string `json:"text"`
	Href     string `json:"href"`
	UserID   string `json:"user_id"`
	UserName string `json:"user_name"`
	ImageKey string `json:"image_key"`
	FileKey  string `json:"file_key"`
	FileName string `json:"file_name"`
}

type postBody struct {
	Title     string       `json:"title"`
	Content   [][]postNode `json:"content"`
	ContentV2 [][]postNode `json:"content_v2"`
}

type incomingPost struct {
	Text        string
	Attachments []inboxAttachment
	Mentioned   bool
	Skipped     int
}

var postMarkdownImage = regexp.MustCompile(`!\[[^\]\n]*\]\((img_[A-Za-z0-9_.-]+)\)`)

func readPost(content string, botReferences map[string]bool) (incomingPost, error) {
	var post postBody
	if err := json.Unmarshal([]byte(content), &post); err != nil {
		return incomingPost{}, domain.ErrInvalid
	}
	if post.Content == nil && post.ContentV2 == nil && post.Title == "" {
		// The receive API normally flattens the post. Some clients preserve
		// the language wrapper used by the send API.
		var localized map[string]json.RawMessage
		if err := json.Unmarshal([]byte(content), &localized); err != nil {
			return incomingPost{}, domain.ErrInvalid
		}
		locales := make([]string, 0, len(localized))
		for locale := range localized {
			locales = append(locales, locale)
		}
		slices.Sort(locales)
		for _, locale := range append([]string{"zh_cn", "en_us"}, locales...) {
			var candidate postBody
			if raw := localized[locale]; len(raw) != 0 && json.Unmarshal(raw, &candidate) == nil &&
				(candidate.Content != nil || candidate.ContentV2 != nil || candidate.Title != "") {
				post = candidate
				break
			}
		}
	}

	var result incomingPost
	seen := map[string]bool{}
	add := func(attachment inboxAttachment) {
		key := attachment.Kind + ":" + attachment.Key
		if seen[key] {
			return
		}
		seen[key] = true
		if !validOpaque(attachment.Key, 256) || len(result.Attachments) == maxMessageAttachments {
			result.Skipped++
			return
		}
		result.Attachments = append(result.Attachments, attachment)
	}
	addNodeAttachments := func(node postNode) {
		switch node.Tag {
		case "img":
			add(inboxAttachment{Kind: "image", Key: node.ImageKey})
		case "media", "file":
			add(inboxAttachment{Kind: "file", Key: node.FileKey, Name: node.FileName})
		case "md":
			for _, match := range postMarkdownImage.FindAllStringSubmatch(node.Text, -1) {
				add(inboxAttachment{Kind: "image", Key: match[1]})
			}
		}
	}
	paragraphs := post.Content
	if len(post.ContentV2) != 0 {
		paragraphs = post.ContentV2
	}
	var lines []string
	if strings.TrimSpace(post.Title) != "" {
		lines = append(lines, post.Title)
	}
	for _, paragraph := range paragraphs {
		var line strings.Builder
		for _, node := range paragraph {
			addNodeAttachments(node)
			switch node.Tag {
			case "text", "md", "code_block":
				line.WriteString(node.Text)
			case "a":
				if node.Text == "" {
					line.WriteString(node.Href)
				} else {
					line.WriteString(node.Text)
				}
			case "at":
				if botReferences[node.UserID] {
					result.Mentioned = true
				} else if node.UserName != "" {
					line.WriteString("@" + node.UserName)
				} else {
					line.WriteString(node.UserID)
				}
			}
		}
		if strings.TrimSpace(line.String()) != "" {
			lines = append(lines, line.String())
		}
	}
	if len(post.ContentV2) != 0 {
		// Keep the original Markdown and use the legacy rendering to locate
		// any attachment or bot mention that only appears as a separate node.
		for _, paragraph := range post.Content {
			for _, node := range paragraph {
				addNodeAttachments(node)
				if node.Tag == "at" && botReferences[node.UserID] {
					result.Mentioned = true
				}
			}
		}
	}
	result.Text = strings.TrimSpace(strings.Join(lines, "\n"))
	return result, nil
}
