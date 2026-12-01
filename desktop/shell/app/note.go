package app

import (
	"fmt"
	"os"
	"sync"
)

var noteMu sync.Mutex

// note writes one line on standard error in a development build, so a run can be followed (and the smoke script can
// check it) without a debugger. A release build prints nothing. Callers never pass an address with a query, a token or
// a key.
func note(format string, args ...any) {
	if !devBuild {
		return
	}
	noteMu.Lock()
	defer noteMu.Unlock()
	fmt.Fprintf(os.Stderr, "shell: "+format+"\n", args...)
}
