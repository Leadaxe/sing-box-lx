package libbox

import (
	"context"

	"github.com/sagernet/sing-box/daemon"
	E "github.com/sagernet/sing/common/exceptions"

	"google.golang.org/protobuf/types/known/emptypb"
)

// ClearDNSCache clears the DNS cache of the running core (SPEC 172): the
// cache of answers, the system DNS cache and the reverse mapping. FakeIP is
// not touched. Works without clash_api in the config.
func (c *CommandClient) ClearDNSCache() error {
	_, err := callWithResult(c, func(ctx context.Context, client daemon.StartedServiceClient) (*emptypb.Empty, error) {
		return client.ClearDNSCache(ctx, &emptypb.Empty{})
	})
	if err != nil {
		return E.Cause(err, "clear DNS cache")
	}
	return nil
}
