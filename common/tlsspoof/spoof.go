package tlsspoof

import (
	"net"
	"sync"
	"sync/atomic"
	"time"

	C "github.com/sagernet/sing-box/constant"
	E "github.com/sagernet/sing/common/exceptions"
)

type Method int

const (
	MethodWrongSequence Method = iota
	MethodWrongChecksum
	MethodWrongAcknowledgment
	MethodWrongMD5Sig
	MethodWrongTimestamp
	MethodWrongTTL
)

const (
	MethodNameWrongSequence       = "wrong-sequence"
	MethodNameWrongChecksum       = "wrong-checksum"
	MethodNameWrongAcknowledgment = "wrong-ack"
	MethodNameWrongMD5Sig         = "wrong-md5"
	MethodNameWrongTimestamp      = "wrong-timestamp"
	MethodNameWrongTTL            = "wrong-ttl"

	defaultWrongTTL uint8 = 6
)

type Options struct {
	ServerName string
	Method     Method
	TTL        uint8
}

func ParseOptions(spoof, method string, ttl uint8) (Options, error) {
	if spoof == "" {
		if method != "" {
			return Options{}, E.New("spoof_method requires spoof")
		}
		if ttl != 0 {
			return Options{}, E.New("spoof_ttl requires spoof")
		}
		return Options{}, nil
	}
	if !PlatformSupported {
		return Options{}, E.New("tls_spoof is not supported on this platform")
	}
	parsedMethod, err := ParseMethod(method)
	if err != nil {
		return Options{}, err
	}
	options := Options{
		ServerName: spoof,
		Method:     parsedMethod,
	}
	if parsedMethod == MethodWrongTTL {
		if ttl == 0 {
			options.TTL = defaultWrongTTL
		} else {
			options.TTL = ttl
		}
	} else if ttl != 0 {
		return Options{}, E.New("spoof_ttl requires spoof_method wrong-ttl")
	}
	return options, nil
}

func (o Options) CheckFragment(hasFragment bool) error {
	if o.ServerName != "" && C.IsLinux && o.Method == MethodWrongTTL && hasFragment {
		return E.New("wrong-ttl and TLS fragmentation are mutually exclusive on Linux and Android")
	}
	return nil
}

func ParseMethod(s string) (Method, error) {
	switch s {
	case "":
		if C.IsAndroid {
			return MethodWrongTTL, nil
		}
		return MethodWrongSequence, nil
	case MethodNameWrongSequence:
		return MethodWrongSequence, nil
	case MethodNameWrongChecksum:
		return MethodWrongChecksum, nil
	case MethodNameWrongAcknowledgment:
		return MethodWrongAcknowledgment, nil
	case MethodNameWrongMD5Sig:
		return MethodWrongMD5Sig, nil
	case MethodNameWrongTimestamp:
		return MethodWrongTimestamp, nil
	case MethodNameWrongTTL:
		return MethodWrongTTL, nil
	default:
		return 0, E.New("tls_spoof: unknown method: ", s)
	}
}

func (m Method) String() string {
	switch m {
	case MethodWrongSequence:
		return MethodNameWrongSequence
	case MethodWrongChecksum:
		return MethodNameWrongChecksum
	case MethodWrongAcknowledgment:
		return MethodNameWrongAcknowledgment
	case MethodWrongMD5Sig:
		return MethodNameWrongMD5Sig
	case MethodWrongTimestamp:
		return MethodNameWrongTimestamp
	case MethodWrongTTL:
		return MethodNameWrongTTL
	default:
		return "unknown"
	}
}

type prefixWriter interface {
	WritePrefix(fake, real []byte) (consumed int, abort bool, err error)
	Cancel()
	Close() error
}

type rawSpoofer interface {
	Inject(payload []byte) error
	Close() error
}

type rawPrefixWriter struct {
	rawSpoofer
}

func (w rawPrefixWriter) WritePrefix(fake, real []byte) (int, bool, error) {
	return 0, false, w.Inject(fake)
}

func (w rawPrefixWriter) Cancel() {
	if canceler, ok := w.rawSpoofer.(interface{ Cancel() }); ok {
		canceler.Cancel()
	}
}

type Conn struct {
	net.Conn
	spoofer          prefixWriter
	fakeHello        []byte
	access           sync.Mutex
	injected         atomic.Bool
	closed           atomic.Bool
	failedErr        error
	closeOnce        sync.Once
	closeErr         error
	spooferCloseOnce sync.Once
	spooferCloseErr  error
}

func NewConn(conn net.Conn, options Options) (*Conn, error) {
	if options.Method == MethodWrongTTL && options.TTL == 0 {
		options.TTL = defaultWrongTTL
	}
	fakeHello, err := buildFakeClientHello(options.ServerName)
	if err != nil {
		return nil, E.Cause(err, "tls_spoof: build fake ClientHello")
	}
	spoofer, err := newPrefixWriter(conn, options)
	if err != nil {
		return nil, err
	}
	return &Conn{
		Conn:      conn,
		spoofer:   spoofer,
		fakeHello: fakeHello,
	}, nil
}

func (c *Conn) Write(b []byte) (n int, err error) {
	if c.injected.Load() || len(b) == 0 {
		return c.Conn.Write(b)
	}
	c.access.Lock()
	if c.injected.Load() {
		c.access.Unlock()
		return c.Conn.Write(b)
	}
	if c.closed.Load() {
		c.access.Unlock()
		return 0, net.ErrClosed
	}
	if c.failedErr != nil {
		failedErr := c.failedErr
		c.access.Unlock()
		return 0, failedErr
	}
	consumed, abort, writeErr := c.spoofer.WritePrefix(c.fakeHello, b)
	if writeErr != nil {
		c.failedErr = E.Cause(writeErr, "tls_spoof: inject")
		c.spoofer.Cancel()
		closeErr := c.closeSpoofer()
		if abort {
			_ = c.closeConn()
		}
		c.access.Unlock()
		return consumed, E.Append(c.failedErr, closeErr, func(e error) error {
			return E.Cause(e, "tls_spoof: close spoofer")
		})
	}
	if consumed < len(b) {
		n, err = c.Conn.Write(b[consumed:])
	}
	c.injected.Store(true)
	c.access.Unlock()
	if err != nil {
		c.spoofer.Cancel()
	}
	closeErr := c.closeSpoofer()
	if err == nil && closeErr != nil {
		err = E.Cause(closeErr, "tls_spoof: close spoofer")
	}
	return consumed + n, err
}

func (c *Conn) closeConn() error {
	c.closeOnce.Do(func() {
		c.closeErr = c.Conn.Close()
	})
	return c.closeErr
}

func (c *Conn) closeSpoofer() error {
	c.spooferCloseOnce.Do(func() {
		c.spooferCloseErr = c.spoofer.Close()
	})
	return c.spooferCloseErr
}

func (c *Conn) Close() error {
	c.closed.Store(true)
	c.spoofer.Cancel()
	if !c.access.TryLock() {
		_ = c.Conn.SetWriteDeadline(time.Now())
		c.access.Lock()
	}
	defer c.access.Unlock()
	return E.Append(c.closeConn(), c.closeSpoofer(), func(e error) error {
		return E.Cause(e, "tls_spoof: close spoofer")
	})
}

func (c *Conn) ReaderReplaceable() bool {
	return true
}

func (c *Conn) WriterReplaceable() bool {
	return c.injected.Load()
}

func (c *Conn) Upstream() any {
	return c.Conn
}
