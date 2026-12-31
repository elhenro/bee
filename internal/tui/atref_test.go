package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func mustMkdirAll(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
}

func mustWriteFile(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestCompletionCandidates(t *testing.T) {
	dir := t.TempDir()
	mustMkdirAll(t, filepath.Join(dir, "internal"))
	mustMkdirAll(t, filepath.Join(dir, "intent"))
	mustWriteFile(t, filepath.Join(dir, "other.txt"), nil)
	got := CompletionCandidates(dir, "int")
	if len(got) != 2 {
		t.Fatalf("want 2 matches, got %v", got)
	}
}

func TestLongestCommonPrefix(t *testing.T) {
	tests := []struct {
		in   []string
		want string
	}{
		{[]string{"internal", "intent"}, "inte"},
		{[]string{"foo", "bar"}, ""},
		{[]string{"only"}, "only"},
		{[]string{}, ""},
	}
	for _, tt := range tests {
		if got := LongestCommonPrefix(tt.in); got != tt.want {
			t.Errorf("LongestCommonPrefix(%v) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestCompletePath(t *testing.T) {
	dir := t.TempDir()
	mustMkdirAll(t, filepath.Join(dir, "sub"))
	mustWriteFile(t, filepath.Join(dir, "sub", "only.txt"), nil)
	mustWriteFile(t, filepath.Join(dir, "alpha.go"), nil)
	mustWriteFile(t, filepath.Join(dir, "alpha_test.go"), nil)
	tests := []struct {
		val, want string
		ok        bool
	}{
		{"see al", "see alpha", true},
		{"alpha", "alpha", false},
		{"sub/", "sub/only.txt", true}, // trailing slash lists the directory
		{"sub/on", "sub/only.txt", true},
		{"./su", "./sub", true},
		{"nope", "nope", false},
		{"say ", "say ", false},
	}
	for _, tt := range tests {
		got, ok := completePath(dir, tt.val)
		if got != tt.want || ok != tt.ok {
			t.Errorf("completePath(%q) = %q, %v; want %q, %v", tt.val, got, ok, tt.want, tt.ok)
		}
	}
}

func TestIndexFiles_BasicMatch(t *testing.T) {
	dir := t.TempDir()
	mustMkdirAll(t, filepath.Join(dir, "internal", "tui"))
	mustWriteFile(t, filepath.Join(dir, "internal", "tui", "app.go"), nil)
	mustWriteFile(t, filepath.Join(dir, "README.md"), nil)
	got := indexFiles(dir).filter("app")
	found := false
	for _, p := range got {
		if filepath.Base(p) == "app.go" {
			found = true
		}
	}
	if !found {
		t.Errorf("filter didn't return app.go, got %v", got)
	}
}

func TestIndexFiles_SkipsDotGit(t *testing.T) {
	dir := t.TempDir()
	mustMkdirAll(t, filepath.Join(dir, ".git"))
	mustWriteFile(t, filepath.Join(dir, ".git", "config"), nil)
	mustWriteFile(t, filepath.Join(dir, "normal.txt"), nil)
	got := indexFiles(dir).filter("")
	for _, p := range got {
		if filepath.Base(p) == "config" {
			t.Errorf("should not include .git files, got %v", got)
		}
	}
}

func TestIndexFiles_SkipsHiddenDotDirs(t *testing.T) {
	dir := t.TempDir()
	mustMkdirAll(t, filepath.Join(dir, ".claude", "worktrees", "feat"))
	mustWriteFile(t, filepath.Join(dir, ".claude", "worktrees", "feat", "leak.go"), nil)
	mustMkdirAll(t, filepath.Join(dir, ".idea"))
	mustWriteFile(t, filepath.Join(dir, ".idea", "ide.xml"), nil)
	mustWriteFile(t, filepath.Join(dir, "keep.go"), nil)
	got := indexFiles(dir).filter("")
	for _, p := range got {
		b := filepath.Base(p)
		if b == "leak.go" || b == "ide.xml" {
			t.Errorf("should skip hidden dotfolders, got %v", got)
		}
	}
}

func TestIndexFiles_SkipsWorktrees(t *testing.T) {
	dir := t.TempDir()
	mustMkdirAll(t, filepath.Join(dir, "worktrees", "wt1"))
	mustWriteFile(t, filepath.Join(dir, "worktrees", "wt1", "x.go"), nil)
	mustWriteFile(t, filepath.Join(dir, "main.go"), nil)
	got := indexFiles(dir).filter("")
	for _, p := range got {
		if filepath.Base(p) == "x.go" {
			t.Errorf("should skip worktrees dir, got %v", got)
		}
	}
}

func TestIndexFiles_SkipsBuildAndVendorDirs(t *testing.T) {
	dir := t.TempDir()
	for _, d := range []string{"target", "dist", "build", "node_modules", "__pycache__", "src"} {
		mustMkdirAll(t, filepath.Join(dir, d))
		mustWriteFile(t, filepath.Join(dir, d, "f.go"), nil)
	}
	got := indexFiles(dir).filter("")
	if len(got) != 1 || got[0] != filepath.Join("src", "f.go") {
		t.Errorf("want only src/f.go, got %v", got)
	}
}

func TestIndexFilter_CaseInsensitiveAndCapped(t *testing.T) {
	dir := t.TempDir()
	for i := range fuzzyMax + 10 {
		mustWriteFile(t, filepath.Join(dir, fmt.Sprintf("File%03d.go", i)), nil)
	}
	idx := indexFiles(dir)
	if got := idx.filter("file0"); len(got) != fuzzyMax {
		t.Errorf("want %d capped matches, got %d", fuzzyMax, len(got))
	}
	if got := idx.filter("FILE001"); len(got) != 1 {
		t.Errorf("case-insensitive match failed: %v", got)
	}
	if got := (*fileIndex)(nil).filter("x"); got != nil {
		t.Errorf("nil index must match nothing, got %v", got)
	}
}
