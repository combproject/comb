// Package streamio implements Docker's multiplexed stream protocol.
// Each frame: 1-byte stream type (0=stdin,1=stdout,2=stderr) + 3 bytes padding + 4-byte big-endian size + payload.
package streamio

import (
	"encoding/binary"
	"io"
)

const (
	Stdin  byte = 0
	Stdout byte = 1
	Stderr byte = 2
)

// WriteFrame writes a multiplexed frame to w.
func WriteFrame(w io.Writer, streamType byte, p []byte) error {
	hdr := [8]byte{}
	hdr[0] = streamType
	binary.BigEndian.PutUint32(hdr[4:], uint32(len(p)))
	if _, err := w.Write(hdr[:]); err != nil {
		return err
	}
	_, err := w.Write(p)
	return err
}

// ReadFrame reads one multiplexed frame from r.
func ReadFrame(r io.Reader) (streamType byte, payload []byte, err error) {
	var hdr [8]byte
	if _, err = io.ReadFull(r, hdr[:]); err != nil {
		return
	}
	streamType = hdr[0]
	size := binary.BigEndian.Uint32(hdr[4:])
	payload = make([]byte, size)
	_, err = io.ReadFull(r, payload)
	return
}

// Writer wraps an io.Writer and writes each Write call as a multiplexed frame.
type Writer struct {
	dst        io.Writer
	streamType byte
}

func NewWriter(dst io.Writer, streamType byte) *Writer {
	return &Writer{dst: dst, streamType: streamType}
}

func (w *Writer) Write(p []byte) (int, error) {
	if err := WriteFrame(w.dst, w.streamType, p); err != nil {
		return 0, err
	}
	return len(p), nil
}
