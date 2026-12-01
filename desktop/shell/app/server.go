package app

import (
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/crueber/scriobh/desktop/shell/datadir"
	"github.com/crueber/scriobh/desktop/shell/dialogs"
	"github.com/crueber/scriobh/desktop/shell/keychain"
	"github.com/crueber/scriobh/desktop/shell/launch"
)

// startInBackground starts the server on a goroutine of its own, counted so that a quit can wait for it.
func (sh *shell) startInBackground() {
	// Counted under the lock that a quit takes to say it is quitting, so a quit either sees this start and waits for
	// it, or this start sees the quit and does not happen.
	sh.mu.Lock()
	if sh.phase == quitting {
		sh.mu.Unlock()
		return
	}
	sh.starter.Add(1)
	sh.mu.Unlock()
	go func() {
		defer sh.starter.Done()
		sh.startServer()
	}()
}

// startServer starts the server, gives the window its address, and says what went wrong when it cannot.
func (sh *shell) startServer() {
	sh.mu.Lock()
	if sh.phase == quitting || sh.server != nil {
		sh.mu.Unlock()
		return
	}
	sh.phase = starting
	sh.port = 0
	sh.mu.Unlock()

	program := sh.opts.Sidecar
	if program == "" {
		program = sidecarPath()
	}
	if fi, err := os.Stat(program); err != nil || !fi.Mode().IsRegular() {
		sh.fail("missing", "")
		return
	}
	token, err := launch.NewToken()
	if err != nil {
		sh.fail("start", "The operating system gave no random numbers for the launch token.")
		return
	}

	// What is in the data folder, looked at before anything is started or the keychain is asked. A folder that cannot
	// be looked at is an error, not a first run. Without a known data directory nothing can be said about what is
	// already there, so the keychain is left alone and the server uses its key file.
	dataDir, known := sh.dataDir()
	var resolved *keychain.Resolved
	if known {
		state := datadir.StateOf(dataDir)
		switch {
		case sh.opts.KeychainService != "":
			r := keychain.Resolve(keychain.New(sh.opts.KeychainService), state, keychain.GenerateKey)
			resolved = &r
		case state == datadir.Unreadable:
			r := keychain.Stop(keychain.DataFolderUnreadable)
			resolved = &r
		}
	}
	notice := keychain.None
	if resolved != nil {
		notice = resolved.Notice
	}
	// The server makes a key file of its own when it is given no key and finds none. Where that would put a second key
	// over an install that has data, nothing is started: the question says why, and Restart tries again.
	switch notice {
	case keychain.KeychainBlocksStart:
		sh.fail("keychain", "")
		return
	case keychain.DataFolderUnreadable:
		sh.fail("datafolder", dataDir)
		return
	}

	cfg := launch.NewConfig(program, token)
	if resolved != nil {
		cfg.SecretKey = resolved.Key
	}
	cfg.DataDir = sh.opts.DataDir
	cfg.EchoStderr = devBuild
	srv, err := launch.Spawn(cfg)
	if err != nil {
		var le *launch.Error
		if !errors.As(err, &le) {
			sh.fail("start", "")
			return
		}
		switch le.Kind {
		case launch.AlreadyRunning:
			// Another Scríobh server holds the data folder and it is not one this app started (a second copy of the app
			// is stopped earlier, by the single-instance check, and brings the first to the front).
			sh.mu.Lock()
			sh.phase = quitting
			sh.mu.Unlock()
			sh.dialogs.InfoThen("Scríobh is already running",
				"Another Scríobh is using the data folder on this computer. Use that one, or quit it and open Scríobh again.",
				func() { sh.app.Quit() })
		case launch.CannotStart:
			sh.fail("missing", "")
		case launch.Timeout:
			sh.fail("timeout", le.Tail)
		case launch.NotTheServer:
			sh.fail("notserver", le.Tail)
		default:
			sh.fail("start", launch.ExitedText(le.Status, le.Tail))
		}
		return
	}

	// The last look at the server before the window is sent its launch token: it has to be alive, and what answers at
	// the port has to prove, to a fresh challenge, that it holds the token.
	start, looked := srv.StartURL(token)
	sh.mu.Lock()
	if sh.phase == quitting {
		sh.mu.Unlock()
		// Asked to quit while it was starting: it is asked to stop, not killed in the middle of its migrations.
		note("server stopped: %s", srv.Shutdown(launch.ShutdownGrace))
		srv.Close()
		return
	}
	if looked != nil {
		// Nothing was sent to the port. A server that is still there is stopped before the error is shown, and not
		// while the shell's state is locked.
		sh.mu.Unlock()
		tail := srv.TailText()
		kind, text := launch.RefusalText(looked, tail)
		if !errors.Is(looked, launch.ErrGone) {
			srv.Shutdown(launch.ShutdownGrace)
		}
		srv.Close()
		sh.fail(kind, text)
		return
	}
	sh.server = srv
	sh.port = srv.Port
	sh.phase = running
	sh.zoom = 1
	sh.mu.Unlock()
	note("server ready on port %d", srv.Port)

	if !sh.showWindow(start) {
		sh.fail("start", "The window could not be opened.")
		return
	}
	if n := notice; n != keychain.None {
		sh.tellOnce(n)
	}
	sh.mu.Lock()
	pending := sh.pending
	sh.pending = nil
	sh.mu.Unlock()
	if pending != nil {
		sh.open(*pending)
	}
	// The window is up: the update feature may now ask its one question and start its schedule (off this goroutine).
	sh.updater.WindowIsUp()
}

