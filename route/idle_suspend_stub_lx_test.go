//go:build !with_lx_idle_suspend

// lx:begin idle-suspend
package route

import (
	"fmt"
	"testing"
	"time"

	"github.com/sagernet/sing-box/log"
)

// warnRecorder is a NOP logger that keeps what was passed to Warn.
type warnRecorder struct {
	log.ContextLogger
	warns []string
}

func (w *warnRecorder) Warn(args ...any) {
	w.warns = append(w.warns, fmt.Sprint(args...))
}

func recordWarns(r *Router) *warnRecorder {
	recorder := &warnRecorder{ContextLogger: log.NewNOPFactory().Logger()}
	r.logger = recorder
	return recorder
}

// TestStartIdleSuspend_stubIgnoresOptionSet: without the build tag, a config that
// sets lx.wg.idle.suspend starts, with one warning (SPEC 098 §3).
func TestStartIdleSuspend_stubIgnoresOptionSet(t *testing.T) {
	r := &Router{idleSuspend: 30 * time.Second}
	recorder := recordWarns(r)
	if err := r.startIdleSuspend(); err != nil {
		t.Fatalf("lx.wg.idle.suspend in a build without with_lx_idle_suspend must not fail the start, got %v", err)
	}
	if len(recorder.warns) != 1 || recorder.warns[0] != idleSuspendIgnoredWarning {
		t.Fatalf("want one warning %q, got %q", idleSuspendIgnoredWarning, recorder.warns)
	}
}

// TestStartIdleSuspend_stubWarnsOnExplicitTeardownZero: an explicit
// lx.wg.idle.teardown of "0" resolves to a zero window, so the stub must key
// off "the option was present", not off its magnitude — otherwise the key would
// be dropped without a word.
func TestStartIdleSuspend_stubWarnsOnExplicitTeardownZero(t *testing.T) {
	r := &Router{idleTeardown: 0, idleTeardownSet: true}
	recorder := recordWarns(r)
	if err := r.startIdleSuspend(); err != nil {
		t.Fatalf("explicit teardown \"0\" must not fail the start, got %v", err)
	}
	if len(recorder.warns) != 1 {
		t.Fatalf("want one warning, got %q", recorder.warns)
	}
}

// TestStartIdleSuspend_stubNoopWhenUnset: without the option, the stub is a clean
// no-op — no error, no warning.
func TestStartIdleSuspend_stubNoopWhenUnset(t *testing.T) {
	r := &Router{} // idleSuspend == 0
	recorder := recordWarns(r)
	if err := r.startIdleSuspend(); err != nil {
		t.Fatalf("stub must be a no-op when the option is unset, got %v", err)
	}
	if len(recorder.warns) != 0 {
		t.Fatalf("no warning expected, got %q", recorder.warns)
	}
	r.stopIdleSuspend() // must not panic
}

// TestSelectionRefs_stub: without the tag there is no build budget to rank
// victims for (SPEC 097).
func TestSelectionRefs_stub(t *testing.T) {
	r := &Router{}
	if manual, auto := r.SelectionRefs("any"); manual != 0 || auto != 0 {
		t.Fatalf("stub SelectionRefs: (%d, %d), want (0, 0)", manual, auto)
	}
}

// lx: SPEC 098 §3 — every effective lx.wg.idle key, read from the context the
// way box.New builds it, is ignored with the warning; buffers and
// connected_socket act in every build and start without it.
func TestStartIdleSuspend_stubWarnsOnLXWGIdleKeys(t *testing.T) {
	for _, content := range []string{
		`{"lx":{"wg":{"idle":{"suspend":"30s"}}}}`,
		`{"lx":{"wg":{"idle":{"suspend":"30s","suspend_reachable":"5m","lazy_build":true,"build_max":5}}}}`,
		`{"lx":{"wg":{"idle":{"suspend":"30s","teardown":"0"}}}}`,
		`{"lx":{"wg":{"idle":{"build_max":2}}}}`,
		`{"lx":{"wg":{"idle":{"build_overflow":"build"},"buffers":{"read_datagram_count":8}}}}`,
	} {
		r := routerFromConfig(t, content)
		recorder := recordWarns(r)
		if err := r.startIdleSuspend(); err != nil {
			t.Fatalf("%s: must start, got %v", content, err)
		}
		if len(recorder.warns) != 1 || recorder.warns[0] != idleSuspendIgnoredWarning {
			t.Fatalf("%s: want one warning %q, got %q", content, idleSuspendIgnoredWarning, recorder.warns)
		}
	}
	for _, content := range []string{
		`{}`,
		`{"lx":{"wg":{"idle":{"build_overflow":"wait"}}}}`,
		`{"lx":{"wg":{"buffers":{"read_datagram_count":8,"send_by_mtu":false}}}}`,
		`{"lx":{"wg":{"connected_socket":true}}}`,
		`{"lx":{"wg":{"buffers":{"read_datagram_count":1},"connected_socket":true}}}`,
		`{"lx":{"trusttunnel":{"idle_timeout":"5m"}}}`,
	} {
		r := routerFromConfig(t, content)
		recorder := recordWarns(r)
		if err := r.startIdleSuspend(); err != nil {
			t.Fatalf("%s: nothing to ignore, got %v", content, err)
		}
		if len(recorder.warns) != 0 {
			t.Fatalf("%s: no warning expected, got %q", content, recorder.warns)
		}
	}
}

// lx:end idle-suspend
