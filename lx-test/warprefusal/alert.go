// Package warprefusal plays the server side of a refusal Go's crypto/tls does
// not send (lx: SPEC 110 §15, G13).
package warprefusal

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/sha256"
	"crypto/tls"
	"encoding/binary"
	"encoding/hex"
	"io"
	"net"
	"strings"

	E "github.com/sagernet/sing/common/exceptions"

	"golang.org/x/crypto/chacha20poly1305"
)

// CertificateUnknown is the alert WARP refuses the client certificate with.
const CertificateUnknown = 46

// ListenAlert accepts TLS 1.3 connections on a free port of loopback: each one
// completes its handshake, gets the alert and is closed, as WARP does over
// HTTP/2 when it does not accept the registration. onAccept, when not nil, runs
// before the alert.
func ListenAlert(certificate tls.Certificate, alert byte, onAccept func()) (net.Listener, error) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				_ = sendAlert(conn, certificate, alert, onAccept)
			}()
		}
	}()
	return listener, nil
}

func sendAlert(conn net.Conn, certificate tls.Certificate, alert byte, onAccept func()) error {
	var keyLog bytes.Buffer
	tlsConn := tls.Server(conn, &tls.Config{
		Certificates: []tls.Certificate{certificate},
		NextProtos:   []string{"h2"},
		MinVersion:   tls.VersionTLS13,
		// No ticket: the alert is the first record under the traffic key.
		SessionTicketsDisabled: true,
		KeyLogWriter:           &keyLog,
	})
	err := tlsConn.Handshake()
	if err != nil {
		return err
	}
	if onAccept != nil {
		onAccept()
	}
	record, err := alertRecord(tlsConn.ConnectionState().CipherSuite, keyLog.String(), alert)
	if err != nil {
		return err
	}
	_, err = conn.Write(record)
	if err != nil {
		return err
	}
	// A close with unread data would reset the connection, and the client might
	// lose the alert.
	err = conn.(*net.TCPConn).CloseWrite()
	if err != nil {
		return err
	}
	_, err = io.Copy(io.Discard, conn)
	return err
}

// alertRecord is the first encrypted record of the server (RFC 8446, 5.2 and
// 7.3).
func alertRecord(cipherSuite uint16, keyLog string, alert byte) ([]byte, error) {
	var secret []byte
	for line := range strings.SplitSeq(keyLog, "\n") {
		if fields := strings.Fields(line); len(fields) == 3 && fields[0] == "SERVER_TRAFFIC_SECRET_0" {
			var err error
			secret, err = hex.DecodeString(fields[2])
			if err != nil {
				return nil, err
			}
		}
	}
	if secret == nil {
		return nil, E.New("no traffic secret")
	}
	var keySize int
	switch cipherSuite {
	case tls.TLS_AES_128_GCM_SHA256:
		keySize = 16
	case tls.TLS_CHACHA20_POLY1305_SHA256:
		keySize = chacha20poly1305.KeySize
	default:
		return nil, E.New("unexpected cipher suite: ", tls.CipherSuiteName(cipherSuite))
	}
	key, err := expandLabel(secret, "key", keySize)
	if err != nil {
		return nil, err
	}
	nonce, err := expandLabel(secret, "iv", 12) // of the record number 0
	if err != nil {
		return nil, err
	}
	var aead cipher.AEAD
	if cipherSuite == tls.TLS_AES_128_GCM_SHA256 {
		block, blockErr := aes.NewCipher(key)
		if blockErr != nil {
			return nil, blockErr
		}
		aead, err = cipher.NewGCM(block)
	} else {
		aead, err = chacha20poly1305.New(key)
	}
	if err != nil {
		return nil, err
	}
	const alertType, applicationDataType, fatal = 21, 23, 2
	plaintext := []byte{fatal, alert, alertType}
	header := []byte{applicationDataType, 3, 3, 0, 0}
	binary.BigEndian.PutUint16(header[3:], uint16(len(plaintext)+aead.Overhead()))
	return aead.Seal(header, nonce, plaintext, header), nil
}

func expandLabel(secret []byte, label string, size int) ([]byte, error) {
	label = "tls13 " + label
	info := binary.BigEndian.AppendUint16(nil, uint16(size))
	info = append(info, byte(len(label)))
	info = append(info, label...)
	info = append(info, 0) // no context
	return hkdf.Expand(sha256.New, secret, string(info), size)
}
