package engine

import (
	"regexp"
	"strings"
)

type claim struct{ text, url, title string }

const maxClaims = 20

var (
	link    = regexp.MustCompile(`\[([^\]\n]+)\]\(((?:https?|mcp)://(?:[^\s()]|\([^\s()]*\))+)(?:\s+"[^"]*")?\)`)
	marker  = regexp.MustCompile(`^(?:#{1,6}|[-*+]|\d+[.)]|>)\s+`)
	cleaner = strings.NewReplacer("**", "", "__", "", "`", "")
)

// extractClaims sunumdaki her linki, geçtiği cümleyle birlikte döndürür. Yalnızca linkten oluşan
// bir cümle, kendinden önceki cümlenin kaynağı sayılır.
func extractClaims(markdown string) []claim {
	var out []claim
	seen := map[string]bool{}
	for line := range strings.Lines(markdown) {
		line = marker.ReplaceAllString(strings.TrimSpace(line), "")
		previous := ""
		for _, sentence := range sentences(line) {
			found := link.FindAllStringSubmatch(sentence, -1)
			bare := cleaner.Replace(strings.TrimSpace(link.ReplaceAllString(sentence, "")))
			text := cleaner.Replace(strings.TrimSpace(link.ReplaceAllString(sentence, "($1)")))
			if len([]rune(strings.Trim(bare, " .,;:()[]–-"))) < 12 {
				if previous == "" && len(found) > 0 && len([]rune(text)) < 25 {
					continue // "Kaynaklar" listesi gibi, iddia içermeyen link
				}
				if previous != "" {
					text = previous
				}
			} else {
				previous = text
			}
			for _, m := range found {
				key := m[2] + "\n" + text
				if seen[key] {
					continue
				}
				seen[key] = true
				if out = append(out, claim{text, m[2], m[1]}); len(out) == maxClaims {
					return out
				}
			}
		}
	}
	return out
}

// sentences satırı cümlelere böler; linklerin içindeki ve sayılardaki noktaları cümle sonu saymaz.
func sentences(line string) []string {
	var out []string
	links := link.FindAllStringIndex(line, -1)
	start := 0
	for i := 0; i < len(line)-1; i++ {
		if len(links) > 0 && i >= links[0][0] {
			i = links[0][1] - 1
			links = links[1:]
			if i >= len(line)-1 {
				break
			}
			if line[i] != '.' { // linkin son karakteri ")" cümle sonu değildir
				continue
			}
		}
		if strings.IndexByte(".!?", line[i]) >= 0 && line[i+1] == ' ' && !(i > 0 && line[i-1] >= '0' && line[i-1] <= '9' && line[i] == '.') {
			out = append(out, line[start:i+1])
			start = i + 2
		}
	}
	if start < len(line) {
		out = append(out, line[start:])
	}
	return out
}
