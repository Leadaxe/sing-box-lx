package tlsspoof

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/binary"

	"github.com/sagernet/sing/common/bufio"
	E "github.com/sagernet/sing/common/exceptions"
)

const (
	tlsRecordTypeHandshake  = 0x16
	tlsHandshakeClientHello = 0x01
	tlsExtensionPadding     = 0x0015
	tlsCipherECDHEAES128GCM = 0xc02f
	maxTLSRecordPayload     = 16384
	maxTLSRecordSize        = 5 + maxTLSRecordPayload
)

// buildFakeClientHello drives crypto/tls against a write-only in-memory conn
// to capture a generated ClientHello. CurvePreferences pins classical groups
// to suppress Go's default X25519MLKEM768 hybrid key share; without this the
// post-quantum public key alone (~1184 bytes) pushes the record past one MSS,
// and middleboxes do not reassemble fragmented ClientHellos. The handshake
// error is discarded because the stub conn's Read returns immediately.
func buildFakeClientHello(sni string) ([]byte, error) {
	if sni == "" {
		return nil, E.New("empty sni")
	}
	var buf bytes.Buffer
	tlsConn := tls.Client(bufio.NewWriteOnlyConn(&buf), &tls.Config{
		ServerName: sni,
		// Order matches what browsers advertised before post-quantum.
		CurvePreferences:   []tls.CurveID{tls.X25519, tls.CurveP256, tls.CurveP384},
		MinVersion:         tls.VersionTLS12,
		MaxVersion:         tls.VersionTLS13,
		NextProtos:         []string{"h2", "http/1.1"},
		InsecureSkipVerify: true,
	})
	_ = tlsConn.HandshakeContext(context.Background())
	if buf.Len() == 0 {
		return nil, E.New("tls ClientHello not produced")
	}
	return buf.Bytes(), nil
}

func buildMinimalFakeClientHello(sni string) ([]byte, error) {
	if sni == "" {
		return nil, E.New("empty sni")
	}
	sniLen := len(sni)
	if sniLen > maxTLSRecordPayload-56 {
		return nil, E.New("sni too long")
	}
	extensionsLen := 9 + sniLen
	handshakeBodyLen := 2 + 32 + 1 + 4 + 2 + 2 + extensionsLen
	recordLen := 4 + handshakeBodyLen
	hello := make([]byte, 5+recordLen)

	hello[0] = tlsRecordTypeHandshake
	hello[1] = 0x03
	hello[2] = 0x01
	binary.BigEndian.PutUint16(hello[3:5], uint16(recordLen))

	hello[5] = tlsHandshakeClientHello
	hello[6] = byte(handshakeBodyLen >> 16)
	hello[7] = byte(handshakeBodyLen >> 8)
	hello[8] = byte(handshakeBodyLen)

	hello[9] = 0x03
	hello[10] = 0x03
	_, err := rand.Read(hello[11:43])
	if err != nil {
		return nil, err
	}
	hello[43] = 0x00
	binary.BigEndian.PutUint16(hello[44:46], 2)
	binary.BigEndian.PutUint16(hello[46:48], tlsCipherECDHEAES128GCM)
	hello[48] = 0x01
	hello[49] = 0x00
	binary.BigEndian.PutUint16(hello[50:52], uint16(extensionsLen))

	binary.BigEndian.PutUint16(hello[52:54], 0)
	binary.BigEndian.PutUint16(hello[54:56], uint16(5+sniLen))
	binary.BigEndian.PutUint16(hello[56:58], uint16(3+sniLen))
	hello[58] = 0x00
	binary.BigEndian.PutUint16(hello[59:61], uint16(sniLen))
	copy(hello[61:], sni)

	return hello, nil
}

func padFakeClientHello(hello []byte, targetLen int) ([]byte, error) {
	added := targetLen - len(hello)
	if added < 4 {
		return hello, nil
	}
	if len(hello) < 44 || hello[0] != tlsRecordTypeHandshake || hello[5] != tlsHandshakeClientHello {
		return nil, E.New("invalid fake ClientHello")
	}
	recordLen := int(binary.BigEndian.Uint16(hello[3:5]))
	if 5+recordLen != len(hello) {
		return nil, E.New("invalid fake ClientHello record length")
	}
	handshakeLen := int(hello[6])<<16 | int(hello[7])<<8 | int(hello[8])
	if 4+handshakeLen != recordLen {
		return nil, E.New("invalid fake ClientHello handshake length")
	}
	offset := 43
	offset += 1 + int(hello[offset])
	if offset+2 > len(hello) {
		return nil, E.New("invalid fake ClientHello cipher suites")
	}
	cipherSuitesLen := int(binary.BigEndian.Uint16(hello[offset:]))
	offset += 2 + cipherSuitesLen
	if offset+1 > len(hello) {
		return nil, E.New("invalid fake ClientHello compression methods")
	}
	offset += 1 + int(hello[offset])
	if offset+2 > len(hello) {
		return nil, E.New("invalid fake ClientHello extensions")
	}
	extLenOffset := offset
	extLen := int(binary.BigEndian.Uint16(hello[extLenOffset:]))
	if extLenOffset+2+extLen != len(hello) {
		return nil, E.New("invalid fake ClientHello extensions length")
	}
	if recordLen+added > maxTLSRecordPayload {
		return nil, E.New("padded fake ClientHello exceeds TLS record limit")
	}

	padded := make([]byte, targetLen)
	copy(padded, hello)
	newRecordLen := recordLen + added
	binary.BigEndian.PutUint16(padded[3:5], uint16(newRecordLen))
	newHandshakeLen := handshakeLen + added
	padded[6] = byte(newHandshakeLen >> 16)
	padded[7] = byte(newHandshakeLen >> 8)
	padded[8] = byte(newHandshakeLen)
	binary.BigEndian.PutUint16(padded[extLenOffset:extLenOffset+2], uint16(extLen+added))
	binary.BigEndian.PutUint16(padded[len(hello):], tlsExtensionPadding)
	binary.BigEndian.PutUint16(padded[len(hello)+2:], uint16(added-4))
	return padded, nil
}
