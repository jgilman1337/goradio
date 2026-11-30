package plugin

import (
	"bytes"
	"encoding/json"
	"fmt"

	lua "github.com/yuin/gopher-lua"
)

// luaToGo converts a Lua value used as a dial default into a Go value.
func luaToGo(value lua.LValue) (any, error) {
	switch item := value.(type) {
	case lua.LString:
		return string(item), nil
	case lua.LNumber:
		return int(item), nil
	case lua.LBool:
		return bool(item), nil
	case *lua.LTable:
		return luaStringList(item)
	default:
		return nil, fmt.Errorf("unsupported value %s", value.Type())
	}
}

// luaStringList reads an array-like table of strings.
func luaStringList(table *lua.LTable) ([]string, error) {
	out := make([]string, 0, table.Len())
	var err error
	table.ForEach(func(key, value lua.LValue) {
		if err != nil {
			return
		}
		// Hash keys are objects, not list items.
		if _, ok := key.(lua.LNumber); !ok {
			return
		}
		text, ok := value.(lua.LString)
		if !ok {
			err = fmt.Errorf("list item is %s", value.Type())
			return
		}
		out = append(out, string(text))
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// goToLua converts a dial value into a Lua value for run(config).
func goToLua(state *lua.LState, value any) lua.LValue {
	switch item := value.(type) {
	case string:
		return lua.LString(item)
	case bool:
		return lua.LBool(item)
	case int:
		return lua.LNumber(float64(item))
	case float64:
		return lua.LNumber(item)
	case float32:
		return lua.LNumber(float64(item))
	case []string:
		table := state.NewTable()
		for i, text := range item {
			table.RawSetInt(i+1, lua.LString(text))
		}
		return table
	default:
		return lua.LNil
	}
}

// jsonToLua decodes a JSON document into Lua tables, arrays, and scalars.
func jsonToLua(state *lua.LState, raw []byte) (lua.LValue, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return lua.LNil, err
	}
	return anyToLua(state, value), nil
}

// anyToLua walks a decoded JSON value.
func anyToLua(state *lua.LState, value any) lua.LValue {
	switch item := value.(type) {
	case nil:
		return lua.LNil
	case bool:
		return lua.LBool(item)
	case string:
		return lua.LString(item)
	case json.Number:
		number, err := item.Float64()
		if err != nil {
			return lua.LString(item.String())
		}
		return lua.LNumber(number)
	case float64:
		return lua.LNumber(item)
	case []any:
		table := state.NewTable()
		for i, child := range item {
			table.RawSetInt(i+1, anyToLua(state, child))
		}
		return table
	case map[string]any:
		table := state.NewTable()
		for key, child := range item {
			table.RawSetString(key, anyToLua(state, child))
		}
		return table
	default:
		return lua.LString(fmt.Sprint(item))
	}
}
