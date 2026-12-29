// Copyright 2017 Ole Krüger.
// Licensed under the MIT license which can be found in the LICENSE file.

package util

import (
	"fmt"
	"reflect"
	"sync"
	"sync/atomic"
)

// A LogTarget is used to log certain messages. It must support concurrent calls, like log.Logger does.
type LogTarget interface {
	Printf(format string, args ...any)
}

var (
	logTarget     atomic.Pointer[LogTarget]
	longestLogger = 10
	logMutex      sync.Mutex
)

// SetLogger sets the log target for asynchronous and non-critical errors. Nil disables logging, which
// is the default. The target can be changed at any time. The previous one may still receive messages
// that are being logged at that moment.
func SetLogger(target LogTarget) {
	if target == nil {
		logTarget.Store(nil)
	} else {
		logTarget.Store(&target)
	}
}

// Log sends a message to the target that has been set with SetLogger.
func Log(value any, format string, args ...any) {
	target := logTarget.Load()
	if target == nil {
		return
	}

	typ := reflect.TypeOf(value).String()

	logMutex.Lock()
	if len(typ) > longestLogger {
		longestLogger = len(typ)
	}
	lLogger := longestLogger // Local copy for formatting
	logMutex.Unlock()

	(*target).Printf(
		fmt.Sprintf("%%%ds[%%p]: %%s\n", lLogger),
		reflect.TypeOf(value).String(), value, fmt.Sprintf(format, args...),
	)
}
