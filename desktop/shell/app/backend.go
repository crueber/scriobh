package app

import (
	"github.com/wailsapp/wails/v3/pkg/application"
)

// wailsDialogs draws the dialogs with the system's own (Wails' message and save dialogs: NSAlert and NSSavePanel on
// macOS). Each method blocks until the person answers, and is called only from the dialog queue's goroutine; Wails
// puts the dialog up on the main thread as an ordinary event of its loop, never inside a webview callback. A page's
// window.alert and window.confirm are not touched.
type wailsDialogs struct{}

func (wailsDialogs) Info(title, body string) {
	done := make(chan struct{}, 1)
	d := application.Get().Dialog.Info().SetTitle(title).SetMessage(body)
	ok := d.AddButton("OK")
	ok.OnClick(func() { done <- struct{}{} })
	d.SetDefaultButton(ok)
	d.Show()
	<-done
}

// Ask shows two buttons. The first is the default (Return) and stands rightmost, as the system places a default
// button; the second answers Escape only when it is literally Cancel. The answer is the label of the button pressed.
func (wailsDialogs) Ask(title, body, first, second string) string {
	answer := make(chan string, 1)
	d := application.Get().Dialog.Question().SetTitle(title).SetMessage(body)
	// Wails lays the buttons out from the last to the first, right to left: the last one added is the rightmost.
	b2 := d.AddButton(second)
	b2.OnClick(func() { answer <- second })
	b1 := d.AddButton(first)
	b1.OnClick(func() { answer <- first })
	d.SetDefaultButton(b1)
	if second == "Cancel" {
		d.SetCancelButton(b2)
	}
	d.Show()
	return <-answer
}

func (wailsDialogs) Save(dir, name string) (string, bool) {
	d := application.Get().Dialog.SaveFile().SetFilename(name).CanCreateDirectories(true)
	if dir != "" {
		d.SetDirectory(dir)
	}
	p, err := d.PromptForSingleSelection()
	if err != nil || p == "" {
		return "", false
	}
	return p, true
}
