//go:build unix

package main

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestPrepareCreatesDirectoryAndSecuresContents(t *testing.T) {
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(base, "appdata")
	if err := prepare(dir, os.Geteuid(), os.Getegid()); err != nil {
		t.Fatal(err)
	}
	subdir := filepath.Join(dir, "nested")
	if err := os.Mkdir(subdir, 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(subdir, "data")
	if err := os.WriteFile(file, []byte("unchanged"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(subdir, os.ModeSticky|0o777); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(file, os.ModeSetuid|os.ModeSetgid|0o777); err != nil {
		t.Fatal(err)
	}
	if err := prepare(dir, os.Geteuid(), os.Getegid()); err != nil {
		t.Fatal(err)
	}
	for path, mode := range map[string]os.FileMode{dir: 0o700, subdir: 0o700, file: 0o600} {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if got := info.Mode() & (os.ModePerm | os.ModeSetuid | os.ModeSetgid | os.ModeSticky); got != mode {
			t.Errorf("%s: mode %v, want %v", path, got, mode)
		}
	}
	b, err := os.ReadFile(file)
	if err != nil || string(b) != "unchanged" {
		t.Fatalf("changed file contents: %q, %v", b, err)
	}
}

func TestPrepareRejectsUnsafeEntriesWithoutChangingTarget(t *testing.T) {
	for _, kind := range []string{"symlink-file", "symlink-directory", "symlink-root", "symlink-root-slash", "symlink-parent", "hardlink", "fifo"} {
		t.Run(kind, func(t *testing.T) {
			base, err := filepath.EvalSymlinks(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			dir := filepath.Join(base, "appdata")
			outside := filepath.Join(base, "outside")
			if err := os.Mkdir(outside, 0o755); err != nil {
				t.Fatal(err)
			}
			target := filepath.Join(outside, "target")
			if err := os.WriteFile(target, []byte("outside"), 0o644); err != nil {
				t.Fatal(err)
			}
			if kind == "symlink-root" || kind == "symlink-root-slash" || kind == "symlink-parent" {
				if err := os.Symlink(outside, dir); err != nil {
					t.Fatal(err)
				}
				switch kind {
				case "symlink-root-slash":
					dir += string(filepath.Separator)
				case "symlink-parent":
					dir = filepath.Join(dir, "new-directory")
				}
			} else {
				if err := os.Mkdir(dir, 0o755); err != nil {
					t.Fatal(err)
				}
				path := filepath.Join(dir, "unsafe")
				var err error
				switch kind {
				case "symlink-file":
					err = os.Symlink(target, path)
				case "symlink-directory":
					err = os.Symlink(outside, path)
				case "hardlink":
					err = os.Link(target, path)
				case "fifo":
					err = syscall.Mkfifo(path, 0o600)
				}
				if err != nil {
					t.Fatal(err)
				}
			}
			if err := prepare(dir, os.Geteuid(), os.Getegid()); err == nil {
				t.Fatal("accepted unsafe data directory")
			}
			for path, mode := range map[string]os.FileMode{outside: 0o755, target: 0o644} {
				info, err := os.Stat(path)
				if err != nil {
					t.Fatal(err)
				}
				if info.Mode().Perm() != mode {
					t.Errorf("changed outside permissions of %s: %v", path, info.Mode())
				}
			}
			b, err := os.ReadFile(target)
			if err != nil || string(b) != "outside" {
				t.Fatalf("changed outside file: %q, %v", b, err)
			}
		})
	}
}

func TestPrepareRejectsNonDedicatedDirectory(t *testing.T) {
	for _, dir := range []string{"", "/", "/tmp/.."} {
		if err := prepare(dir, os.Geteuid(), os.Getegid()); err == nil {
			t.Fatalf("accepted unsafe data directory %q", dir)
		}
	}
}
