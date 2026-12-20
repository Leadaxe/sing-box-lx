package daemon

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	box "github.com/sagernet/sing-box"
	"github.com/sagernet/sing-box/adapter/certificate"
	"github.com/sagernet/sing-box/adapter/endpoint"
	"github.com/sagernet/sing-box/adapter/inbound"
	"github.com/sagernet/sing-box/adapter/outbound"
	boxservice "github.com/sagernet/sing-box/adapter/service"
	"github.com/sagernet/sing-box/dns"
	"github.com/sagernet/sing-box/dns/transport/local"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-box/protocol/direct"
)

type boxLogReceiver struct {
	entries chan log.PlatformEntry
	glued   chan string
}

func (r *boxLogReceiver) WriteMessage(_ log.Level, message string) { r.glued <- message }

func (r *boxLogReceiver) WriteLogEntry(entry log.PlatformEntry) {
	if entry.Tag == "embedder" {
		r.entries <- entry
	}
}

// The case of issue 94: a program gives its receiver to box.New, with no daemon
// layer between them.
func TestBoxPlatformLogEntry(t *testing.T) {
	outboundRegistry := outbound.NewRegistry()
	direct.RegisterOutbound(outboundRegistry)
	dnsRegistry := dns.NewTransportRegistry()
	local.RegisterTransport(dnsRegistry)
	ctx := box.Context(context.Background(), inbound.NewRegistry(), outboundRegistry, endpoint.NewRegistry(), dnsRegistry, boxservice.NewRegistry(), certificate.NewRegistry())
	receiver := &boxLogReceiver{entries: make(chan log.PlatformEntry, 1), glued: make(chan string, 64)}
	created := time.Now()
	instance, err := box.New(box.Options{
		Context: ctx,
		Options: option.Options{Experimental: &option.ExperimentalOptions{
			CacheFile: &option.CacheFileOptions{Path: filepath.Join(t.TempDir(), "cache.db")},
		}},
		PlatformLogWriter: receiver,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer instance.Close()
	if err = instance.Start(); err != nil {
		t.Fatal(err)
	}
	connectionStart := time.Now().Add(-time.Second)
	begin := time.Now()
	instance.LogFactory().NewLogger("embedder").WarnContext(log.ContextWithID(ctx, log.ID{ID: logLineID, CreatedAt: connectionStart}), "text")
	entry := <-receiver.entries
	if entry.Level != log.LevelWarn || entry.Message != "text" || entry.ConnectionID != logLineID ||
		!entry.ConnectionStart.Equal(connectionStart) || entry.Time.Before(begin) || entry.Time.After(time.Now()) ||
		entry.SinceStart <= 0 || entry.SinceStart > time.Since(created) {
		t.Errorf("got %+v", entry)
	}
	if len(receiver.glued) != 0 {
		t.Errorf("WriteMessage was called: %q", <-receiver.glued)
	}
}
