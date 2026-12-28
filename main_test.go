package main

import (
	"io/ioutil"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/aaronjanse/3mux/wm"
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

func TestDefaultConfigAndInvalidLayout(t *testing.T) {
	tmp := t.TempDir()
	oldXDG, hadXDG := os.LookupEnv("XDG_CONFIG_HOME")
	if err := os.Setenv("XDG_CONFIG_HOME", tmp); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if hadXDG {
			os.Setenv("XDG_CONFIG_HOME", oldXDG)
		} else {
			os.Unsetenv("XDG_CONFIG_HOME")
		}
	})
	dir := filepath.Join(tmp, "3mux")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	cfgPath := filepath.Join(dir, "config.toml")
	if err := ioutil.WriteFile(cfgPath, []byte(defaultConfig), 0600); err != nil {
		t.Fatal(err)
	}
	conf, err := loadOrGenerateConfig()
	if err != nil {
		t.Fatalf("default config should parse: %v", err)
	}
	if conf.defaultLayout.String() != "i3" {
		t.Fatalf("default layout = %v", conf.defaultLayout)
	}
	for _, name := range []string{"cycle-layout", "new-workspace", "select-workspace-1"} {
		if _, ok := conf.normalBindings["alt+t"]; !ok && name == "cycle-layout" {
			t.Fatalf("missing default binding for %s", name)
		}
	}
	if err := ioutil.WriteFile(cfgPath, []byte("[general]\nlayout = 'bogus'\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadOrGenerateConfig(); err == nil {
		t.Fatal("expected error for invalid layout")
	}
}

func loadConfigFromEnv(t *testing.T, content string) (*CompiledConfig, error) {
	t.Helper()
	tmp := t.TempDir()
	oldXDG, hadXDG := os.LookupEnv("XDG_CONFIG_HOME")
	if err := os.Setenv("XDG_CONFIG_HOME", tmp); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if hadXDG {
			os.Setenv("XDG_CONFIG_HOME", oldXDG)
		} else {
			os.Unsetenv("XDG_CONFIG_HOME")
		}
	})
	dir := filepath.Join(tmp, "3mux")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := ioutil.WriteFile(filepath.Join(dir, "config.toml"), []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	return loadOrGenerateConfig()
}

func sameFunc(a, b func(*wm.Universe)) bool {
	return reflect.ValueOf(a).Pointer() == reflect.ValueOf(b).Pointer()
}

func TestConfigMergesNewDefaultBindings(t *testing.T) {
	conf, err := loadConfigFromEnv(t, "[general]\nenable-status-bar = true\n\n[keys]\nnew-pane = ['Alt+N', 'Alt+Enter']\n")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := conf.normalBindings["alt+t"]; !ok {
		t.Fatal("existing config missing cycle-layout should receive default Alt+T")
	}
	if fn, ok := conf.normalBindings["alt+enter"]; !ok || !sameFunc(fn, wm.FuncNames["new-pane"]) {
		t.Fatal("legacy new-pane Alt+Enter binding should not be stolen by default new-workspace")
	}
	if _, ok := conf.modeBindings["tmux"]; ok {
		t.Fatal("tmux mode should not be added to configs that do not define it")
	}
}

func TestConfigMergesModeDefaultsAndRespectsExplicitDisable(t *testing.T) {
	conf, err := loadConfigFromEnv(t, `[general]
layout = 'dwindle'

[keys]
new-pane = ['Alt+N']
cycle-layout = []

[modes.tmux]
mode-start = ['Ctrl+B']
mode-sticky = false
split-pane-vert = ['%']
`)
	if err != nil {
		t.Fatal(err)
	}
	if conf.defaultLayout != wm.LayoutDwindle {
		t.Fatalf("layout = %v", conf.defaultLayout)
	}
	if _, ok := conf.normalBindings["alt+t"]; ok {
		t.Fatal("explicit empty cycle-layout should stay unbound")
	}
	if _, ok := conf.normalBindings["alt+n"]; !ok {
		t.Fatal("legacy new-pane binding missing")
	}
	tmux := conf.modeBindings["tmux"]
	if _, ok := tmux["c"]; !ok {
		t.Fatal("existing tmux mode should receive new default workspace binding c")
	}
	if _, ok := tmux["1"]; !ok {
		t.Fatal("existing tmux mode should receive select-workspace digits")
	}
	if fn, ok := tmux["%"]; !ok || !sameFunc(fn, wm.FuncNames["split-pane-vert"]) {
		t.Fatal("existing tmux binding % should be preserved")
	}
}
