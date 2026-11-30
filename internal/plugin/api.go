package plugin

import (
	"bytes"
	"net/url"
	"os/exec"
	"time"

	lua "github.com/yuin/gopher-lua"
)

// registerAPI installs the goradio module used by source plugins.
func registerAPI(state *lua.LState, runner *script) {
	mod := state.NewTable()
	state.SetFuncs(mod, map[string]lua.LGFunction{
		"running":        runner.lRunning,
		"sleep":          runner.lSleep,
		"log":            runner.lLog,
		"exec":           runner.lExec,
		"http_get":       runner.lHTTPGet,
		"submit":         runner.lSubmit,
		"ready_count":    runner.lReadyCount,
		"inflight_count": runner.lInflightCount,
		"is_blocked":     runner.lIsBlocked,
		"json_decode":    runner.lJSONDecode,
		"url_escape":     runner.lURLEscape,
		"oldest_cutoff":  runner.lOldestCutoff,
	})
	state.SetGlobal("goradio", mod)
}

// lRunning pushes false after the station asks workers to stop.
func (s *script) lRunning(state *lua.LState) int {
	select {
	case <-s.stop:
		state.Push(lua.LFalse)
	default:
		state.Push(lua.LTrue)
	}
	return 1
}

// lSleep waits for seconds, or returns early when the station stops.
func (s *script) lSleep(state *lua.LState) int {
	seconds := float64(state.CheckNumber(1))
	if seconds < 0 {
		seconds = 0
	}
	timer := time.NewTimer(time.Duration(seconds * float64(time.Second)))
	defer timer.Stop()
	select {
	case <-timer.C:
		state.Push(lua.LTrue)
	case <-s.stop:
		state.Push(lua.LFalse)
	}
	return 1
}

// lLog writes a plugin diagnostic at debug, info, warn, or error.
func (s *script) lLog(state *lua.LState) int {
	level := state.CheckString(1)
	message := state.CheckString(2)
	switch level {
	case "error":
		s.logger.Error(message)
	case "warn":
		s.logger.Warn(message)
	case "debug":
		s.logger.Debug(message)
	default:
		s.logger.Info(message)
	}
	return 0
}

