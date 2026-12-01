// Package dialogs is the shell's one queue of native dialogs, and the words of the question the shell asks when its
// server is not running. No window and no Wails here, so it is tested on its own; the app gives the queue a backend
// that draws the dialogs.
//
// Every dialog goes through one queue (Serial): requests are taken in the order they were made, one at a time, and the
// next dialog is not shown until the previous one has been answered and its callback has run. A request returns at
// once, so it may be made from anywhere, including a webview callback on the main thread: the dialog itself is put up
// later, from the queue's own goroutine, never inside the caller. That is the Go form of dialogs::later and of the
// Linux queue in desktop/src-tauri/src/dialogs.rs (a modal dialog run inside a webview callback nests a loop inside
// WebKit or WebView2, and on GTK a blocking dialog on the main thread waited for itself).
package dialogs

import (
	"sync"
)

// Serial runs one job at a time, in the order the jobs were pushed. Push does not wait and may be called from any
// goroutine; the order is the order in which Push returned. A job that panics ends that job, not the queue.
type Serial struct {
	mu      sync.Mutex
	jobs    []func()
	running bool
	// recovered is told about a job that panicked (the shell notes it in a development build).
	recovered func(any)
}

// NewSerial makes an empty queue. recovered may be nil.
func NewSerial(recovered func(any)) *Serial {
	return &Serial{recovered: recovered}
}

// Push adds a job. The first job pushed into an idle queue starts a goroutine that takes the jobs until none is left.
func (s *Serial) Push(job func()) {
	s.mu.Lock()
	s.jobs = append(s.jobs, job)
	if s.running {
		s.mu.Unlock()
		return
	}
	s.running = true
	s.mu.Unlock()
	go s.drain()
}

func (s *Serial) drain() {
	for {
		s.mu.Lock()
		if len(s.jobs) == 0 {
			s.running = false
			s.mu.Unlock()
			return
		}
		job := s.jobs[0]
		s.jobs[0] = nil
		s.jobs = s.jobs[1:]
		s.mu.Unlock()
		s.runOne(job)
	}
}

func (s *Serial) runOne(job func()) {
	defer func() {
		if r := recover(); r != nil && s.recovered != nil {
			s.recovered(r)
		}
	}()
	job()
}

// Run shows a dialog by calling show, then calls then with its answer, both when it is this request's turn. show
// blocks until the dialog is answered; then must be short and must not wait for another dialog (it may ask for one:
// that request goes to the back of the queue).
func Run[R any](s *Serial, show func() R, then func(R)) {
	s.Push(func() { then(show()) })
}
