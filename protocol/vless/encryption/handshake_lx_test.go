package encryption

import (
	"bytes"
	"crypto/ecdh"
	"crypto/mlkem"
	"crypto/rand"
	"fmt"
	"io"
	"net"
	"sync"
	"testing"
	"time"
)

// testServer is the server's side of the exchange for one key, written for the
// test from the package's own primitives. It catches a regression of the
// client, not a divergence from Xray.
type testServer struct {
	x25519Key *ecdh.PrivateKey
	mlkemKey  *mlkem.DecapsulationKey768
	xorMode   uint32

	access  sync.Mutex
	tickets map[[16]byte][]byte
	full    int
	resumed int
}

func (s *testServer) publicKey() []byte {
	if s.x25519Key != nil {
		return s.x25519Key.PublicKey().Bytes()
	}
	return s.mlkemKey.EncapsulationKey().Bytes()
}

func (s *testServer) forgetTickets() {
	s.access.Lock()
	defer s.access.Unlock()
	clear(s.tickets)
}

func (s *testServer) counts() (full int, resumed int) {
	s.access.Lock()
	defer s.access.Unlock()
	return s.full, s.resumed
}

func (s *testServer) accept(conn net.Conn) (*CommonConn, error) {
	relayLength := 32
	if s.mlkemKey != nil {
		relayLength = 1088
	}
	iv := make([]byte, 16)
	relay := make([]byte, relayLength)
	if _, err := io.ReadFull(conn, iv); err != nil {
		return nil, err
	}
	if _, err := io.ReadFull(conn, relay); err != nil {
		return nil, err
	}
	if s.xorMode > 0 {
		NewCTR(s.publicKey(), iv).XORKeyStream(relay, relay)
	}
	var nfsKey []byte
	if s.mlkemKey != nil {
		var err error
		nfsKey, err = s.mlkemKey.Decapsulate(relay)
		if err != nil {
			return nil, err
		}
	} else {
		peerKey, err := ecdh.X25519().NewPublicKey(relay)
		if err != nil {
			return nil, err
		}
		nfsKey, err = s.x25519Key.ECDH(peerKey)
		if err != nil {
			return nil, err
		}
	}
	nfsAEAD := NewAEAD(iv, nfsKey, hasAESGCMHardware)
	openNext := func(length int) (sealed []byte, plain []byte, err error) {
		sealed = make([]byte, length)
		if _, err = io.ReadFull(conn, sealed); err != nil {
			return
		}
		plain, err = nfsAEAD.Open(nil, nil, sealed, nil)
		return
	}
	_, length, err := openNext(18)
	if err != nil {
		return nil, fmt.Errorf("open hello length: %w", err)
	}
	server := NewCommonConn(conn, hasAESGCMHardware)
	if DecodeLength(length) == 32 {
		return s.resume(server, iv, nfsKey, openNext)
	}
	_, pfsPublicKey, err := openNext(DecodeLength(length))
	if err != nil {
		return nil, fmt.Errorf("open pfs key: %w", err)
	}
	_, length, err = openNext(18)
	if err != nil {
		return nil, fmt.Errorf("open padding length: %w", err)
	}
	if _, _, err = openNext(DecodeLength(length)); err != nil {
		return nil, fmt.Errorf("open padding: %w", err)
	}

	peerMLKEM, err := mlkem.NewEncapsulationKey768(pfsPublicKey[:1184])
	if err != nil {
		return nil, err
	}
	peerX25519, err := ecdh.X25519().NewPublicKey(pfsPublicKey[1184:])
	if err != nil {
		return nil, err
	}
	mlkemShared, ciphertext := peerMLKEM.Encapsulate()
	ephemeral, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	x25519Shared, err := ephemeral.ECDH(peerX25519)
	if err != nil {
		return nil, err
	}
	pfsKey := append(append([]byte{}, mlkemShared...), x25519Shared...)
	server.UnitedKey = append(append([]byte{}, pfsKey...), nfsKey...)
	serverPublicKey := append(append([]byte{}, ciphertext...), ephemeral.PublicKey().Bytes()...)
	server.AEAD = NewAEAD(serverPublicKey, server.UnitedKey, server.UseAES)
	server.PeerAEAD = NewAEAD(pfsPublicKey, server.UnitedKey, server.UseAES)

	var ticket [16]byte
	rand.Read(ticket[:])
	copy(ticket[:], EncodeLength(600))
	s.access.Lock()
	s.tickets[ticket] = pfsKey
	s.full++
	s.access.Unlock()

	const paddingLength = 100
	reply := nfsAEAD.Seal(nil, MaxNonce, serverPublicKey, nil)
	reply = append(reply, server.AEAD.Seal(nil, nil, ticket[:], nil)...)
	reply = append(reply, server.AEAD.Seal(nil, nil, EncodeLength(paddingLength), nil)...)
	reply = append(reply, server.AEAD.Seal(nil, nil, make([]byte, paddingLength-16), nil)...)
	if _, err = conn.Write(reply); err != nil {
		return nil, err
	}
	if s.xorMode == 2 {
		server.Conn = NewXorConn(conn, NewCTR(server.UnitedKey, ticket[:]), NewCTR(server.UnitedKey, iv), 0, 0)
	}
	return server, nil
}

