package tf_test

// lx: SPEC 230 — the cut of a ClientHello lies inside the server name: no chunk
// that goes out carries the whole name.

import (
	"bytes"
	"crypto/tls"
	"encoding/binary"
	"io"
	"net"
	"strings"
	"testing"
	"time"

	tf "github.com/sagernet/sing-box/common/tlsfragment"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/option"

	"github.com/stretchr/testify/require"
)

func splitHello(t *testing.T, hello []byte, record bool) [][]byte {
	t.Helper()
	method := option.TLSFragment(C.TLSFragmentSegment)
	if record {
		method = C.TLSFragmentRecord
	}
	conn := &writesConn{}
	fragmentConn, err := tf.NewConn(conn, t.Context(), method, time.Nanosecond)
	require.NoError(t, err)
	n, err := fragmentConn.Write(hello)
	require.NoError(t, err)
	require.Equal(t, len(hello), n)
	return conn.writes
}

// writesConn keeps every write apart and fails the first read, so a handshake
// over it ends after the ClientHello.
type writesConn struct {
	net.Conn
	writes [][]byte
}

func (c *writesConn) Write(b []byte) (int, error) {
	c.writes = append(c.writes, bytes.Clone(b))
	return len(b), nil
}

func (c *writesConn) Read([]byte) (int, error)         { return 0, io.EOF }
func (c *writesConn) Close() error                     { return nil }
func (c *writesConn) SetDeadline(time.Time) error      { return nil }
func (c *writesConn) SetReadDeadline(time.Time) error  { return nil }
func (c *writesConn) SetWriteDeadline(time.Time) error { return nil }

func clientHelloFor(t *testing.T, name string) []byte {
	t.Helper()
	conn := &writesConn{}
	_ = tls.Client(conn, &tls.Config{ServerName: name}).Handshake()
	require.NotEmpty(t, conn.writes)
	require.Contains(t, string(conn.writes[0]), name)
	return conn.writes[0]
}

// recordPayloads returns the payloads of the TLS records in stream.
func recordPayloads(t *testing.T, stream []byte) [][]byte {
	t.Helper()
	var payloads [][]byte
	for len(stream) > 0 {
		require.GreaterOrEqual(t, len(stream), 5)
		end := 5 + int(binary.BigEndian.Uint16(stream[3:5]))
		require.GreaterOrEqual(t, len(stream), end)
		payloads = append(payloads, stream[5:end])
		stream = stream[end:]
	}
	return payloads
}

// cutOf checks that chunks are two pieces of whole without the name in either,
// and returns how much of the name is in the first one.
func cutOf(t *testing.T, whole []byte, chunks [][]byte, name string) int {
	t.Helper()
	require.Len(t, chunks, 2)
	require.Equal(t, whole, bytes.Join(chunks, nil), "the chunks do not add up to the ClientHello")
	for index, chunk := range chunks {
		require.False(t, bytes.Contains(chunk, []byte(name)), "chunk %d carries the whole name", index)
	}
	return len(chunks[0]) - bytes.Index(whole, []byte(name))
}

func TestLxSplitInsideServerName(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name     string
		from, to int // the first and the last place of the cut
	}{
		{"a.example.com", 3, 8},
		{"x.com", 3, 4},
		{"a.b.example.com", 5, 10},
		{"a.b", 1, 1},
		{"www.example.com", 1, 2},
		{"example.co.uk", 1, 6},
		{"ab.com", 1, 1},
		{"xn--e1afmkfd.xn--p1ai", 1, 11},
		{"localhost", 1, 8},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			hello := clientHelloFor(t, test.name)
			for _, record := range []bool{false, true} {
				seen := make(map[int]bool)
				for range 400 {
					chunks, whole := splitHello(t, hello, record), hello
					if record {
						chunks, whole = recordPayloads(t, bytes.Join(chunks, nil)), hello[5:]
					}
					cut := cutOf(t, whole, chunks, test.name)
					require.GreaterOrEqual(t, cut, test.from)
					require.LessOrEqual(t, cut, test.to)
					seen[cut] = true
				}
				require.Len(t, seen, test.to-test.from+1, "not every place inside the label is used")
			}
		})
	}
}

// A malformed or one-letter name still goes out in full and does not stop the
// core.
func TestLxSplitOddServerName(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"x", ".example.com", "example.com.", "example..com", "...", ""} {
		t.Run(name, func(t *testing.T) {
			hello := helloWithName(t, name)
			for _, record := range []bool{false, true} {
				sent := bytes.Join(splitHello(t, hello, record), nil)
				require.Equal(t, hello[5:], bytes.Join(recordPayloads(t, sent), nil))
			}
		})
	}
}

// helloWithName is a ClientHello of a client that does not check the name.
func helloWithName(t *testing.T, name string) []byte {
	t.Helper()
	placeholder := strings.Repeat("p", 20)
	original := clientHelloFor(t, placeholder)
	index := bytes.Index(original, []byte(placeholder))
	hello := append(append(bytes.Clone(original[:index]), name...), original[index+len(placeholder):]...)
	for _, offset := range []int{
		3, // the record
		7, // the handshake message: the low two bytes of three
		tf.IndexTLSServerName(original).ExtensionsListLengthIndex,
		index - 7, // the extension
		index - 5, // the list of names
		index - 2, // the name
	} {
		length := binary.BigEndian.Uint16(hello[offset:])
		binary.BigEndian.PutUint16(hello[offset:], length-uint16(len(placeholder)-len(name)))
	}
	found := tf.IndexTLSServerName(hello)
	require.NotNil(t, found)
	require.Equal(t, name, found.ServerName)
	return hello
}