// watch notices a server that stopped by itself and says so, instead of leaving a window that loads nothing.
func (sh *shell) watch() {
	for {
		time.Sleep(200 * time.Millisecond)
		sh.mu.Lock()
		if sh.phase == quitting {
			sh.mu.Unlock()
			return
		}
		var died *launch.Running
		var status launch.ExitStatus
		if sh.phase == running && sh.server != nil {
			if st, exited := sh.server.TryExit(); exited {
				died, status = sh.server, st
				sh.server = nil
				sh.port = 0
				sh.phase = failed
			}
		}
		sh.mu.Unlock()
		if died != nil {
			// Give the readers a moment to collect the last lines.
			time.Sleep(100 * time.Millisecond)
			tail := died.TailText()
			died.Close()
			note("the server stopped by itself")
			sh.showError("stopped", launch.ExitedText(status, tail))
		}
	}
}

// fail says the server is not running and why, and leaves Restart and Quit to the person.
func (sh *shell) fail(kind, tail string) {
	sh.mu.Lock()
	if sh.phase == quitting {
		sh.mu.Unlock()
		return
	}
	sh.phase = failed
	sh.port = 0
	srv := sh.server
	sh.server = nil
	sh.mu.Unlock()
	// A server that is still up (the window could not be opened) is asked to stop, not killed, and not while the
	// lock is held.
	if srv != nil {
		srv.Shutdown(launch.ShutdownGrace)
		srv.Close()
	}
	note("the server did not start: %s", kind)
	sh.showError(kind, tail)
}

// showError hides the app's window and asks the native question of decision 6: the reason, the server's last lines,
// Restart and Quit. The window is hidden, not closed: closing the last window would end the app before the person has
// answered, and Restart shows it again on the new server.
func (sh *shell) showError(kind, tail string) {
	if w := sh.mainWindow(); w != nil {
		w.Hide()
	}
	title, body := dialogs.ErrorQuestion(kind, tail)
	note("error question: %s", title)
	sh.dialogs.AskToRestart(title, body, func(restart bool) {
		if restart {
			sh.restart()
		} else {
			sh.app.Quit()
		}
	})
}

// restart starts the server again after a failure. A second press, or a restart already under way, does nothing.
func (sh *shell) restart() {
	sh.mu.Lock()
	if sh.phase != failed {
		sh.mu.Unlock()
		return
	}
	sh.phase = starting
	sh.mu.Unlock()
	sh.startInBackground()
}

// stopServer stops the server: asked first, killed after ten seconds. Safe to call more than once. A server still
// starting is waited for, a little, so that it is asked to stop rather than left to see its standard input close.
func (sh *shell) stopServer() {
	sh.mu.Lock()
	sh.phase = quitting
	sh.port = 0
	srv := sh.server
	sh.server = nil
	sh.mu.Unlock()
	if srv != nil {
		note("server stopped: %s", srv.Shutdown(launch.ShutdownGrace))
		srv.Close()
		return
	}
	done := make(chan struct{})
	go func() { sh.starter.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		note("the server was still starting; it stops when its standard input closes")
	}
}

// serverAccess is what the shell needs to make its own requests of the running server (the update's "save now"): its
// socket and the shell's key.
func (sh *shell) serverAccess() (string, string, bool) {
	sh.mu.Lock()
	defer sh.mu.Unlock()
	if sh.server == nil {
		return "", "", false
	}
	socket, key := sh.server.ShellAccess()
	return socket, key, true
}

// tellOnce says a keychain notice, once: an empty marker file in the shell's own configuration folder remembers that
// it was said.
func (sh *shell) tellOnce(n keychain.Notice) {
	name := n.MarkerName()
	if name == "" {
		return
	}
	if dir, ok := ownDir(false); ok && !datadir.TellOnce(dir, name) {
		return
	}
	var title, body string
	switch n {
	case keychain.KeychainUnavailable:
		title, body = "The system keychain could not be used",
			"Scríobh keeps the key that protects saved AI and Git credentials in a file in its data folder instead. Everything works; keep that folder private. This is said once."
	case keychain.KeyFileOverKeychain:
		title, body = "Two keys were found",
			"The data folder has its own key file (secret.key) and the system keychain holds a key too. Scríobh uses the key file. Credentials saved under the keychain's key cannot be opened until you enter them again in Settings. Nothing was deleted. This is said once."
	case keychain.KeyMissing:
		title, body = "Saved credentials need to be entered again",
			"The data folder holds your writing but the key that protected saved AI and Git credentials was not found, in the keychain or in the folder. Your writing is not affected. Enter those credentials again in Settings when you need them."
	default:
		return
	}
	sh.dialogs.Info(title, body)
}

func (p phase) String() string {
	return fmt.Sprint([...]string{"starting", "running", "failed", "quitting"}[p])
}
