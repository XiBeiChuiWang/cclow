package core

import "strings"

func (in Input) Validate() error {
	if len(in.Content) == 0 || len(in.Content) > 32 {
		return Invalid("INVALID_INPUT", "1-32 content blocks are required")
	}
	size := 0
	for _, b := range in.Content {
		if b.Type != "text" || b.FileID != "" || strings.TrimSpace(b.Text) == "" {
			return Invalid("UNSUPPORTED_INPUT", "nonempty text content is required")
		}
		size += len(b.Text)
	}
	if size > 256<<10 {
		return Invalid("INPUT_TOO_LARGE", "text exceeds 256 KiB")
	}
	return nil
}
