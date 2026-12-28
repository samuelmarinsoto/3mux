package main

// FIXME: we should panic less often!

import (
	"errors"
	"fmt"
	"io/ioutil"
	"log"
	"os"
	"os/user"
	"path/filepath"
	"reflect"
	"strings"

	"github.com/BurntSushi/toml"
	"github.com/BurntSushi/xdg"
	"github.com/aaronjanse/3mux/wm"
)

type UserConfig struct {
	General *CompiledConfigGeneral
	Keys    map[string][]string               `toml:"keys"`
	Modes   map[string]map[string]interface{} `toml:"modes"`
}

type CompiledConfig struct {
	modeStarters map[string]string // key -> mode name
	isSticky     map[string]bool

	normalBindings map[string]func(*wm.Universe)
	modeBindings   map[string]map[string]func(*wm.Universe)

	generalSettings *CompiledConfigGeneral
	defaultLayout   wm.Layout
}

type CompiledConfigGeneral struct {
	EnableHelpBar   bool   `toml:"enable-help-bar"`
	EnableStatusBar bool   `toml:"enable-status-bar"`
	Layout          string `toml:"layout"`
}

func loadOrGenerateConfig() (*CompiledConfig, error) {
	var userTOML string
	firstRun := false

	xdgConfigPath, err := xdg.Paths{XDGSuffix: "3mux"}.ConfigFile("config.toml")
	if err != nil {
		firstRun = true

		usr, err := user.Current()
		if err != nil {
			return nil, fmt.Errorf("Failed to get current user: %s", err)
		}
		dirPath := filepath.Join(usr.HomeDir, ".config", "3mux")
		os.MkdirAll(dirPath, os.ModePerm)

		configPath := filepath.Join(dirPath, "config.toml")
		if _, err := os.Stat(configPath); err != nil {
			if os.IsNotExist(err) {
				userTOML = defaultConfig
				ioutil.WriteFile(configPath, []byte(defaultConfig), 0664)
			} else {
				return nil, fmt.Errorf("Failed to read config at `%s`: %s", configPath, err)
			}
		} else {
			return nil, fmt.Errorf("Found in home but not XDG? %s", err)
		}
	} else {
		data, err := ioutil.ReadFile(xdgConfigPath)
		if err != nil {
			return nil, fmt.Errorf("Failed to read config at `%s`: %s", xdgConfigPath, err)
		}
		userTOML = string(data)
	}

	conf := new(UserConfig)
	conf.General = new(CompiledConfigGeneral)

	if _, err := toml.Decode(userTOML, &conf); err != nil {
		return nil, fmt.Errorf("Failed to parse config TOML: %s", err)
	}

	defaults := new(UserConfig)
	defaults.General = new(CompiledConfigGeneral)
	if _, err := toml.Decode(defaultConfig, &defaults); err != nil {
		return nil, fmt.Errorf("Failed to parse default config TOML: %s", err)
	}
	mergeConfigDefaults(conf, defaults)

	conf.General.EnableHelpBar = conf.General.EnableHelpBar || firstRun

	return compileConfig(conf)
}

