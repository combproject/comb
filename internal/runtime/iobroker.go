package runtime

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"sync"

	"github.com/containerd/containerd/v2/pkg/cio"
)

// ioBroker owns the stdio of one running container task. It captures the task's
// stdout/stderr to a log file (so `docker logs` works) while fanning the live
// streams out to any number of attached clients, and exposes the task's stdin so
// attach clients can write to it. A broker is created on each (re)start of a
// task and torn down when the container is removed.
//
// Subscribers receive output via a buffered channel drained by a per-subscriber
// goroutine; a slow/stuck client drops frames instead of stalling the container
// (the log file remains the authoritative record).
type ioBroker struct {
	id      string
	tty     bool
	dio     *cio.DirectIO
	logPath string

	mu      sync.Mutex
	logFile *os.File
	subs    map[int]*ioSub
	nextID  int
	closed  bool

	stdinMu sync.Mutex
}

type ioFrame struct {
	data  []byte
	isErr bool
}

type ioSub struct {
	stdout io.Writer
	stderr io.Writer // nil → stderr folded into stdout (TTY or WebSocket)
	ch     chan ioFrame
	done   chan struct{}
}

// newIOBroker creates the FIFO-backed IO for a task and opens its log file.
// root is the per-container state dir (e.g. <dataDir>/containers/<id>).
func newIOBroker(ctx context.Context, root, id string, tty bool) (*ioBroker, error) {
	if err := os.MkdirAll(root, 0700); err != nil {
		return nil, err
	}
	fifos, err := cio.NewFIFOSetInDir(root, id, tty)
	if err != nil {
		return nil, err
	}
	dio, err := cio.NewDirectIO(ctx, fifos)
	if err != nil {
		return nil, err
	}
	logPath := filepath.Join(root, "output.log")
	lf, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		dio.Close()
		return nil, err
	}
	return &ioBroker{
		id:      id,
		tty:     tty,
		dio:     dio,
		logPath: logPath,
		logFile: lf,
		subs:    map[int]*ioSub{},
	}, nil
}

// creator adapts the broker's DirectIO to a cio.Creator for NewTask.
func (b *ioBroker) creator() cio.Creator {
	return func(_ string) (cio.IO, error) { return b.dio, nil }
}

// start launches the stdout/stderr pump goroutines.
func (b *ioBroker) start() {
	if b.dio.Stdout != nil {
		go b.pump(b.dio.Stdout, false)
	}
	if !b.tty && b.dio.Stderr != nil {
		go b.pump(b.dio.Stderr, true)
	}
}

// pump copies one task stream into the log + subscribers until EOF.
func (b *ioBroker) pump(src io.Reader, isErr bool) {
	buf := make([]byte, 32*1024)
	for {
		n, err := src.Read(buf)
		if n > 0 {
			b.broadcast(buf[:n], isErr)
		}
		if err != nil {
			return
		}
	}
}

// broadcast persists the bytes to the log and offers them to each subscriber.
func (b *ioBroker) broadcast(p []byte, isErr bool) {
	cp := append([]byte(nil), p...)
	b.mu.Lock()
	if b.logFile != nil {
		b.logFile.Write(cp)
	}
	for _, s := range b.subs {
		select {
		case s.ch <- ioFrame{data: cp, isErr: isErr}:
		default: // slow consumer: drop to keep the container unblocked
		}
	}
	b.mu.Unlock()
}

// addSub registers attach writers and returns a handle for removeSub. stderr may
// be nil to fold stderr into stdout (TTY/WebSocket raw streams).
func (b *ioBroker) addSub(stdout, stderr io.Writer) int {
	s := &ioSub{
		stdout: stdout,
		stderr: stderr,
		ch:     make(chan ioFrame, 256),
		done:   make(chan struct{}),
	}
	b.mu.Lock()
	id := b.nextID
	b.nextID++
	b.subs[id] = s
	b.mu.Unlock()
	go s.run()
	return id
}

func (b *ioBroker) removeSub(id int) {
	b.mu.Lock()
	if s, ok := b.subs[id]; ok {
		close(s.done)
		delete(b.subs, id)
	}
	b.mu.Unlock()
}

func (s *ioSub) run() {
	for {
		select {
		case <-s.done:
			return
		case f := <-s.ch:
			w := s.stdout
			if f.isErr && s.stderr != nil {
				w = s.stderr
			}
			if w == nil {
				continue
			}
			if _, err := w.Write(f.data); err != nil {
				return
			}
		}
	}
}

// writeStdin copies r into the task's stdin. It blocks until r is exhausted or
// the broker closes; it does not close the task's stdin so the container keeps
// running after a client detaches.
func (b *ioBroker) writeStdin(r io.Reader) {
	if r == nil {
		return
	}
	b.stdinMu.Lock()
	defer b.stdinMu.Unlock()
	if b.dio == nil || b.dio.Stdin == nil {
		return
	}
	io.Copy(b.dio.Stdin, r)
}

// replayLog writes the captured log so far to w (used by attach logs=1 / the
// initial backlog before live streaming).
func (b *ioBroker) replayLog(w io.Writer) {
	f, err := os.Open(b.logPath)
	if err != nil {
		return
	}
	defer f.Close()
	io.Copy(w, f)
}

// close tears down subscribers, the log file and the DirectIO fifos.
func (b *ioBroker) close() {
	b.mu.Lock()
	if b.closed {
		b.mu.Unlock()
		return
	}
	b.closed = true
	for id, s := range b.subs {
		close(s.done)
		delete(b.subs, id)
	}
	if b.logFile != nil {
		b.logFile.Close()
		b.logFile = nil
	}
	b.mu.Unlock()
	if b.dio != nil {
		b.dio.Close()
	}
}
