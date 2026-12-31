package frontmatter

import "strings"

var quoter = strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`, "\r", `\r`, "\t", `\t`)

// Quote renders s as a YAML scalar, double-quoting only when the plain form
// would be ambiguous or would not parse back to the same string.
func Quote(s string) string {
	if s == "" {
		return `""`
	}
	if needsQuote(s) {
		return `"` + quoter.Replace(s) + `"`
	}
	return s
}

func needsQuote(s string) bool {
	if strings.ContainsAny(s, ":#'\"\n\r\t[]{},&*!|>%@`") {
		return true
	}
	if strings.HasPrefix(s, " ") || strings.HasSuffix(s, " ") {
		return true
	}
	if s == "-" || strings.HasPrefix(s, "- ") || s == "?" || strings.HasPrefix(s, "? ") {
		return true
	}
	if strings.HasPrefix(s, "#") || strings.Contains(s, " #") {
		return true
	}
	if strings.Contains(s, ": ") || strings.HasSuffix(s, ":") {
		return true
	}
	return strings.EqualFold(s, "null") || s == "~"
}