func configKeysFromValue(v interface{}) []string {
	switch x := v.(type) {
	case []string:
		return x
	case []interface{}:
		out := make([]string, 0, len(x))
		for _, item := range x {
			if s, ok := item.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

func mergeConfigDefaults(user, defaults *UserConfig) {
	if user.Keys == nil {
		user.Keys = map[string][]string{}
	}
	usedKeys := map[string]bool{}
	for _, keys := range user.Keys {
		for _, key := range keys {
			usedKeys[strings.ToLower(key)] = true
		}
	}
	for action, keys := range defaults.Keys {
		if _, exists := user.Keys[action]; exists {
			continue
		}
		filtered := []string{}
		for _, key := range keys {
			lower := strings.ToLower(key)
			if usedKeys[lower] {
				continue
			}
			usedKeys[lower] = true
			filtered = append(filtered, key)
		}
		if len(filtered) > 0 {
			user.Keys[action] = filtered
		}
	}

	if user.Modes == nil {
		user.Modes = map[string]map[string]interface{}{}
	}
	for modeName, mode := range user.Modes {
		defaultMode, ok := defaults.Modes[modeName]
		if !ok {
			continue
		}
		usedModeKeys := map[string]bool{}
		for action, value := range mode {
			if action == "mode-start" || action == "mode-sticky" {
				continue
			}
			for _, key := range configKeysFromValue(value) {
				usedModeKeys[strings.ToLower(key)] = true
			}
		}
		for action, value := range defaultMode {
			if action == "mode-start" || action == "mode-sticky" {
				continue
			}
			if _, exists := mode[action]; exists {
				continue
			}
			filtered := []string{}
			for _, key := range configKeysFromValue(value) {
				lower := strings.ToLower(key)
				if usedModeKeys[lower] {
					continue
				}
				usedModeKeys[lower] = true
				filtered = append(filtered, key)
			}
			if len(filtered) > 0 {
				arr := make([]interface{}, len(filtered))
				for i, key := range filtered {
					arr[i] = key
				}
				mode[action] = arr
			}
		}
	}
}

func compileConfig(user *UserConfig) (*CompiledConfig, error) {
	conf := &CompiledConfig{
		modeStarters:   map[string]string{},
		isSticky:       map[string]bool{},
		normalBindings: map[string]func(*wm.Universe){},
		modeBindings:   map[string]map[string]func(*wm.Universe){},
	}
	for modeName, mode := range user.Modes {
		sticky, ok := mode["mode-sticky"]
		if ok {
			delete(mode, "mode-sticky")
		} else {
			sticky = false
		}
		conf.isSticky[modeName] = sticky.(bool)

		if starters, ok := mode["mode-start"]; ok {
			switch x := starters.(type) {
			case []interface{}:
				for _, starter := range x {
					starter := strings.ToLower(starter.(string))
					conf.modeStarters[starter] = modeName
				}
			default:
				return nil, fmt.Errorf("Expected []string: %+v (%s)", x, reflect.TypeOf(x))
			}
			delete(mode, "mode-start")
		} else {
			return nil, fmt.Errorf("Could not find starter for mode %s", modeName)
		}

		mode := castMapInterface(mode)
		conf.modeBindings[modeName] = compileBindings(mode)
	}

	conf.normalBindings = compileBindings(user.Keys)

	conf.generalSettings = user.General
	layout, err := wm.ParseLayout(user.General.Layout)
	if err != nil {
		return nil, err
	}
	conf.defaultLayout = layout

	return conf, nil
}

func castMapInterface(source map[string]interface{}) map[string][]string {
	out := map[string][]string{}
	for k, v := range source {
		switch x := v.(type) {
		case []interface{}:
			tmp := []string{}
			for _, abc := range x {
				tmp = append(tmp, abc.(string))
			}
			out[k] = tmp
		default:
			log.Println("Could not cast config", k, v)
		}
	}
	return out
}

func compileBindings(sourceBindings map[string][]string) map[string]func(*wm.Universe) {
	compiledBindings := map[string]func(*wm.Universe){}
	for funcName, keyCodes := range sourceBindings {
		fn, ok := wm.FuncNames[funcName]
		if !ok {
			panic(errors.New("Incorrect keybinding: " + funcName))
		}
		for _, keyCode := range keyCodes {
			compiledBindings[strings.ToLower(keyCode)] = fn
		}
	}

	return compiledBindings
}

var mode = ""

func seiveConfigEvents(config *CompiledConfig, u *wm.Universe, human string) bool {
	hu := strings.ToLower(human)
	if mode == "" {
		for key, theMode := range config.modeStarters {
			if hu == key {
				mode = theMode
				return true
			}
		}

		if fn, ok := config.normalBindings[hu]; ok {
			fn(u)
			return true
		}
	} else {
		bindings := config.modeBindings[mode]

		if !config.isSticky[mode] {
			mode = ""
		}

		if fn, ok := bindings[hu]; ok {
			fn(u)
			return true
		}

		mode = ""
	}
	return false
}

const defaultConfig = `[general]

enable-help-bar = false
enable-status-bar = true
# Supported layouts: i3 (default), dwindle, bsp
layout = 'i3'

[keys]

new-workspace  = ['Alt+Enter']
new-pane  = ['Alt+N']
kill-pane = ['Alt+Shift+Q']
kill-workspace = ['Alt+Shift+W']

next-workspace = ['Alt+]']
prev-workspace = ['Alt+[']

move-workspace-left  = ['Alt+{']
move-workspace-right = ['Alt+}']

select-workspace-1 = ['Alt+1']
select-workspace-2 = ['Alt+2']
select-workspace-3 = ['Alt+3']
select-workspace-4 = ['Alt+4']
select-workspace-5 = ['Alt+5']
select-workspace-6 = ['Alt+6']
select-workspace-7 = ['Alt+7']
select-workspace-8 = ['Alt+8']
select-workspace-9 = ['Alt+9']

move-pane-to-new-workspace = ['Alt+Shift+N']
move-pane-to-workspace = ['Alt+Shift+M']
promote-panes = ['Alt+W']

toggle-fullscreen = ['Alt+Shift+F']
toggle-search = ['Alt+/']
cycle-layout = ['Alt+T']

hide-help-bar = ['Alt+\']

move-pane-up    = ['Alt+Shift+Up',    'Alt+Shift+K']
move-pane-down  = ['Alt+Shift+Down',  'Alt+Shift+J']
move-pane-left  = ['Alt+Shift+Left',  'Alt+Shift+H']
move-pane-right = ['Alt+Shift+Right', 'Alt+Shift+L']

move-selection-up    = ['Alt+Up',    'Alt+K']
move-selection-down  = ['Alt+Down',  'Alt+J']
move-selection-left  = ['Alt+Left',  'Alt+H']
move-selection-right = ['Alt+Right', 'Alt+L']

# NAME has no meaning apart from what may be displayed in a status bar
# [modes.NAME]
# mode-start = ['KEYCODE'] # type KEYCODE to start this mode
# mode-sticky = STICKY
# # if STICKY:
# #   stay in this mode until we see an unrecognized key
# # else:
# #   exit this mode after the first keypress
#
# # do ACTION when we see KEYCODE while in this mode
# ACTION = ['KEYCODE']
# ACTION = ['KEYCODE']
# ACTION = ['KEYCODE']
# ...

[modes.resize]
mode-start  = ['Alt+R']
mode-sticky = true

resize-up    = ['Up',    'j']
resize-down  = ['Down',  'k']
resize-left  = ['Left',  'h']
resize-right = ['Right', 'l']

[modes.tmux]
mode-start  = ['Ctrl+B']
mode-sticky = false

split-pane-vert  = ['%']
split-pane-horiz = ['"']
move-pane-left   = ['{']
move-pane-right  = ['}']

new-workspace  = ['c']
next-workspace = ['n']
prev-workspace = ['p']
kill-workspace = ['&']
cycle-layout   = [' ']

select-workspace-1 = ['1']
select-workspace-2 = ['2']
select-workspace-3 = ['3']
select-workspace-4 = ['4']
select-workspace-5 = ['5']
select-workspace-6 = ['6']
select-workspace-7 = ['7']
select-workspace-8 = ['8']
select-workspace-9 = ['9']

# [modes.screen]
# mode-start  = ['Ctrl+A']
# mode-sticky = false
# 
# split-pane-vert  = ['S']
# split-pane-horiz = ['|']
# cycle-selection-forward = ['Tab']
`
