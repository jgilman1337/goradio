package plugin

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	lua "github.com/yuin/gopher-lua"
)

const (
	// dialString is a single text value.
	dialString = "string"
	// dialBool is a true or false value.
	dialBool = "bool"
	// dialInt is a whole number.
	dialInt = "int"
	// dialStringList is an ordered list of strings.
	dialStringList = "string_list"
	// dialRate is a playback tempo such as 1.25 or 1.25x.
	dialRate = "rate"
)

// dial is one configuration field declared by a script.
type dial struct {
	// Key is the YAML name under the script.
	Key string
	// Type is string, bool, int, string_list, or rate.
	Type string
	// Required rejects a missing or empty value after defaults.
	Required bool
	// Default is used when the manifest omits Key. Nil means no default.
	Default any
}

// Validate checks every Lua script in dir against dials and returns an error
// when a dial is missing, unknown, or the wrong type. An empty dir means the
// station has no plugins.
func Validate(dir string, plugins map[string]map[string]any) error {
	if dir == "" {
		// Plugins are optional. A dial map without a folder cannot be loaded.
		if len(plugins) > 0 {
			return fmt.Errorf("plugin: plugins is set but plugins_dir is empty")
		}
		return nil
	}

	info, err := os.Stat(dir)
	if err != nil {
		return fmt.Errorf("plugin: plugins dir: %w", err)
	}
	// A file path would make ReadDir fail later with a less clear message.
	if !info.IsDir() {
		return fmt.Errorf("plugin: plugins dir %q is not a directory", dir)
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("plugin: read plugins dir: %w", err)
	}

	found := make(map[string]struct{})
	for _, entry := range entries {
		// Directories and non-Lua files are station data, not plugins.
		if entry.IsDir() || !strings.HasSuffix(strings.ToLower(entry.Name()), ".lua") {
			continue
		}
		name := strings.TrimSuffix(entry.Name(), filepath.Ext(entry.Name()))
		found[name] = struct{}{}
		if err := validateScript(filepath.Join(dir, entry.Name()), plugins[name]); err != nil {
			return fmt.Errorf("plugin: %s: %w", name, err)
		}
	}
	if len(found) == 0 {
		return fmt.Errorf("plugin: no Lua scripts in %q", dir)
	}
	for name := range plugins {
		// A dial block with no script would never run, so fail at startup.
		if _, ok := found[name]; !ok {
			return fmt.Errorf("plugin: %s has dials but no %s.lua", name, name)
		}
	}
	return nil
}

// validateScript loads dials() and checks config against that schema.
func validateScript(path string, config map[string]any) error {
	state := lua.NewState()
	defer state.Close()
	if err := state.DoFile(path); err != nil {
		return err
	}
	dials, err := callDials(state)
	if err != nil {
		return err
	}
	_, err = applyDials(dials, config)
	return err
}

// callDials executes dials() and reads the returned schema table.
func callDials(state *lua.LState) ([]dial, error) {
	fn := state.GetGlobal("dials")
	if fn.Type() != lua.LTFunction {
		return nil, fmt.Errorf("dials() is missing")
	}
	if err := state.CallByParam(lua.P{Fn: fn, NRet: 1, Protect: true}); err != nil {
		return nil, err
	}
	table, ok := state.Get(-1).(*lua.LTable)
	state.Pop(1)
	if !ok {
		return nil, fmt.Errorf("dials() must return a table")
	}

	var dials []dial
	var parseErr error
	table.ForEach(func(_, value lua.LValue) {
		if parseErr != nil {
			return
		}
		entry, ok := value.(*lua.LTable)
		if !ok {
			parseErr = fmt.Errorf("each dial must be a table")
			return
		}
		item := dial{
			Key:      lua.LVAsString(entry.RawGetString("key")),
			Type:     lua.LVAsString(entry.RawGetString("type")),
			Required: lua.LVAsBool(entry.RawGetString("required")),
		}
		if item.Key == "" {
			parseErr = fmt.Errorf("dial key is required")
			return
		}
		switch item.Type {
		case dialString, dialBool, dialInt, dialStringList, dialRate:
		default:
			parseErr = fmt.Errorf("dial %q has unknown type %q", item.Key, item.Type)
			return
		}
		def := entry.RawGetString("default")
		if def.Type() != lua.LTNil {
			converted, err := luaToGo(def)
			if err != nil {
				parseErr = fmt.Errorf("dial %q default: %w", item.Key, err)
				return
			}
			item.Default = converted
		}
		dials = append(dials, item)
	})
	if parseErr != nil {
		return nil, parseErr
	}
	return dials, nil
}

