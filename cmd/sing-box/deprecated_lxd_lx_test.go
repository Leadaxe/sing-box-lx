//go:build with_lxd

package main

import (
	"context"
	"testing"

	"github.com/sagernet/sing-box/experimental/deprecated"
	"github.com/sagernet/sing/common/logger"
	"github.com/sagernet/sing/service"
)

type deprecatedTestLogger struct {
	logger.Logger
	warnings int
}

func (l *deprecatedTestLogger) Warn(args ...any) { l.warnings++ }
func (l *deprecatedTestLogger) Fatal(args ...any) {
	panic("the daemon must not end on a deprecated feature")
}
func (l *deprecatedTestLogger) Error(args ...any) {}

func TestLxdDeprecatedOnlyWarns(t *testing.T) {
	log := &deprecatedTestLogger{Logger: logger.NOP()}
	outer := service.ContextWith[deprecated.Manager](service.ContextWithDefaultRegistry(context.Background()), deprecated.NewStderrManager(log))
	ctx := deprecated.ContextWithCollector(service.ExtendContext(contextWithLxdDeprecated(outer, log)))
	deprecated.Report(ctx, deprecated.OptionLegacyDNSAddressFilter)
	deprecated.Report(ctx, deprecated.OptionLegacyDNSAddressFilter)
	if log.warnings != 1 {
		t.Fatalf("one warning, got %d", log.warnings)
	}
	if notes := deprecated.Take(ctx); len(notes) != 1 {
		t.Fatalf("the clients still get the note, got %d", len(notes))
	}
}
