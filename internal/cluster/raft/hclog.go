package raft

import (
	"io"
	"log"

	"github.com/hashicorp/go-hclog"
	"go.uber.org/zap"
)

// newHCLogAdapter returns a go-hclog.Logger backed by a zap.Logger so that
// hashicorp/raft log output is routed through the application logger.
func newHCLogAdapter(z *zap.Logger) hclog.Logger {
	return &hclogAdapter{z: z.Named("raft").WithOptions(zap.AddCallerSkip(1))}
}

type hclogAdapter struct{ z *zap.Logger }

func (a *hclogAdapter) Log(level hclog.Level, msg string, args ...interface{}) {
	fields := argsToFields(args)
	switch level {
	case hclog.Trace, hclog.Debug:
		a.z.Debug(msg, fields...)
	case hclog.Info:
		a.z.Info(msg, fields...)
	case hclog.Warn:
		a.z.Warn(msg, fields...)
	default:
		a.z.Error(msg, fields...)
	}
}
func (a *hclogAdapter) Trace(msg string, args ...interface{})  { a.Log(hclog.Trace, msg, args...) }
func (a *hclogAdapter) Debug(msg string, args ...interface{})  { a.Log(hclog.Debug, msg, args...) }
func (a *hclogAdapter) Info(msg string, args ...interface{})   { a.Log(hclog.Info, msg, args...) }
func (a *hclogAdapter) Warn(msg string, args ...interface{})   { a.Log(hclog.Warn, msg, args...) }
func (a *hclogAdapter) Error(msg string, args ...interface{})  { a.Log(hclog.Error, msg, args...) }
func (a *hclogAdapter) IsTrace() bool                          { return true }
func (a *hclogAdapter) IsDebug() bool                          { return true }
func (a *hclogAdapter) IsInfo() bool                           { return true }
func (a *hclogAdapter) IsWarn() bool                           { return true }
func (a *hclogAdapter) IsError() bool                          { return true }
func (a *hclogAdapter) ImpliedArgs() []interface{}             { return nil }
func (a *hclogAdapter) With(args ...interface{}) hclog.Logger {
	return &hclogAdapter{z: a.z.With(argsToFields(args)...)}
}
func (a *hclogAdapter) Named(name string) hclog.Logger {
	return &hclogAdapter{z: a.z.Named(name)}
}
func (a *hclogAdapter) ResetNamed(name string) hclog.Logger {
	return &hclogAdapter{z: a.z.Named(name)}
}
func (a *hclogAdapter) Name() string               { return a.z.Name() }
func (a *hclogAdapter) SetLevel(level hclog.Level) {}
func (a *hclogAdapter) GetLevel() hclog.Level      { return hclog.Trace }
func (a *hclogAdapter) StandardLogger(opts *hclog.StandardLoggerOptions) *log.Logger {
	return log.New(a.StandardWriter(opts), "", 0)
}
func (a *hclogAdapter) StandardWriter(opts *hclog.StandardLoggerOptions) io.Writer {
	return hclog.NewNullLogger().StandardWriter(opts)
}

func argsToFields(args []interface{}) []zap.Field {
	var fields []zap.Field
	for i := 0; i+1 < len(args); i += 2 {
		k, ok := args[i].(string)
		if !ok {
			continue
		}
		fields = append(fields, zap.Any(k, args[i+1]))
	}
	return fields
}
