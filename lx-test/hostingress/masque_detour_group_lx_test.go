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
	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/include"
	"github.com/sagernet/sing-box/option"
	singjson "github.com/sagernet/sing/common/json"
	M "github.com/sagernet/sing/common/metadata"

	"github.com/stretchr/testify/require"
)

// SPEC 110: a masque-client whose detour is a group follows the group's
// selection. The group closes the connections it carried when the selection
// changes, the tunnel's connection to the server among them, and the endpoint
// opens the tunnel again through the new member. No network event is involved.
func TestMASQUEFollowsDetourGroup(t *testing.T) {
	for _, version := range []string{"2", "3"} {
		t.Run("h"+version, func(t *testing.T) {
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
			pair := masquePair(t)
			pair = strings.Replace(pair, `"version":[2]`, `"version":[`+version+`]`, 1)
			pair = strings.Replace(pair, `"version":2`, `"version":`+version, 1)
			pair = strings.Replace(pair, `"type":"masque-client","tag":"peer",`, `"type":"masque-client","tag":"peer","detour":"pick",`, 1)
			require.Contains(t, pair, `"detour":"pick"`)
			journalPath := filepath.Join(t.TempDir(), "box.log")
			ctx := include.Context(context.Background())
			options, err := singjson.UnmarshalExtendedContext[option.Options](ctx, []byte(`{
"log":{"level":"debug","output":"`+journalPath+`"},
"endpoints":[`+pair+`],
"outbounds":[{"type":"direct","tag":"direct"},{"type":"direct","tag":"first"},{"type":"direct","tag":"second"},
{"type":"selector","tag":"pick","outbounds":["first","second"],"default":"first"}],
"route":{"final":"direct","rules":[`+ruleAllowed+`]}}`))
			require.NoError(t, err)
			instance, err := box.New(box.Options{Context: ctx, Options: options})
			require.NoError(t, err)
			defer instance.Close()
			require.NoError(t, instance.Start())
			established := "tunnel established over h" + version
			waitJournal := func(line string, count int) {
				t.Helper()
				require.Eventually(t, func() bool {
					journal, _ := os.ReadFile(journalPath)
					return strings.Count(string(journal), line) >= count
				}, 15*time.Second, 10*time.Millisecond, line)
			}
			peer, loaded := instance.Outbound().Outbound("peer")
			require.True(t, loaded)
			destination := M.SocksaddrFrom(netip.MustParseAddr(device4), uint16(listener.Addr().(*net.TCPAddr).Port))
			requireEcho := func(message string) {
				t.Helper()
				dialCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
				defer cancel()
				conn, dialErr := peer.DialContext(dialCtx, "tcp", destination)
				require.NoError(t, dialErr)
				defer conn.Close()
				require.NoError(t, conn.SetReadDeadline(time.Now().Add(10*time.Second)))
				_, writeErr := conn.Write([]byte(message))
				require.NoError(t, writeErr)
				answer := make([]byte, len(message))
				_, readErr := io.ReadFull(conn, answer)
				require.NoError(t, readErr)
				require.Equal(t, message, string(answer))
			}

			waitJournal(established, 1)
			requireEcho("through the first member")

			pick, loaded := instance.Outbound().Outbound("pick")
			require.True(t, loaded)
			selector, isSelector := pick.(interface {
				SelectOutbound(tag string) bool
				Selected(network string) adapter.Outbound
			})
			require.True(t, isSelector)
			require.Equal(t, "first", selector.Selected("tcp").Tag())
			require.True(t, selector.SelectOutbound("second"))
			require.Equal(t, "second", selector.Selected("tcp").Tag())

			waitJournal(established, 2)
			require.Eventually(t, func() bool {
				dialCtx, cancel := context.WithTimeout(context.Background(), time.Second)
				defer cancel()
				conn, dialErr := peer.DialContext(dialCtx, "tcp", destination)
				if dialErr != nil {
					return false
				}
				conn.Close()
				return true
			}, 15*time.Second, 50*time.Millisecond)
			requireEcho("through the second member")
		})
	}
}
