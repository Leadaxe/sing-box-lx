package daemon

import "github.com/sagernet/sing-box/log"

// lx: SPEC 184 — the process-wide std logger points at the running instance's logger,
// and that logger reaches the whole instance through its factory's context.
// Upstream never resets it, so after Stop the closed instance stayed alive
// through the std logger, and anything that captured log.StdLogger() when a
// new command server was created (its OOM and power report recorders) kept
// the previous instance, which kept the previous server, and so on: one more
// instance per restart on Android, where the client creates a command server
// per start. The instance now puts back the logger it replaced when it closes.
type stdLoggerSwapLx struct {
	previous log.ContextLogger
	current  log.ContextLogger
}

func (s *stdLoggerSwapLx) set(logger log.ContextLogger) {
	s.previous = log.StdLogger()
	s.current = logger
	log.SetStdLogger(logger)
}

// restore puts back the replaced logger, unless a newer instance already took
// the std logger over.
func (s *stdLoggerSwapLx) restore() {
	if s.current == nil {
		return
	}
	if log.StdLogger() == s.current {
		log.SetStdLogger(s.previous)
	}
	s.previous = nil
	s.current = nil
}
