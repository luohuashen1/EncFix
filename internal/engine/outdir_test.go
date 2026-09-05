package engine

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResolveOutDir(t *testing.T) {
	parent := t.TempDir()
	base := filepath.Join(parent, "out")

	// 不存在 -> 直接使用
	got, err := ResolveOutDir(base)
	if err != nil {
		t.Fatal(err)
	}
	if got != base {
		t.Fatalf("got %s want %s", got, base)
	}

	// 已存在且为空 -> 直接使用
	if err := os.MkdirAll(base, 0o755); err != nil {
		t.Fatal(err)
	}
	got, err = ResolveOutDir(base)
	if err != nil {
		t.Fatal(err)
	}
	if got != base {
		t.Fatalf("got %s want %s", got, base)
	}

	// 非空 -> 用 _1
	if err := os.WriteFile(filepath.Join(base, "x.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err = ResolveOutDir(base)
	if err != nil {
		t.Fatal(err)
	}
	if want := base + "_1"; got != want {
		t.Fatalf("got %s want %s", got, want)
	}

	// _1 也非空 -> 用 _2
	if err := os.MkdirAll(base+"_1", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(base+"_1", "y.txt"), []byte("y"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err = ResolveOutDir(base)
	if err != nil {
		t.Fatal(err)
	}
	if want := base + "_2"; got != want {
		t.Fatalf("got %s want %s", got, want)
	}
}

func TestResolveOutDirWhenPathIsFile(t *testing.T) {
	parent := t.TempDir()
	base := filepath.Join(parent, "outfile")
	if err := os.WriteFile(base, []byte("f"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := ResolveOutDir(base)
	if err != nil {
		t.Fatal(err)
	}
	if want := base + "_1"; got != want {
		t.Fatalf("got %s want %s", got, want)
	}
}

func TestResolveOutDirEmpty(t *testing.T) {
	if _, err := ResolveOutDir(""); err == nil {
		t.Fatal("want error for empty desired dir")
	}
}