func (s *testServer) resume(server *CommonConn, iv []byte, nfsKey []byte, openNext func(int) ([]byte, []byte, error)) (*CommonConn, error) {
	conn := server.Conn
	sealedTicket, ticket, err := openNext(32)
	if err != nil {
		return nil, fmt.Errorf("open ticket: %w", err)
	}
	s.access.Lock()
	pfsKey, known := s.tickets[[16]byte(ticket)]
	if known {
		s.resumed++
	}
	s.access.Unlock()
	serverRandom := make([]byte, 16)
	rand.Read(serverRandom)
	if !known {
		// Zeros are no record header, whatever the appearance.
		_, err = conn.Write(append(serverRandom, make([]byte, 64)...))
		if err == nil {
			err = io.EOF
		}
		return nil, err
	}
	server.UnitedKey = append(append([]byte{}, pfsKey...), nfsKey...)
	server.PeerAEAD = NewAEAD(sealedTicket, server.UnitedKey, server.UseAES)
	server.AEAD = NewAEAD(serverRandom, server.UnitedKey, server.UseAES)
	if _, err = conn.Write(serverRandom); err != nil {
		return nil, err
	}
	if s.xorMode == 2 {
		server.Conn = NewXorConn(conn, NewCTR(server.UnitedKey, serverRandom), NewCTR(server.UnitedKey, iv), 0, 0)
	}
	return server, nil
}

// echo accepts one connection and echoes it until it ends.
func (s *testServer) echo(conn net.Conn) {
	defer conn.Close()
	// The client writes before it reads; drain it so that a refusal on the
	// synchronous pipe does not block both.
	server, err := s.accept(conn)
	if err != nil {
		io.Copy(io.Discard, conn)
		return
	}
	io.Copy(server, server)
}

func dialTestServer(t *testing.T, server *testServer) net.Conn {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	accepted := make(chan struct{})
	go func() {
		defer close(accepted)
		conn, err := listener.Accept()
		if err == nil {
			go server.echo(conn)
		}
	}()
	conn, err := net.Dial("tcp", listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	<-accepted
	conn.SetDeadline(time.Now().Add(10 * time.Second))
	t.Cleanup(func() { conn.Close() })
	return conn
}

func echoThrough(client *ClientInstance, conn net.Conn) error {
	encrypted, err := client.Handshake(conn)
	if err != nil {
		return fmt.Errorf("handshake: %w", err)
	}
	// More than one record each way.
	payload := make([]byte, 3*8192+100)
	rand.Read(payload)
	if _, err = encrypted.Write(payload); err != nil {
		return fmt.Errorf("write: %w", err)
	}
	received := make([]byte, len(payload))
	if _, err = io.ReadFull(encrypted, received); err != nil {
		return fmt.Errorf("read: %w", err)
	}
	if !bytes.Equal(received, payload) {
		return fmt.Errorf("echo mismatch")
	}
	return nil
}

// SPEC 032 §4.4, §4.5: the full handshake and the ticket reconnect carry data
// in every appearance; a ticket the server forgot costs one failed connection
// and then a full handshake.
func TestHandshake_LX(t *testing.T) {
	for xorMode, appearance := range []string{"native", "xorpub", "random"} {
		for _, keyType := range []string{"x25519", "mlkem768"} {
			for seconds, rtt := range []string{"1rtt", "0rtt"} {
				t.Run(appearance+"/"+keyType+"/"+rtt, func(t *testing.T) {
					server := &testServer{xorMode: uint32(xorMode), tickets: make(map[[16]byte][]byte)}
					var err error
					if keyType == "x25519" {
						server.x25519Key, err = ecdh.X25519().GenerateKey(rand.Reader)
					} else {
						server.mlkemKey, err = mlkem.GenerateKey768()
					}
					if err != nil {
						t.Fatal(err)
					}
					client := &ClientInstance{}
					err = client.Init([][]byte{server.publicKey()}, uint32(xorMode), uint32(seconds), "100-111-1111.100-1-5.50-0-333")
					if err != nil {
						t.Fatal(err)
					}
					for i := 0; i < 2; i++ {
						if err = echoThrough(client, dialTestServer(t, server)); err != nil {
							t.Fatalf("connection %d: %v", i, err)
						}
					}
					full, resumed := server.counts()
					if full+resumed != 2 || resumed != seconds {
						t.Fatalf("%d full and %d resumed handshakes", full, resumed)
					}
					if rtt == "1rtt" {
						return
					}
					server.forgetTickets()
					if err = echoThrough(client, dialTestServer(t, server)); err == nil {
						t.Fatal("a forgotten ticket was accepted")
					}
					if err = echoThrough(client, dialTestServer(t, server)); err != nil {
						t.Fatalf("after a forgotten ticket: %v", err)
					}
					if full, _ = server.counts(); full != 2 {
						t.Fatalf("%d full handshakes, want 2", full)
					}
				})
			}
		}
	}
}
