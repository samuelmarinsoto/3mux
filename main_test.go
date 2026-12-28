package main

import (
	"io/ioutil"
	"os"
	"path/filepath"
	"testing"
)

func setupTestSessions(t *testing.T) string {
	t.Helper()
	old := threemuxDir
	dir := t.TempDir()
	threemuxDir = dir
	t.Cleanup(func() { threemuxDir = old })
	return dir
}

func writeTestSession(t *testing.T, dir, uuid, name string) {
	t.Helper()
	sessionDir := filepath.Join(dir, uuid)
	if err := os.MkdirAll(sessionDir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := ioutil.WriteFile(filepath.Join(sessionDir, "name"), []byte(name), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestLowestFreeSessionName(t *testing.T) {
	dir := setupTestSessions(t)

	name, err := lowestFreeSessionName()
	if err != nil || name != "0" {
		t.Fatalf("empty dir: got %q, %v", name, err)
	}

	writeTestSession(t, dir, "uuid-a", "0")
	writeTestSession(t, dir, "uuid-b", "2")
	writeTestSession(t, dir, "uuid-c", "foo")
	name, err = lowestFreeSessionName()
	if err != nil || name != "1" {
		t.Fatalf("with 0,2,foo: got %q, %v", name, err)
	}

	writeTestSession(t, dir, "uuid-d", "1")
	name, err = lowestFreeSessionName()
	if err != nil || name != "3" {
		t.Fatalf("with 0,1,2: got %q, %v", name, err)
	}
}

func TestRenameSession(t *testing.T) {
	dir := setupTestSessions(t)
	writeTestSession(t, dir, "uuid-a", "old")
	writeTestSession(t, dir, "uuid-b", "other")

	if err := renameSession("missing", "x"); err == nil {
		t.Fatal("expected error for missing session")
	}
	if err := renameSession("old", "other"); err == nil {
		t.Fatal("expected error for duplicate name")
	}
	if err := renameSession("old", "   "); err == nil {
		t.Fatal("expected error for empty name")
	}
	if err := renameSession("old", "old"); err != nil {
		t.Fatalf("same-name rename should be a no-op: %v", err)
	}

	if err := renameSession("old", " new "); err != nil {
		t.Fatalf("rename failed: %v", err)
	}
	if _, found, err := findSession("old"); err != nil || found {
		t.Fatalf("old name still resolves: found=%v err=%v", found, err)
	}
	info, found, err := findSession("new")
	if err != nil || !found {
		t.Fatalf("new name not found: found=%v err=%v", found, err)
	}
	raw, err := ioutil.ReadFile(filepath.Join(info.path, "name"))
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != "new" {
		t.Fatalf("name file = %q", string(raw))
	}
	if _, err := os.Stat(filepath.Join(info.path, "name.tmp")); !os.IsNotExist(err) {
		t.Fatalf("temp name file should not remain: %v", err)
	}
}
