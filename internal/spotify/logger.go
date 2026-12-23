package spotify

import (
	"fmt"
	"log/slog"

	librespot "github.com/devgianlu/go-librespot"
)

type slogAdapter struct {
	log *slog.Logger
}

func newSlogAdapter(log *slog.Logger) librespot.Logger {
	return &slogAdapter{log: log}
}

func (l *slogAdapter) Tracef(format string, args ...any) { l.log.Debug(fmt.Sprintf(format, args...)) }
func (l *slogAdapter) Debugf(format string, args ...any) { l.log.Debug(fmt.Sprintf(format, args...)) }
func (l *slogAdapter) Infof(format string, args ...any)  { l.log.Info(fmt.Sprintf(format, args...)) }
func (l *slogAdapter) Warnf(format string, args ...any)  { l.log.Warn(fmt.Sprintf(format, args...)) }
func (l *slogAdapter) Errorf(format string, args ...any) { l.log.Error(fmt.Sprintf(format, args...)) }

func (l *slogAdapter) Trace(args ...any) { l.log.Debug(fmt.Sprint(args...)) }
func (l *slogAdapter) Debug(args ...any) { l.log.Debug(fmt.Sprint(args...)) }
func (l *slogAdapter) Info(args ...any)  { l.log.Info(fmt.Sprint(args...)) }
func (l *slogAdapter) Warn(args ...any)  { l.log.Warn(fmt.Sprint(args...)) }
func (l *slogAdapter) Error(args ...any) { l.log.Error(fmt.Sprint(args...)) }

func (l *slogAdapter) WithField(key string, value any) librespot.Logger {
	return &slogAdapter{log: l.log.With(key, value)}
}

func (l *slogAdapter) WithError(err error) librespot.Logger {
	return &slogAdapter{log: l.log.With("error", err)}
}
