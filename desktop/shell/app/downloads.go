package app

import (
	"os"
	"path/filepath"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/crueber/scriobh/desktop/shell/downloads"
	"github.com/crueber/scriobh/desktop/shell/filename"
	"github.com/crueber/scriobh/desktop/shell/nav"
)

// onDownloadStarting is a download the webview is about to make. It answers on the main thread, at once, with a path in
// a fresh private folder of the shell's cache under the server's suggested name made safe, or "" to refuse. When the
// webview has finished, the save dialog asks where the file should go and the shell moves that one file there.
func (sh *shell) onDownloadStarting(_ application.Window, r application.DownloadRequest) string {
	if !nav.IsAppDownloadString(r.URL, sh.currentPort()) {
		note("download refused: scheme %s", scheme(r.URL))
		return ""
	}
	name := filename.Sanitise(r.SuggestedFilename)
	base, ok := sh.downloadsDir()
	if !ok {
		return ""
	}
	if err := os.MkdirAll(base, 0o700); err != nil {
		return ""
	}
	dir, err := downloads.NewFolder(base)
	if err != nil {
		return ""
	}
	temp := filepath.Join(dir, name)
	sh.mu.Lock()
	if sh.table.HasURL(r.URL) {
		// Two downloads of one address cannot be told apart when they finish.
		sh.mu.Unlock()
		downloads.Discard(temp)
		note("download refused: the same address is already being downloaded")
		return ""
	}
	slot := sh.gate.Enter()
	if slot == nil {
		sh.mu.Unlock()
		downloads.Discard(temp)
		note("download refused: too many in flight")
		sh.tellOneAtATime("Too many downloads at once",
			"Scríobh is still saving earlier downloads. Answer or cancel those save dialogs, then download again.")
		return ""
	}
	note("download started: suggested %q, kept as %q", r.SuggestedFilename, name)
	sh.table.Add(&downloads.Entry{URL: r.URL, Temp: temp, Name: name, Slot: slot})
	sh.mu.Unlock()
	return temp
}

// onDownloadFinished is a download the webview has finished writing, or given up on. It returns at once; the save
// dialog is put from the dialog queue.
func (sh *shell) onDownloadFinished(_ application.Window, r application.DownloadResult) {
	sh.mu.Lock()
	e := sh.table.Take(r.URL, r.Path)
	sh.mu.Unlock()
	if e == nil {
		return
	}
	fi, err := os.Lstat(e.Temp)
	if !r.Success || err != nil || !fi.Mode().IsRegular() {
		downloads.Discard(e.Temp)
		e.Release()
		note("download did not finish")
		// Through the same one-at-a-time notice as a refusal: a page that starts downloads that fail must not queue a
		// dialog for each.
		sh.tellOneAtATime("The download did not finish", "Nothing was saved. Try again from the page.")
		return
	}
	// The place in the gate is given back after the dialog's answer, whatever it is.
	sh.dialogs.Save(downloadFolder(), e.Name, func(dest string, chosen bool) {
		go func() {
			defer e.Release()
			defer downloads.Discard(e.Temp)
			if !chosen {
				note("download not placed: the save was cancelled")
				return
			}
			err := downloads.Move(e.Temp, dest)
			note("download placed: %v", err == nil)
			if err != nil {
				sh.dialogs.Info("The file could not be saved there", "Nothing was saved. Try again and choose another folder.")
			}
		}()
	})
}

// tellOneAtATime is a notice about downloads, one at a time: while one is on screen, further ones are dropped,
// however many are asked for.
func (sh *shell) tellOneAtATime(title, body string) {
	if sh.telling.Swap(true) {
		return
	}
	sh.dialogs.InfoThen(title, body, func() { sh.telling.Store(false) })
}

// downloadFolder is where the save dialog starts: the person's Downloads folder, when there is one.
func downloadFolder() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	d := filepath.Join(home, "Downloads")
	if fi, err := os.Stat(d); err == nil && fi.IsDir() {
		return d
	}
	return ""
}
