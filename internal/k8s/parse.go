package k8s

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strings"
)

// Entry represents a key-value entry extracted from a ConfigMap or Secret data block.
type Entry struct {
	Key      string
	Value    string
	Line     int
	Resource string
}

// ParseManifestFile reads and parses a Kubernetes YAML manifest file.
func ParseManifestFile(path string) ([]Entry, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	entries, err := ParseManifest(f)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return entries, nil
}

type docLine struct {
	num  int
	text string
}

// ParseManifest extracts data and stringData keys from ConfigMap and Secret YAML documents.
func ParseManifest(r io.Reader) ([]Entry, error) {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)

	var docs [][]docLine
	var current []docLine
	lineNum := 0

	for scanner.Scan() {
		lineNum++
		line := scanner.Text()
		if lineNum == 1 {
			line = strings.TrimPrefix(line, "\uFEFF")
		}
		trimmed := strings.TrimSpace(line)
		if trimmed == "---" || strings.HasPrefix(trimmed, "--- ") {
			if len(current) > 0 {
				docs = append(docs, current)
				current = nil
			}
			continue
		}
		if trimmed == "..." {
			if len(current) > 0 {
				docs = append(docs, current)
				current = nil
			}
			continue
		}
		current = append(current, docLine{num: lineNum, text: line})
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	if len(current) > 0 {
		docs = append(docs, current)
	}

	var entries []Entry
	indexByKey := make(map[string]int)

	for _, doc := range docs {
		docEntries, err := parseDocument(doc)
		if err != nil {
			return nil, err
		}
		for _, entry := range docEntries {
			if idx, exists := indexByKey[entry.Key]; exists {
				entries[idx] = entry
			} else {
				indexByKey[entry.Key] = len(entries)
				entries = append(entries, entry)
			}
		}
	}

	return entries, nil
}

func parseDocument(lines []docLine) ([]Entry, error) {
	kind, name := detectResource(lines)
	if kind != "" && kind != "ConfigMap" && kind != "Secret" {
		return nil, nil
	}

	resource := kind
	if resource != "" && name != "" {
		resource = resource + "/" + name
	} else if resource == "" {
		resource = "manifest"
	}

	var entries []Entry
	i := 0
	for i < len(lines) {
		trimmed := strings.TrimSpace(lines[i].text)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			i++
			continue
		}

		indent := leadingSpaces(lines[i].text)
		key, val, ok := splitYAMLMapping(trimmed)
		if !ok || indent != 0 {
			i++
			continue
		}

		if key != "data" && key != "stringData" {
			i++
			continue
		}

		// Empty inline map like `data: {}` has no keys.
		if strings.TrimSpace(val) == "{}" {
			i++
			continue
		}

		i++
		sectionIndent := -1
		for i < len(lines) {
			line := lines[i].text
			trimmedItem := strings.TrimSpace(line)
			if trimmedItem == "" || strings.HasPrefix(trimmedItem, "#") {
				i++
				continue
			}

			curIndent := leadingSpaces(line)
			if curIndent <= indent {
				break
			}
			if sectionIndent == -1 {
				sectionIndent = curIndent
			}
			if curIndent != sectionIndent {
				i++
				continue
			}

			entryKey, rawVal, ok := splitYAMLMapping(trimmedItem)
			if !ok {
				return nil, fmt.Errorf("line %d: invalid mapping in %s", lines[i].num, key)
			}
			entryKey = unquoteSimple(entryKey)
			entryLine := lines[i].num

			if isBlockScalar(rawVal) {
				blockVal, nextIdx := consumeBlockScalar(lines, i+1, sectionIndent)
				entries = append(entries, Entry{
					Key:      entryKey,
					Value:    blockVal,
					Line:     entryLine,
					Resource: resource,
				})
				i = nextIdx
				continue
			}

			parsedVal, err := parseYAMLScalar(rawVal)
			if err != nil {
				return nil, fmt.Errorf("line %d: %w", entryLine, err)
			}
			entries = append(entries, Entry{
				Key:      entryKey,
				Value:    parsedVal,
				Line:     entryLine,
				Resource: resource,
			})
			i++
		}
	}

	return entries, nil
}

