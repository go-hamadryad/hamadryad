package cobra

import (
	"testing"
	"time"
)

// An unknown flag has no completion function, and finding that out takes no
// lock: it must answer while a writer holds flagCompletionMutex. Upstream
// returns before the lock for the same reason, so a registration in progress
// never stalls a lookup of a name that cannot be registered.
func TestGetFlagCompletionFuncTakesNoLockForAnUnknownFlag(t *testing.T) {
	c := &Command{Use: "x"}
	flagCompletionMutex.Lock()
	released := false
	defer func() {
		if !released {
			flagCompletionMutex.Unlock()
		}
	}()
	done := make(chan bool, 1)
	go func() {
		f, ok := c.GetFlagCompletionFunc("nope")
		done <- f == nil && !ok
	}()
	select {
	case clean := <-done:
		if !clean {
			t.Error("an unknown flag returned a function or true")
		}
	case <-time.After(10 * time.Second):
		t.Error("an unknown flag waited for flagCompletionMutex")
	}
	flagCompletionMutex.Unlock()
	released = true
}
