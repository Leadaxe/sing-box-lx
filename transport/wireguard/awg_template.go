//go:build with_awg

package wireguard

// The packet templates i1..i5 of AmneziaWG ("controlled packet sequence"):
// <b 0xHEX> static bytes, <r N> random bytes, <rc N> random letters, <rd N>
// random digits, <t> the Unix time, <c> the packet counter. The tags and the
// output are those of amneziawg-go (device/obf*.go), Copyright (C) WireGuard LLC
// and Amnezia, MIT; <c> is that of amneziawg-linux-kernel-module (SPEC 209).
// <d>, <ds> and <dz N> stand there for the payload a template wraps, and a
// template of i1..i5 wraps none.

import (
	crand "crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"math"
	"strconv"
	"strings"
	"time"

	E "github.com/sagernet/sing/common/exceptions"
)

type (
	packetTemplate []templatePart
	templatePart   func(packet []byte, counter uint32) []byte
)

// build makes a packet; counter goes into every <c> of it.
func (t packetTemplate) build(counter uint32) []byte {
	var packet []byte
	for _, part := range t {
		packet = part(packet, counter)
	}
	return packet
}

func parsePacketTemplate(spec string) (packetTemplate, error) {
	var template packetTemplate
	for remaining := spec; ; {
		_, rest, found := strings.Cut(remaining, "<")
		if !found {
			return template, nil
		}
		tag, rest, closed := strings.Cut(rest, ">")
		if !closed {
			return nil, E.New("missing enclosing >")
		}
		remaining = rest
		fields := strings.Fields(tag)
		if len(fields) == 0 {
			return nil, E.New("empty tag")
		}
		argument := ""
		if len(fields) > 1 {
			argument = fields[1]
		}
		part, err := parseTemplateTag(fields[0], argument)
		if err != nil {
			return nil, E.Cause(err, "tag <", fields[0], ">")
		}
		template = append(template, part)
	}
}

func parseTemplateTag(name, argument string) (templatePart, error) {
	switch name {
	case "b":
		argument = strings.TrimPrefix(argument, "0x")
		if argument == "" {
			return nil, E.New("empty argument")
		}
		content, err := hex.DecodeString(argument)
		if err != nil {
			return nil, err
		}
		return func(packet []byte, _ uint32) []byte { return append(packet, content...) }, nil
	case "c":
		if argument != "" {
			return nil, E.New("unexpected argument")
		}
		return binary.BigEndian.AppendUint32, nil
	case "t":
		return func(packet []byte, _ uint32) []byte {
			return binary.BigEndian.AppendUint32(packet, uint32(time.Now().Unix()))
		}, nil
	case "d", "ds":
		return func(packet []byte, _ uint32) []byte { return packet }, nil
	}
	alphabet := ""
	switch name {
	case "r", "dz":
	case "rc":
		alphabet = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"
	case "rd":
		alphabet = "0123456789"
	default:
		return nil, E.New("unknown tag")
	}
	length, err := strconv.Atoi(argument)
	if err != nil {
		return nil, err
	}
	// A negative length would panic and a huge one take the memory at the
	// handshake.
	if length < 0 || length > math.MaxUint16 {
		return nil, E.New("length ", length, " out of range [0, ", math.MaxUint16, "]")
	}
	return func(packet []byte, _ uint32) []byte {
		start := len(packet)
		packet = append(packet, make([]byte, length)...)
		if name == "dz" { // the length of the wrapped payload: none
			return packet
		}
		part := packet[start:]
		crand.Read(part)
		if alphabet != "" {
			for i := range part {
				part[i] = alphabet[int(part[i])%len(alphabet)]
			}
		}
		return packet
	}, nil
}

func parseUint32(value string) (uint32, error) {
	parsed, err := strconv.ParseUint(value, 10, 32)
	return uint32(parsed), err
}
