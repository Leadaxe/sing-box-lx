package tf

import (
	"context"
	"net"
	"testing"
	"time"

	C "github.com/sagernet/sing-box/constant"

	"github.com/stretchr/testify/require"
)

// Past the budget only the wait is given up: a fragment that could not be
// written is still an error. lx: SPEC 163.
func TestAckWaitWriteErrorPastBudgetLx(t *testing.T) {
	saved := ackWaitBudgetLx
	ackWaitBudgetLx = -time.Second
	t.Cleanup(func() { ackWaitBudgetLx = saved })

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer listener.Close()
	conn, err := net.Dial("tcp", listener.Addr().String())
	require.NoError(t, err)
	defer conn.Close()

	fragmentConn, err := NewConn(conn, context.Background(), C.TLSFragmentSegment, 0)
	require.NoError(t, err)
	require.NoError(t, fragmentConn.writeAndWaitAckLx([]byte("fragment")))
	require.NoError(t, conn.(*net.TCPConn).CloseWrite())
	require.Error(t, fragmentConn.writeAndWaitAckLx([]byte("fragment")))
}
