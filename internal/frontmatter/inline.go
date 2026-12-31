package frontmatter

import (
	"fmt"
	"strings"
)

// splitMapping splits "key: value" at the first colon outside quotes and flow
// collections that is followed by whitespace or end-of-line.
func splitMapping(s string) (key, val string, ok bool, err error) {
	depth := 0
	var quote byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		if quote != 0 {
			if quote == '"' {
				switch c {
				case '\\':
					i++
				case '"':
					quote = 0
				}
			} else if c == '\'' {
				if i+1 < len(s) && s[i+1] == '\'' {
					i++
				} else {
					quote = 0
				}
			}
			continue
		}
		switch c {
		case '"', '\'':
			quote = c
		case '[', '{':
			depth++
		case ']', '}':
			if depth > 0 {
				depth--
			}
		case ':':
			if depth == 0 && (i+1 == len(s) || s[i+1] == ' ' || s[i+1] == '\t') {
				k := strings.TrimSpace(s[:i])
				if k == "" {
					return "", "", true, fmt.Errorf("empty mapping key")
				}
				k, err := decodeKey(k)
				if err != nil {
					return "", "", true, err
				}
				return k, strings.TrimSpace(s[i+1:]), true, nil
			}
		}
	}
	return "", "", false, nil
}

func decodeKey(k string) (string, error) {
	v, err := parseInline(k)
	if err != nil {
		return "", err
	}
	sc, ok := v.(scalar)
	if !ok {
		return "", fmt.Errorf("mapping key %q must be a scalar", k)
	}
	return sc.val, nil
}

func parseInline(s string) (any, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, nil
	}
	switch s[0] {
	case '"':
		return parseDoubleQuoted(s)
	case '\'':
		return parseSingleQuoted(s)
	case '[':
		return parseFlowList(s)
	case '{':
		return parseFlowMap(s)
	}
	s = stripPlainComment(s)
	s = strings.TrimRight(s, " \t")
	if s == "" {
		return nil, nil
	}
	if err := validatePlain(s); err != nil {
		return nil, err
	}
	return scalar{val: s, plain: true}, nil
}

func parseDoubleQuoted(s string) (any, error) {
	var b strings.Builder
	for i := 1; i < len(s); i++ {
		c := s[i]
		if c == '\\' {
			i++
			if i >= len(s) {
				return nil, fmt.Errorf("unterminated escape in double-quoted string")
			}
			switch s[i] {
			case '\\', '"', '/':
				b.WriteByte(s[i])
			case 'n':
				b.WriteByte('\n')
			case 'r':
				b.WriteByte('\r')
			case 't':
				b.WriteByte('\t')
			default:
				return nil, fmt.Errorf("invalid escape \\%c in double-quoted string", s[i])
			}
			continue
		}
		if c == '"' {
			if rest := strings.TrimSpace(s[i+1:]); rest != "" && !strings.HasPrefix(rest, "#") {
				return nil, fmt.Errorf("unexpected trailing content %q after quoted string", rest)
			}
			return scalar{val: b.String()}, nil
		}
		b.WriteByte(c)
	}
	return nil, fmt.Errorf("unterminated double-quoted string")
}

func parseSingleQuoted(s string) (any, error) {
	var b strings.Builder
	for i := 1; i < len(s); i++ {
		c := s[i]
		if c == '\'' {
			if i+1 < len(s) && s[i+1] == '\'' {
				b.WriteByte('\'')
				i++
				continue
			}
			if rest := strings.TrimSpace(s[i+1:]); rest != "" && !strings.HasPrefix(rest, "#") {
				return nil, fmt.Errorf("unexpected trailing content %q after quoted string", rest)
			}
			return scalar{val: b.String()}, nil
		}
		b.WriteByte(c)
	}
	return nil, fmt.Errorf("unterminated single-quoted string")
}

func parseFlowList(s string) (any, error) {
	parts, err := splitFlow(s, '[', ']')
	if err != nil {
		return nil, err
	}
	out := make([]any, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			return nil, fmt.Errorf("empty flow sequence item")
		}
		v, err := parseInline(part)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, nil
}

func parseFlowMap(s string) (any, error) {
	parts, err := splitFlow(s, '{', '}')
	if err != nil {
		return nil, err
	}
	m := map[string]any{}
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		key, val, ok, err := splitMapping(part)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, fmt.Errorf("expected key: value in flow mapping %q", part)
		}
		if val == "" {
			m[key] = nil
			continue
		}
		v, err := parseInline(val)
		if err != nil {
			return nil, err
		}
		m[key] = v
	}
	return m, nil
}

func splitFlow(s string, open, close byte) ([]string, error) {
	if len(s) == 0 || s[0] != open {
		return nil, fmt.Errorf("expected %q", open)
	}
	var parts []string
	depth := 0
	var quote byte
	start := 1
	end := -1
	for i := 1; i < len(s); i++ {
		c := s[i]
		if quote != 0 {
			if quote == '"' {
				switch c {
				case '\\':
					i++
				case '"':
					quote = 0
				}
			} else if c == '\'' {
				if i+1 < len(s) && s[i+1] == '\'' {
					i++
				} else {
					quote = 0
				}
			}
			continue
		}
		switch c {
		case '"', '\'':
			quote = c
		case '[', '{':
			depth++
		case ']', '}':
			if depth == 0 {
				if c != close {
					return nil, fmt.Errorf("unexpected %q", c)
				}
				end = i
				parts = append(parts, s[start:i])
				i = len(s)
				continue
			}
			depth--
		case ',':
			if depth == 0 {
				parts = append(parts, s[start:i])
				start = i + 1
			}
		}
	}
	if end < 0 {
		return nil, fmt.Errorf("unterminated flow collection")
	}
	rest := strings.TrimSpace(s[end+1:])
	if rest != "" && !strings.HasPrefix(rest, "#") {
		return nil, fmt.Errorf("unexpected trailing content %q", rest)
	}
	if len(parts) == 1 && strings.TrimSpace(parts[0]) == "" {
		return nil, nil
	}
	return parts, nil
}

func stripPlainComment(s string) string {
	for i := range len(s) {
		if s[i] == '#' && (i == 0 || s[i-1] == ' ' || s[i-1] == '\t') {
			return strings.TrimRight(s[:i], " \t")
		}
	}
	return s
}

func validatePlain(s string) error {
	if s == "-" || strings.HasPrefix(s, "- ") || s == "?" || strings.HasPrefix(s, "? ") {
		return fmt.Errorf("invalid plain scalar %q", s)
	}
	if strings.Contains(s, ": ") || strings.HasSuffix(s, ":") {
		return fmt.Errorf("mapping value is not allowed in plain scalar %q", s)
	}
	return nil
}
