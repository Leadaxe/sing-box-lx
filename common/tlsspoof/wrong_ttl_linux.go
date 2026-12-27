//go:build linux

package tlsspoof

import (
	"io"
	"net"
	"os"
	"sync"
	"syscall"
	"time"

	"github.com/sagernet/sing/common/control"
	E "github.com/sagernet/sing/common/exceptions"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"golang.org/x/sys/unix"
)

const (
	// Value of TCP_ESTABLISHED from include/net/tcp_states.h; not exported by golang.org/x/sys/unix.
	tcpEstablished = 1

	wrongTTLWaitTimeout    = time.Second
	wrongTTLMinSettleDelay = 2 * time.Millisecond
	wrongTTLMaxSettleDelay = 5 * time.Millisecond
)

type wrongTTLSpoofer struct {
	conn          *net.TCPConn
	writeCounters []N.CountFunc
	serverName    string
	ttl           uint8
	done          chan struct{}
	closeOnce     sync.Once
}

func newWrongTTLSpoofer(conn net.Conn, options Options) (prefixWriter, error) {
	writer, writeCounters := N.UnwrapCountWriter(conn, nil)
	tcpConn, loaded := N.CastWriter[*net.TCPConn](writer)
	if !loaded {
		return nil, E.New("tls_spoof: wrong-ttl requires a direct TCP connection")
	}
	ttl := options.TTL
	if ttl == 0 {
		ttl = defaultWrongTTL
	}
	return &wrongTTLSpoofer{
		conn:          tcpConn,
		writeCounters: writeCounters,
		serverName:    options.ServerName,
		ttl:           ttl,
		done:          make(chan struct{}),
	}, nil
}

func (s *wrongTTLSpoofer) WritePrefix(fake, real []byte) (int, bool, error) {
	remoteAddr := M.AddrFromNet(s.conn.RemoteAddr()).Unmap()
	if !remoteAddr.IsValid() {
		return 0, false, E.New("invalid remote address")
	}
	rawConn, err := s.conn.SyscallConn()
	if err != nil {
		return 0, false, err
	}
	info, queued, err := wrongTTLQueue(rawConn)
	if err != nil {
		return 0, false, err
	}
	if info.State != tcpEstablished {
		return 0, false, E.New("TCP connection is not established")
	}
	if queued != 0 {
		return 0, false, E.New("wrong-ttl requires an empty TCP send queue")
	}
	if info.Snd_mss == 0 {
		return 0, false, E.New("TCP MSS is zero")
	}
	mss := min(int(info.Snd_mss), maxTLSRecordSize)
	maxLen := min(len(real), mss)
	preferredMax := maxLen
	if len(real) > 1 {
		preferredMax = min(len(real)-1, mss)
	}
	payload := fake
	if len(payload) > preferredMax {
		payload, err = buildMinimalFakeClientHello(s.serverName)
		if err != nil {
			return 0, false, err
		}
		if len(payload) > maxLen {
			return 0, false, E.New("fake ClientHello exceeds available first segment size: ", len(payload), " > ", maxLen)
		}
	}
	targetLen := max(preferredMax, len(payload))
	if targetLen-len(payload) >= 4 {
		payload, err = padFakeClientHello(payload, targetLen)
		if err != nil {
			return 0, false, err
		}
	}
	// For IPv4-mapped IPv6 sockets Linux transmits via inet_sk->uc_ttl (SOL_IP)
	// and ignores ipv6_pinfo->hop_limit.
	level, option := unix.IPPROTO_IP, unix.IP_TTL
	if remoteAddr.Is6() {
		level, option = unix.IPPROTO_IPV6, unix.IPV6_UNICAST_HOPS
	}
	originalTTL, err := control.Raw0(rawConn, func(raw uintptr) (int, error) {
		fd := int(raw)
		ttl, err := unix.GetsockoptInt(fd, level, option)
		if err != nil {
			return 0, E.Cause(err, "get TCP hop limit")
		}
		err = unix.SetsockoptInt(fd, level, option, int(s.ttl))
		if err != nil {
			return 0, E.Cause(err, "set TCP hop limit")
		}
		return ttl, nil
	})
	if err != nil {
		return 0, false, err
	}
	n, overwriteFailed, err := s.sendPrefix(rawConn, payload, real)
	var restoreErr error
	if !overwriteFailed {
		restoreErr = control.Raw(rawConn, func(fd uintptr) error {
			return unix.SetsockoptInt(int(fd), level, option, originalTTL)
		})
	}
	abort := overwriteFailed || restoreErr != nil || (n > 0 && err != nil)
	if abort {
		_ = s.conn.SetLinger(0)
	}
	if n > 0 {
		for _, counter := range s.writeCounters {
			counter(int64(n))
		}
	}
	return n, abort, E.Append(err, restoreErr, func(err error) error {
		return E.Cause(err, "restore TCP hop limit")
	})
}