// lExec runs argv and returns a table with code, stdout, and stderr.
func (s *script) lExec(state *lua.LState) int {
	options := state.CheckTable(1)
	argv := stringFieldList(options, "argv")
	if len(argv) == 0 {
		state.RaiseError("exec argv is required")
		return 0
	}
	timeout := time.Duration(lua.LVAsNumber(options.RawGetString("timeout_sec"))) * time.Second
	if timeout <= 0 {
		timeout = 2 * time.Minute
	}
	ctx, cancel := contextWithStop(s.stop, timeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	code := 0
	if err != nil {
		if exit, ok := err.(*exec.ExitError); ok {
			code = exit.ExitCode()
		} else {
			code = -1
			if stderr.Len() == 0 {
				stderr.WriteString(err.Error())
			}
		}
	}
	result := state.NewTable()
	result.RawSetString("code", lua.LNumber(code))
	result.RawSetString("stdout", lua.LString(stdout.String()))
	result.RawSetString("stderr", lua.LString(stderr.String()))
	state.Push(result)
	return 1
}

// lHTTPGet pushes the response body and status code.
func (s *script) lHTTPGet(state *lua.LState) int {
	target := state.CheckString(1)
	body, status, err := httpGet(s.stop, target)
	if err != nil {
		state.RaiseError("http_get: %s", err.Error())
		return 0
	}
	state.Push(lua.LString(string(body)))
	state.Push(lua.LNumber(status))
	return 2
}

// lSubmit starts a background capture. It returns when the processes are running.
func (s *script) lSubmit(state *lua.LState) int {
	table := state.CheckTable(1)
	capture := table.RawGetString("capture")
	captureTable, ok := capture.(*lua.LTable)
	if !ok {
		state.RaiseError("submit capture table is required")
		return 0
	}
	item := submitItem{
		ID:            lua.LVAsString(table.RawGetString("id")),
		Title:         lua.LVAsString(table.RawGetString("title")),
		Artist:        lua.LVAsString(table.RawGetString("artist")),
		Album:         lua.LVAsString(table.RawGetString("album")),
		Genre:         lua.LVAsString(table.RawGetString("genre")),
		Year:          int(lua.LVAsNumber(table.RawGetString("year"))),
		TrackNumber:   int(lua.LVAsNumber(table.RawGetString("track_number"))),
		DurationMS:    int(lua.LVAsNumber(table.RawGetString("duration_ms"))),
		ArtworkURL:    lua.LVAsString(table.RawGetString("artwork_url")),
		ArtworkBase64: lua.LVAsString(table.RawGetString("artwork_base64")),
		Argv:          stringFieldList(captureTable, "argv"),
		Filter:        lua.LVAsString(captureTable.RawGetString("ffmpeg_filter")),
		SampleRate:    int(lua.LVAsNumber(captureTable.RawGetString("sample_rate"))),
	}
	speed, err := luaPlaybackRate(table.RawGetString("playback_speed"))
	if err != nil {
		state.RaiseError("%s", err.Error())
		return 0
	}
	item.PlaybackSpeed = speed
	if err := s.host.submit(item); err != nil {
		state.RaiseError("%s", err.Error())
		return 0
	}
	return 0
}

// lReadyCount pushes items waiting or scheduled, not the one already playing.
func (s *script) lReadyCount(state *lua.LState) int {
	state.Push(lua.LNumber(s.host.ReadyCount()))
	return 1
}

// lInflightCount pushes downloads that are not yet playable.
func (s *script) lInflightCount(state *lua.LState) int {
	state.Push(lua.LNumber(s.host.InflightCount()))
	return 1
}

// lIsBlocked pushes true when id was already submitted this session.
func (s *script) lIsBlocked(state *lua.LState) int {
	state.Push(lua.LBool(s.host.blockedID(state.CheckString(1))))
	return 1
}

// lJSONDecode pushes a Lua value decoded from a JSON string.
func (s *script) lJSONDecode(state *lua.LState) int {
	value, err := jsonToLua(state, []byte(state.CheckString(1)))
	if err != nil {
		state.RaiseError("json_decode: %s", err.Error())
		return 0
	}
	state.Push(value)
	return 1
}

// lURLEscape pushes a query-escaped string.
func (s *script) lURLEscape(state *lua.LState) int {
	state.Push(lua.LString(url.QueryEscape(state.CheckString(1))))
	return 1
}

// lOldestCutoff resolves a date or a duration such as 1w, 1mo, or 1y to YYYYMMDD.
// A nil or empty value allows every date. A second argument is the unix time
// to measure relative ages from.
func (s *script) lOldestCutoff(state *lua.LState) int {
	value := ""
	if state.GetTop() >= 1 && state.Get(1) != lua.LNil {
		value = state.CheckString(1)
	}
	now := time.Now()
	if state.GetTop() >= 2 && state.Get(2).Type() == lua.LTNumber {
		now = time.Unix(int64(lua.LVAsNumber(state.Get(2))), 0)
	}
	cutoff, err := OldestCutoff(value, now)
	if err != nil {
		state.RaiseError("%s", err.Error())
		return 0
	}
	state.Push(lua.LString(cutoff))
	return 1
}

// luaPlaybackRate reads an optional tempo from a submit field.
// Nil plays at normal speed. A non-positive number is rejected.
func luaPlaybackRate(value lua.LValue) (float64, error) {
	if value == nil || value == lua.LNil {
		return 1, nil
	}
	if number, ok := value.(lua.LNumber); ok {
		return parsePlaybackRate(float64(number))
	}
	return parsePlaybackRate(value.String())
}

// stringFieldList reads an array of strings from a table field.
func stringFieldList(table *lua.LTable, key string) []string {
	value := table.RawGetString(key)
	list, ok := value.(*lua.LTable)
	if !ok {
		return nil
	}
	out, err := luaStringList(list)
	if err != nil {
		return nil
	}
	return out
}