func detectResource(lines []docLine) (kind string, name string) {
	inMetadata := false
	metadataIndent := 0
	for _, dl := range lines {
		trimmed := strings.TrimSpace(dl.text)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		indent := leadingSpaces(dl.text)
		k, v, ok := splitYAMLMapping(trimmed)
		if !ok {
			continue
		}
		if indent == 0 {
			inMetadata = k == "metadata"
			metadataIndent = indent
			if k == "kind" {
				kind = unquoteSimple(stripYAMLComment(v))
			}
			continue
		}
		if inMetadata {
			if indent <= metadataIndent {
				inMetadata = false
				continue
			}
			if k == "name" && name == "" {
				name = unquoteSimple(stripYAMLComment(v))
			}
		}
	}
	return kind, name
}

func leadingSpaces(s string) int {
	n := 0
	for n < len(s) && s[n] == ' ' {
		n++
	}
	return n
}

func splitYAMLMapping(trimmed string) (key string, val string, ok bool) {
	if strings.HasPrefix(trimmed, "-") {
		return "", "", false
	}
	inSingle := false
	inDouble := false
	for i := 0; i < len(trimmed); i++ {
		ch := trimmed[i]
		if ch == '\'' && !inDouble {
			inSingle = !inSingle
			continue
		}
		if ch == '"' && !inSingle && (i == 0 || trimmed[i-1] != '\\') {
			inDouble = !inDouble
			continue
		}
		if ch == ':' && !inSingle && !inDouble {
			if i+1 == len(trimmed) || trimmed[i+1] == ' ' || trimmed[i+1] == '\t' {
				k := strings.TrimSpace(trimmed[:i])
				v := strings.TrimSpace(trimmed[i+1:])
				return k, v, k != ""
			}
		}
	}
	return "", "", false
}

func isBlockScalar(raw string) bool {
	cleaned := strings.TrimSpace(stripYAMLComment(raw))
	return cleaned == "|" || cleaned == "|-" || cleaned == "|+" ||
		cleaned == ">" || cleaned == ">-" || cleaned == ">+"
}

func consumeBlockScalar(lines []docLine, start int, keyIndent int) (string, int) {
	var collected []string
	blockIndent := -1
	i := start
	for i < len(lines) {
		line := lines[i].text
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			collected = append(collected, "")
			i++
			continue
		}
		indent := leadingSpaces(line)
		if indent <= keyIndent {
			break
		}
		if blockIndent == -1 {
			blockIndent = indent
		}
		if indent >= blockIndent {
			collected = append(collected, line[blockIndent:])
		} else {
			collected = append(collected, trimmed)
		}
		i++
	}
	return strings.TrimSpace(strings.Join(collected, "\n")), i
}

func parseYAMLScalar(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" || strings.HasPrefix(s, "#") {
		return "", nil
	}
	if s[0] == '"' {
		var b strings.Builder
		escaped := false
		for i := 1; i < len(s); i++ {
			ch := s[i]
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
				return b.String(), nil
			}
			b.WriteByte(ch)
		}
		return "", fmt.Errorf("unterminated double-quoted YAML value")
	}
	if s[0] == '\'' {
		var b strings.Builder
		for i := 1; i < len(s); i++ {
			if s[i] == '\'' {
				if i+1 < len(s) && s[i+1] == '\'' {
					b.WriteByte('\'')
					i++
					continue
				}
				return b.String(), nil
			}
			b.WriteByte(s[i])
		}
		return "", fmt.Errorf("unterminated single-quoted YAML value")
	}
	s = strings.TrimSpace(stripYAMLComment(s))
	if s == "null" || s == "~" {
		return "", nil
	}
	return s, nil
}

func stripYAMLComment(s string) string {
	for i := 0; i < len(s); i++ {
		if s[i] == '#' && (i == 0 || s[i-1] == ' ' || s[i-1] == '\t') {
			return strings.TrimSpace(s[:i])
		}
	}
	return strings.TrimSpace(s)
}

func unquoteSimple(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 && ((s[0] == '"' && s[len(s)-1] == '"') || (s[0] == '\'' && s[len(s)-1] == '\'')) {
		return s[1 : len(s)-1]
	}
	return s
}
