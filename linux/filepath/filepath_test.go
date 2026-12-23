package filepath

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSecureCreateFileWithPathSetsModeAndOwnership(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "etc", "alp")
	path := filepath.Join(dir, "alp.yaml")
	uid, gid := os.Getuid(), os.Getgid()

	if err := SecureCreateFileWithPath(path, "key: test\n", 0640, uid, gid); err != nil {
		t.Fatal(err)
	}

	dirInfo, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := dirInfo.Mode().Perm(); got != 0750 {
		t.Fatalf("directory mode = %04o, want 0750", got)
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0640 {
		t.Fatalf("config mode = %04o, want 0640", got)
	}
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(content) != "key: test\n" {
		t.Fatalf("unexpected config content: %q", content)
	}
}

func TestSecureCreateFileWithPathRefusesSymlink(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "target.yaml")
	if err := os.WriteFile(target, []byte("do not touch\n"), 0600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "alp.yaml")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}

	uid, gid := os.Getuid(), os.Getgid()
	err := SecureCreateFileWithPath(link, "attacker\n", 0640, uid, gid)
	if err == nil {
		t.Fatal("expected symlink target to be refused")
	}

	content, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if string(content) != "do not touch\n" {
		t.Fatalf("symlink target was modified: %q", content)
	}
}

func TestSecureCreateFileWithPathReplacesAtomically(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "alp.yaml")
	uid, gid := os.Getuid(), os.Getgid()

	if err := SecureCreateFileWithPath(path, "first\n", 0640, uid, gid); err != nil {
		t.Fatal(err)
	}
	if err := SecureCreateFileWithPath(path, "second\n", 0640, uid, gid); err != nil {
		t.Fatal(err)
	}

	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(content) != "second\n" {
		t.Fatalf("unexpected config content: %q", content)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.Name() != "alp.yaml" {
			t.Fatalf("temporary file was left behind: %s", entry.Name())
		}
	}
}