// applyDials fills defaults and checks types. The returned map is what run()
// receives.
func applyDials(dials []dial, config map[string]any) (map[string]any, error) {
	if config == nil {
		config = map[string]any{}
	}
	known := make(map[string]dial, len(dials))
	for _, item := range dials {
		known[item.Key] = item
	}
	for key := range config {
		// A typo would otherwise be ignored and the station would use a default.
		if _, ok := known[key]; !ok {
			return nil, fmt.Errorf("unknown dial %q", key)
		}
	}

	applied := make(map[string]any, len(dials))
	for _, item := range dials {
		value, ok := config[item.Key]
		if !ok {
			value = item.Default
		}
		normalized, err := normalizeDial(item, value)
		if err != nil {
			return nil, err
		}
		applied[item.Key] = normalized
	}
	return applied, nil
}

// normalizeDial checks value against item.Type and rejects empty required dials.
func normalizeDial(item dial, value any) (any, error) {
	if value == nil {
		if item.Required {
			return nil, fmt.Errorf("dial %q is required", item.Key)
		}
		// Optional dials with no default become the zero value for the type.
		switch item.Type {
		case dialString:
			return "", nil
		case dialBool:
			return false, nil
		case dialInt:
			return 0, nil
		case dialStringList:
			return []string{}, nil
		case dialRate:
			// An omitted tempo plays the plugin item at normal speed.
			return float64(1), nil
		default:
			return nil, fmt.Errorf("dial %q has unknown type %q", item.Key, item.Type)
		}
	}

	switch item.Type {
	case dialString:
		text, ok := value.(string)
		if !ok {
			return nil, fmt.Errorf("dial %q must be a string", item.Key)
		}
		if item.Required && strings.TrimSpace(text) == "" {
			return nil, fmt.Errorf("dial %q is required", item.Key)
		}
		return text, nil
	case dialBool:
		flag, ok := value.(bool)
		if !ok {
			return nil, fmt.Errorf("dial %q must be a bool", item.Key)
		}
		return flag, nil
	case dialInt:
		number, err := asInt(value)
		if err != nil {
			return nil, fmt.Errorf("dial %q must be an int", item.Key)
		}
		return number, nil
	case dialStringList:
		list, err := asStringList(value)
		if err != nil {
			return nil, fmt.Errorf("dial %q must be a list of strings", item.Key)
		}
		if item.Required && len(list) == 0 {
			return nil, fmt.Errorf("dial %q is required", item.Key)
		}
		return list, nil
	case dialRate:
		rate, err := parsePlaybackRate(value)
		if err != nil {
			return nil, fmt.Errorf("dial %q %w", item.Key, err)
		}
		return rate, nil
	default:
		return nil, fmt.Errorf("dial %q has unknown type %q", item.Key, item.Type)
	}
}

// parsePlaybackRate reads a tempo from a string such as 1.25x or from a number.
// Empty means 1. The rate must be positive.
func parsePlaybackRate(value any) (float64, error) {
	if value == nil {
		return 1, nil
	}
	var parsed float64
	switch item := value.(type) {
	case string:
		text := strings.TrimSpace(strings.ToLower(item))
		text = strings.TrimSuffix(text, "x")
		if text == "" {
			return 1, nil
		}
		number, err := strconv.ParseFloat(text, 64)
		if err != nil || number <= 0 {
			return 0, fmt.Errorf("must be a positive rate such as 1.25x")
		}
		parsed = number
	case float64:
		parsed = item
	case float32:
		parsed = float64(item)
	case int:
		parsed = float64(item)
	case int64:
		parsed = float64(item)
	case uint64:
		parsed = float64(item)
	default:
		return 0, fmt.Errorf("must be a positive rate such as 1.25x")
	}
	if parsed <= 0 {
		return 0, fmt.Errorf("must be a positive rate such as 1.25x")
	}
	return parsed, nil
}

// asInt accepts whole numbers from YAML, JSON, and Lua.
func asInt(value any) (int, error) {
	switch number := value.(type) {
	case int:
		return number, nil
	case int64:
		return int(number), nil
	case uint64:
		return int(number), nil
	case float64:
		if number != float64(int(number)) {
			return 0, fmt.Errorf("not a whole number")
		}
		return int(number), nil
	case float32:
		if number != float32(int(number)) {
			return 0, fmt.Errorf("not a whole number")
		}
		return int(number), nil
	default:
		return 0, fmt.Errorf("not a number")
	}
}

// asStringList accepts a YAML sequence or a Go string slice.
func asStringList(value any) ([]string, error) {
	switch list := value.(type) {
	case []string:
		return append([]string(nil), list...), nil
	case []any:
		out := make([]string, 0, len(list))
		for _, item := range list {
			text, ok := item.(string)
			if !ok {
				return nil, fmt.Errorf("item %v is not a string", item)
			}
			out = append(out, text)
		}
		return out, nil
	default:
		return nil, fmt.Errorf("not a list")
	}
}
