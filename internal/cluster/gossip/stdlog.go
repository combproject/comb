package gossip

import (
	"log"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

// newStdLogger wraps a zap.Logger as a stdlib *log.Logger for memberlist.
func newStdLogger(z *zap.Logger) *log.Logger {
	zl := z.Named("gossip").WithOptions(zap.AddCallerSkip(1))
	w := &zapWriter{z: zl}
	return log.New(w, "", 0)
}

type zapWriter struct{ z *zap.Logger }

func (w *zapWriter) Write(p []byte) (int, error) {
	msg := string(p)
	// memberlist prefixes lines with [WARN], [ERR], [DEBUG], [INFO]
	level := zapcore.InfoLevel
	if len(msg) > 6 {
		switch msg[:6] {
		case "[WARN]":
			level = zapcore.WarnLevel
			msg = msg[7:]
		case "[ERR] ":
			level = zapcore.ErrorLevel
			msg = msg[6:]
		case "[DEBU":
			level = zapcore.DebugLevel
			msg = msg[8:]
		case "[INFO":
			level = zapcore.InfoLevel
			msg = msg[8:]
		}
	}
	w.z.Log(level, msg)
	return len(p), nil
}
