//go:build with_lx_command

package hostingress

import (
	"context"
	"io"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	box "github.com/sagernet/sing-box"
	"github.com/sagernet/sing-box/include"
	"github.com/sagernet/sing-box/option"
	singjson "github.com/sagernet/sing/common/json"
	M "github.com/sagernet/sing/common/metadata"

	"github.com/stretchr/testify/require"
)

// SPEC 110: lx.masque.idle_timeout from the config to the tunnel — a real
// masque-client with its device over HTTP/2, against the core's masque-server.
// The tunnel sleeps; a dial wakes it and so does a packet of a connection that
// was open across the sleep. That connection itself does not go on here: the
// server gives every session a new address (ALGORITHM §6).
func TestMASQUEIdleSleep(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer listener.Close()
	go func() {
		for {
			conn, acceptErr := listener.Accept()
			if acceptErr != nil {
				return
			}
			go func() {
				defer conn.Close()
				_, _ = io.Copy(conn, conn)
			}()
		}
	}()
	journalPath := filepath.Join(t.TempDir(), "box.log")
	ctx := include.Context(context.Background())
	options, err := singjson.UnmarshalExtendedContext[option.Options](ctx, []byte(`{
"log":{"level":"info","output":"`+journalPath+`"},
"lx":{"masque":{"idle_timeout":"1s"}},
"endpoints":[`+masquePair(t)+`],
"outbounds":[{"type":"direct","tag":"direct"}],
"route":{"final":"direct","rules":[`+ruleAllowed+`]}}`))
	require.NoError(t, err)
	instance, err := box.New(box.Options{Context: ctx, Options: options})
	require.NoError(t, err)
	defer instance.Close()
	require.NoError(t, instance.Start())
	waitJournal := func(line string, count int) {
		t.Helper()
		require.Eventually(t, func() bool {
			journal, _ := os.ReadFile(journalPath)
			return strings.Count(string(journal), line) >= count
		}, 10*time.Second, 10*time.Millisecond, line)
	}
	peer, loaded := instance.Outbound().Outbound("peer")
	require.True(t, loaded)
	destination := M.SocksaddrFrom(netip.MustParseAddr(device4), uint16(listener.Addr().(*net.TCPAddr).Port))
	dialEcho := func() net.Conn {
		t.Helper()
		dialCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		conn, dialErr := peer.DialContext(dialCtx, "tcp", destination)
		require.NoError(t, dialErr)
		return conn
	}
	requireEcho := func(conn net.Conn, message string) {
		t.Helper()
		require.NoError(t, conn.SetReadDeadline(time.Now().Add(10*time.Second)))
		_, writeErr := conn.Write([]byte(message))
		require.NoError(t, writeErr)
		answer := make([]byte, len(message))
		_, readErr := io.ReadFull(conn, answer)
		require.NoError(t, readErr)
		require.Equal(t, message, string(answer))
	}

	waitJournal("tunnel suspended", 1)
	waitJournal("tunnel established over h2", 1)
	conn := dialEcho()
	defer conn.Close()
	waitJournal("tunnel resumed by dial", 1)
	waitJournal("tunnel established over h2", 2)
	requireEcho(conn, "before the sleep")

	waitJournal("tunnel suspended", 2)
	_, err = conn.Write([]byte("across the sleep"))
	require.NoError(t, err)
	waitJournal("tunnel resumed by packet", 1)
	waitJournal("tunnel established over h2", 3)
	second := dialEcho()
	defer second.Close()
	requireEcho(second, "after the sleep")
}
