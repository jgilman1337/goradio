package fixture

import "runtime"

// runtimeCallerFile returns the path of this package's source file.
func runtimeCallerFile() (string, bool) {
	_, file, _, ok := runtime.Caller(0)
	return file, ok
}