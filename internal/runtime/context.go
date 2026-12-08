package runtime

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"gitlab.yosein.com/shawn/cclow/internal/domain"
)

func EffectivePolicy(p domain.Policy, modelWindow int) (domain.Policy, error) {
	if p.MaxModelCalls == 0 {
		p.MaxModelCalls = 12
	}
	if p.MaxToolCalls == 0 {
		p.MaxToolCalls = 24
	}
	if p.MaxSeconds == 0 {
		p.MaxSeconds = 300
	}
	if p.MaxContext == 0 {
		p.MaxContext = 32768
	}
	if modelWindow > 0 && p.MaxContext > modelWindow {
		p.MaxContext = modelWindow
	}
	if p.MaxOutput == 0 {
		p.MaxOutput = min(4096, p.MaxContext/3)
	}
	if p.CompactAtPercent == 0 {
		p.CompactAtPercent = 75
	}
	if p.MaxCompactions == 0 {
		p.MaxCompactions = 2
	}
	if p.MaxModelCalls < 1 || p.MaxModelCalls > 100 || p.MaxToolCalls < 1 || p.MaxToolCalls > 200 ||
		p.MaxSeconds < 1 || p.MaxSeconds > 86400 || p.CompactAtPercent < 1 || p.CompactAtPercent > 100 ||
		p.MaxOutput < 1 || p.MaxContext > 2_000_000 || InputBudget(p) < 256 || p.MaxCompactions < 0 || p.MaxCompactions > 10 {
		return p, fmt.Errorf("%w: invalid Agent runtime limits or insufficient context for the selected model", domain.ErrInvalid)
	}
	return p, nil
}

func InputBudget(p domain.Policy) int { n := p.MaxContext - p.MaxOutput; return n - n/10 }

// CompactionCut retains at least the requested number of whole recent runs.
// The active run is kept as a whole to preserve provider tool-call pairing.
func CompactionCut(messages []domain.Message, keep int) int {
	if keep < 1 {
		keep = 1
	}
	last := ""
	groups := 0
	for i := len(messages) - 1; i >= 0; i-- {
		key := messages[i].RunID
		if i == len(messages)-1 || key != last {
			groups++
			if groups > keep {
				return i + 1
			}
			last = key
		}
	}
	return 0
}

func trimUTF8(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}

func projectMessages(messages []domain.Message) []domain.Message {
	out := append([]domain.Message(nil), messages...)
	for i, m := range out {
		if m.Role == "tool" && len(m.Text) > domain.ToolResultContextBytes {
			out[i].Text = trimUTF8(m.Text, domain.ToolResultContextBytes) + "\n[完整结果见工具执行记录 " + m.ToolID + "]"
		}
	}
	return out
}

func inputSize(req domain.ModelRequest) int {
	n := len(req.Prompt) + 64
	for _, m := range req.Messages {
		n += len(m.Text) + 24
		for _, c := range m.Tools {
			n += len(c.Name) + len(c.Arguments) + 24
		}
	}
	for _, t := range req.Tools {
		n += len(t.Name) + len(t.Description) + len(t.Schema) + 40
	}
	for _, parts := range req.Parts {
		for _, p := range parts {
			n += 768 + (len(p.Data)/4096)*128
		}
	}
	return n
}

// summaryInput returns a bounded, contiguous prefix of complete runs.
func summaryInput(messages []domain.Message, budget int) (int, string) {
	var transcript strings.Builder
	for start := 0; start < len(messages); {
		end := start + 1
		for end < len(messages) && messages[end].RunID == messages[start].RunID {
			end++
		}
		var group strings.Builder
		for _, m := range projectMessages(messages[start:end]) {
			if m.ToolID == "" {
				fmt.Fprintf(&group, "%s: %s\n", m.Role, m.Text)
			} else {
				fmt.Fprintf(&group, "%s [%s]: %s\n", m.Role, m.ToolID, m.Text)
			}
			for _, call := range m.Tools {
				fmt.Fprintf(&group, "tool call [%s] %s %s\n", call.ID, call.Name, call.Arguments)
			}
			for _, attachment := range m.Attachments {
				fmt.Fprintf(&group, "attachment [%s]\n", attachment.FileID)
			}
		}
		if transcript.Len()+group.Len() > budget {
			return start, transcript.String()
		}
		transcript.WriteString(group.String())
		start = end
	}
	return len(messages), transcript.String()
}
