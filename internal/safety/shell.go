package safety

import (
	"fmt"
	"regexp"
	"strings"
)

// rm -rf / and friends. matches the recursive+force flag pair (in either
// order, combined or separate), any further flags (-- included), then a
// quoted-or-bare / or /* that ends its word: a space, newline, comment,
// operator or end of input may follow.
var rmRfRoot = regexp.MustCompile(
	`\brm\s+(?:-[a-zA-Z]*[rR][a-zA-Z]*f[a-zA-Z]*|-[a-zA-Z]*f[a-zA-Z]*[rR][a-zA-Z]*|-[rRf]\s+-[rRf]|--recursive\s+--force|--force\s+--recursive)(?:\s+-{1,2}[a-zA-Z-]*)*\s+['"]?/\*?['"]?(?:\s|$|[;&|)])`,
)

var ddToDisk = regexp.MustCompile(`(?i)\bdd\b[^|]*\bof=/dev/(r?disk|sd|nvme|hd|vd|xvd|mmcblk)`)

// cmdPos anchors a match to command position: start of line, after a
// separator, group opener or negation, optionally behind control keywords,
// wrappers (sudo, env, sh -c, ...) and a path prefix. a bare word in an
// argument ("echo parted lips") must not trip the disk checks.
const cmdPos = "(?:^|[;&|(\\n`{!]|\\$\\()\\s*" +
	`(?:(?:if|then|do|else|elif|while|until)\s+)*` +
	`(?:(?:sudo|doas|env|exec|command|nohup|nice|time|timeout|stdbuf|ionice|chroot|busybox|strace|setsid|xargs|eval|(?:ba|z)?sh\s+-c)\s+(?:-\S+\s+|\w+=\S+\s+)*)*` +
	`(?:\S*/)?`

// diskTool followed by a flag or a /dev path is blocked wherever it sits, so
// a wrapper cmdPos does not list (or one taking a flag value, sudo -u root)
// cannot hide a real invocation. a bare word followed by prose passes.
const diskTool = `(?:mkfs(?:\.[a-z0-9]+)?|fdisk|parted)\b`

var (
	diskFormat    = regexp.MustCompile(cmdPos + diskTool + `|\b` + diskTool + `\s+(?:-\w|/dev/)`)
	diskutilErase = regexp.MustCompile(`(?i)` + cmdPos + `diskutil\s+(?:erase|secureErase|zeroDisk|randomDisk|partitionDisk|reformat)`)
)

// CheckShellCommand heuristically blocks commands that almost certainly mean
// the model went off the rails. user approval is the primary gate; this just
// catches a few catastrophic shapes. Each form (raw + shell-normalized) is
// checked so quoting/backslash/$IFS splices can't slip a catastrophic command
// past the regexes.
func CheckShellCommand(cmd string) error {
	for _, c := range matchForms(cmd) {
		if rmRfRoot.MatchString(c) {
			return fmt.Errorf("refused: command attempts to recursively delete filesystem root")
		}
		if strings.Contains(c, "--no-preserve-root") {
			return fmt.Errorf("refused: --no-preserve-root is not allowed")
		}
		if ddToDisk.MatchString(c) {
			return fmt.Errorf("refused: dd to a block device is not allowed")
		}
		if diskFormat.MatchString(c) || diskutilErase.MatchString(c) {
			return fmt.Errorf("refused: disk-formatting commands are not allowed")
		}
	}
	return nil
}

// matchForms returns the strings a denylist/hardline regex should be tested
// against: the trimmed raw command plus a shell-normalized view, each also
// without git global options. Every extra form only ADDS matches and can never
// mask a command that already matches in raw form. Empty results are dropped.
func matchForms(cmd string) []string {
	raw := strings.TrimSpace(cmd)
	if raw == "" {
		return nil
	}
	forms := []string{raw}
	if norm := strings.TrimSpace(normalizeForMatch(raw)); norm != "" && norm != raw {
		forms = append(forms, norm)
	}
	for _, f := range forms {
		if bare := stripGitOpts(f); bare != f {
			forms = append(forms, bare)
		}
	}
	return forms
}

const gitOptArg = `(?:"[^"]*"|'[^']*'|[^\s"']+)`

// gitGlobalOpts matches the options git accepts before its subcommand, so
// `git -C repo reset --hard` is judged as `git reset --hard`.
var gitGlobalOpts = regexp.MustCompile(`\bgit((?:\s+(?:-[Cc]\s+` + gitOptArg +
	`|--(?:git-dir|work-tree|namespace|config-env|super-prefix)(?:=|\s+)` + gitOptArg +
	`|-[pP]\b|--[a-z][a-z-]*(?:=` + gitOptArg + `)?))+)(\s+|$)`)

func stripGitOpts(s string) string {
	return gitGlobalOpts.ReplaceAllString(s, "git${2}")
}

// normalizeForMatch approximates bash's own normalization, for matching only:
// it undoes quote splices (rm” -rf), backslash splices (r\m), and $IFS
// word-splitting (rm$IFS-rf). Heuristic and intentionally lossy; callers must
// also check the raw form (see matchForms).
func normalizeForMatch(cmd string) string {
	return strings.NewReplacer(
		"${IFS}", " ",
		"$IFS", " ",
		`\`, "",
		`'`, "",
		`"`, "",
	).Replace(cmd)
}
