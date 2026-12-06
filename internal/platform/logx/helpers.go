package logx

import (
	"fmt"
	"runtime/debug"
)

func fmtError(rec any) error {
	return fmt.Errorf("panic: %v", rec)
}

func stackTrace() string {
	return string(debug.Stack())
}
