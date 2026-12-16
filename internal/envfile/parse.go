package envfile

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strings"
	"unicode"
)

// Entry represents a parsed key-value definition from a dotenv file.
type Entry struct {
	Key      string
	Value    string
	Line     int
	Optional bool
}

// ParseFile reads and parses a dotenv file from disk.
func ParseFile(path string) ([]Entry, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	entries, err := Parse(f)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return entries, nil
}

// Parse reads dotenv entries from r.
func Parse(r io.Reader) ([]Entry, error) {
	scanner := bufio.NewScanner(r)
	// Allow long lines (e.g. PEM keys or JSON blobs in env files).
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)

	var entries []Entry
	indexByKey := make(map[string]int)
	pendingOptional := false
	lineNum := 0

	for scanner.Scan() {
		lineNum++
		raw := scanner.Text()
		if lineNum == 1 {
			raw = strings.TrimPrefix(raw, "\uFEFF")
		}
		trimmed := strings.TrimSpace(raw)

		if trimmed == "" {
			pendingOptional = false
			continue
		}
		if strings.HasPrefix(trimmed, "#") {
			if hasOptionalMarker(trimmed[1:]) {
				pendingOptional = true
			}
			continue
		}

		lineText := trimmed
		if strings.HasPrefix(lineText, "export") && len(lineText) > len("export") && unicode.IsSpace(rune(lineText[len("export")])) {
			lineText = strings.TrimSpace(lineText[len("export"):])
		}

		eqIdx := strings.IndexByte(lineText, '=')
		if eqIdx <= 0 {
			return nil, fmt.Errorf("line %d: expected KEY=VALUE", lineNum)
		}

		key := strings.TrimSpace(lineText[:eqIdx])
		if key == "" || strings.ContainsAny(key, " \t") {
			return nil, fmt.Errorf("line %d: invalid key %q", lineNum, key)
		}

		rawVal := lineText[eqIdx+1:]
		val, inlineComment, err := parseValue(rawVal)
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", lineNum, err)
		}

		entry := Entry{
			Key:      key,
			Value:    val,
			Line:     lineNum,
			Optional: pendingOptional || hasOptionalMarker(inlineComment),
		}
		pendingOptional = false

		if idx, exists := indexByKey[key]; exists {
			entries[idx] = entry
		} else {
			indexByKey[key] = len(entries)
			entries = append(entries, entry)
		}
	}

	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return entries, nil
}

func hasOptionalMarker(comment string) bool {
	lower := strings.ToLower(strings.TrimSpace(comment))
	lower = strings.TrimPrefix(lower, "@")
	if lower == "optional" {
		return true
	}
	for _, token := range strings.Fields(lower) {
		clean := strings.Trim(token, "@:,;()[]")
		if clean == "optional" {
			return true
		}
	}
	return false
}

func parseValue(raw string) (value string, comment string, err error) {
	trimmedLeft := strings.TrimLeft(raw, " \t")
	if trimmedLeft == "" {
		return "", "", nil
	}

	switch trimmedLeft[0] {
	case '\'':
		return parseSingleQuoted(trimmedLeft[1:])
	case '"':
		return parseDoubleQuoted(trimmedLeft[1:])
	case '#':
		return "", trimmedLeft[1:], nil
	default:
		valPart, commentPart := splitUnquotedComment(trimmedLeft)
		return strings.TrimSpace(valPart), commentPart, nil
	}
}

func parseSingleQuoted(rest string) (string, string, error) {
	end := strings.IndexByte(rest, '\'')
	if end < 0 {
		return "", "", fmt.Errorf("unterminated single-quoted value")
	}
	val := rest[:end]
	tail := strings.TrimSpace(rest[end+1:])
	if tail == "" {
		return val, "", nil
	}
	if strings.HasPrefix(tail, "#") {
		return val, tail[1:], nil
	}
	return "", "", fmt.Errorf("unexpected trailing characters after closing quote")
}

func parseDoubleQuoted(rest string) (string, string, error) {
	var b strings.Builder
	escaped := false
	for i := 0; i < len(rest); i++ {
		ch := rest[i]
		if escaped {
			switch ch {
			case 'n':
				b.WriteByte('\n')
			case 'r':
				b.WriteByte('\r')
			case 't':
				b.WriteByte('\t')
			case '"':
				b.WriteByte('"')
			case '\\':
				b.WriteByte('\\')
			default:
				b.WriteByte('\\')
				b.WriteByte(ch)
			}
			escaped = false
			continue
		}
		if ch == '\\' {
			escaped = true
			continue
		}
		if ch == '"' {
			tail := strings.TrimSpace(rest[i+1:])
			if tail == "" {
				return b.String(), "", nil
			}
			if strings.HasPrefix(tail, "#") {
				return b.String(), tail[1:], nil
			}
			return "", "", fmt.Errorf("unexpected trailing characters after closing quote")
		}
		b.WriteByte(ch)
	}
	return "", "", fmt.Errorf("unterminated double-quoted value")
}

func splitUnquotedComment(s string) (string, string) {
	for i := 0; i < len(s); i++ {
		if s[i] == '#' && i > 0 && (s[i-1] == ' ' || s[i-1] == '\t') {
			return s[:i], s[i+1:]
		}
	}
	return s, ""
}