func (s *wrongTTLSpoofer) sendPrefix(rawConn syscall.RawConn, fake, real []byte) (n int, overwriteFailed bool, err error) {
	memFD, err := unix.MemfdCreate("tls-spoof", unix.MFD_CLOEXEC)
	if err != nil {
		return 0, false, E.Cause(err, "memfd_create")
	}
	defer func() {
		err = E.Errors(err, unix.Close(memFD))
	}()
	err = pwriteAll(memFD, fake, 0)
	if err != nil {
		return 0, false, E.Cause(err, "write fake ClientHello to memfd")
	}
	var (
		sent    int
		sendErr error
		offset  int64
	)
	err = rawConn.Write(func(fd uintptr) bool {
		for {
			written, callErr := unix.Sendfile(int(fd), memFD, &offset, len(fake)-sent)
			if written > 0 {
				sent += written
				if sent == len(fake) {
					return true
				}
			}
			if callErr == unix.EINTR || (written > 0 && callErr == nil) {
				continue
			}
			if callErr == unix.EAGAIN {
				return false
			}
			sendErr = callErr
			return true
		}
	})
	n = sent
	if n > 0 {
		defer func() {
			// shmem_write_begin mutates the pinned sendfile folio in place so
			// TCP retransmissions read the real bytes with fresh CHECKSUM_PARTIAL.
			overwriteErr := pwriteAll(memFD, real[:n], 0)
			if overwriteErr != nil {
				overwriteFailed = true
				err = E.Append(err, overwriteErr, func(e error) error {
					return E.Cause(e, "overwrite memfd with real ClientHello")
				})
			}
		}()
	}
	if err != nil {
		return n, false, err
	}
	if sendErr != nil {
		return n, false, E.Cause(sendErr, "sendfile")
	}
	if n != len(fake) {
		return n, false, io.ErrShortWrite
	}
	info, err := s.waitForTransmit(rawConn, n)
	if err != nil {
		return n, false, err
	}
	// TCP_INFO.Notsent_bytes reaches 0 at L4->qdisc handoff while the cloned
	// skb still shares the memfd folio inside the NIC TX ring.
	settleDelay := min(max(time.Duration(info.Rtt)*time.Microsecond/4, wrongTTLMinSettleDelay), wrongTTLMaxSettleDelay)
	if err = s.sleepInterruptible(settleDelay); err != nil {
		return n, false, err
	}
	info, queued, err := wrongTTLQueue(rawConn)
	if err != nil {
		return n, false, err
	}
	if info.State != tcpEstablished {
		return n, false, E.New("TCP connection closed during wrong-ttl")
	}
	if queued < n {
		return n, false, E.New("fake ClientHello was acknowledged, try a lower spoof_ttl")
	}
	if info.Unacked == 0 {
		return n, false, E.New("fake ClientHello is not in flight")
	}
	return n, false, nil
}

func (s *wrongTTLSpoofer) waitForTransmit(rawConn syscall.RawConn, n int) (*unix.TCPInfo, error) {
	deadline := time.Now().Add(wrongTTLWaitTimeout)
	for {
		info, queued, err := wrongTTLQueue(rawConn)
		if err != nil {
			return nil, err
		}
		if info.State != tcpEstablished {
			return nil, E.New("TCP connection closed during wrong-ttl")
		}
		if queued < n {
			return nil, E.New("fake ClientHello was acknowledged, try a lower spoof_ttl")
		}
		if info.Notsent_bytes == 0 {
			if info.Unacked == 0 {
				return nil, E.New("fake ClientHello is not in flight")
			}
			return info, nil
		}
		if !time.Now().Before(deadline) {
			return nil, E.Cause(os.ErrDeadlineExceeded, "wait for fake ClientHello transmission")
		}
		if err = s.sleepInterruptible(time.Millisecond); err != nil {
			return nil, err
		}
	}
}

func (s *wrongTTLSpoofer) sleepInterruptible(d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-s.done:
		return net.ErrClosed
	}
}

// Android untrusted_app SELinux blocks SIOCOUTQNSD, so unsent bytes are read
// from TCP_INFO.Notsent_bytes (present since Linux 4.6) alongside TIOCOUTQ.
func wrongTTLQueue(rawConn syscall.RawConn) (info *unix.TCPInfo, queued int, err error) {
	writeErr := rawConn.Write(func(fd uintptr) bool {
		info, err = unix.GetsockoptTCPInfo(int(fd), unix.IPPROTO_TCP, unix.TCP_INFO)
		if err != nil {
			err = E.Cause(err, "read TCP_INFO")
			return true
		}
		queued, err = unix.IoctlGetInt(int(fd), unix.TIOCOUTQ)
		if err != nil {
			err = E.Cause(err, "read TIOCOUTQ")
		}
		return true
	})
	if writeErr != nil {
		return nil, 0, writeErr
	}
	return
}

func pwriteAll(fd int, data []byte, offset int64) error {
	for len(data) > 0 {
		written, err := unix.Pwrite(fd, data, offset)
		if err == unix.EINTR {
			continue
		}
		if err != nil {
			return err
		}
		if written == 0 {
			return io.ErrShortWrite
		}
		data = data[written:]
		offset += int64(written)
	}
	return nil
}

func (s *wrongTTLSpoofer) Cancel() {
	s.closeOnce.Do(func() {
		close(s.done)
	})
}

func (s *wrongTTLSpoofer) Close() error {
	s.Cancel()
	return nil
}
