// Command scriobh-desktop is the desktop app: one window on the Scríobh server it starts on this computer
// (desktop/shell/app). Built with -tags production for a release; a development build adds -tags dev, which gives it
// the switches the smoke script drives it with.
package main

import (
	"os"

	"github.com/crueber/scriobh/desktop/shell/app"
)

func main() {
	os.Exit(app.Run())
}
