// Licensed under the MIT license which can be found in the LICENSE file.

package util

import (
	"bytes"
	"io"
	"log"
	"strings"
	"sync"
	"testing"
)

func TestSetLogger(t *testing.T) {
	t.Cleanup(func() { SetLogger(nil) })

	var first, second bytes.Buffer

	Log(t, "message %d", 0) // must not panic without a target

	SetLogger(log.New(&first, "", 0))
	Log(t, "message %d", 1)

	SetLogger(log.New(&second, "", 0))
	Log(t, "message %d", 2)

	SetLogger(nil)
	Log(t, "message %d", 3)

	if got := first.String(); strings.Count(got, "message") != 1 || !strings.Contains(got, "message 1") {
		t.Errorf("First logger got %q", got)
	}

	if got := second.String(); strings.Count(got, "message") != 1 || !strings.Contains(got, "message 2") {
		t.Errorf("Second logger got %q", got)
	}
}

// The race detector fails this test if the target is not synchronised.
func TestSetLogger_Concurrent(t *testing.T) {
	t.Cleanup(func() { SetLogger(nil) })

	var wait sync.WaitGroup

	for range 4 {
		wait.Go(func() {
			for i := range 1000 {
				Log(t, "message %d", i)
			}
		})
		wait.Go(func() {
			for range 1000 {
				SetLogger(log.New(io.Discard, "", 0))
				SetLogger(nil)
			}
		})
	}

	wait.Wait()
}
