//go:build with_lx_command

package main

import (
	"time"

	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/daemon"
	E "github.com/sagernet/sing/common/exceptions"
	F "github.com/sagernet/sing/common/format"

	"github.com/spf13/cobra"
	"google.golang.org/protobuf/types/known/emptypb"
)

// lx: SPEC 203 — the tunnel of masque-client endpoints, from GetMasqueStatus.

var commandAPIMasque = &cobra.Command{
	Use:   "masque [endpoint tag]",
	Short: "Show masque-client tunnels: state, HTTP version, last errors",
	Args:  cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		var tag string
		if len(args) > 0 {
			tag = args[0]
		}
		return runAPIMasque(tag)
	},
}

func init() {
	commandAPIRoot.AddCommand(commandAPIMasque)
}

func runAPIMasque(tag string) error {
	clientConn, client, err := createAPIClient()
	if err != nil {
		return err
	}
	defer clientConn.Close()
	var tags []string
	if tag != "" {
		tags = []string{tag}
	} else {
		outbounds, err := client.GetOutbounds(globalCtx, &emptypb.Empty{})
		if err != nil {
			return err
		}
		tags = masqueEndpointTags(outbounds.GetOutbounds())
	}
	table := tableWriter{
		header:       []string{"ENDPOINT", "STATE", "TRANSPORT", "CONNECTED", "OPENED THROUGH", "OVER UDP", "OVER HTTP/2", "MOVED", "FAILURE", "STAGE", "LAST ERROR", "HTTP/3 ERROR"},
		emptyMessage: "no masque-client endpoints",
	}
	now := time.Now()
	for _, endpointTag := range tags {
		endpoint, err := client.GetMasqueStatus(globalCtx, &daemon.MasqueStatusRequest{Tag: endpointTag})
		if err != nil {
			return E.Cause(err, endpointTag)
		}
		var connected string
		if endpoint.GetConnectedSinceUnix() != 0 {
			connected = formatHandshakeAge(now, endpoint.GetConnectedSinceUnix())
		}
		var moved string
		if endpoint.GetHandshakeDetourMoved() {
			moved = "yes"
		}
		table.addRow(endpoint.GetEndpointTag(), endpoint.GetState(), endpoint.GetTransport(), connected, endpoint.GetHandshakeDetour(),
			endpoint.GetHandshakeDetourUDP(), endpoint.GetHandshakeDetourTunnel(), moved, endpoint.GetHandshakeDetourFailure(), endpoint.GetHandshakeDetourStage(),
			formatMasqueError(now, endpoint.GetLastError(), endpoint.GetLastErrorUnix()),
			formatMasqueError(now, endpoint.GetHttp3Error(), endpoint.GetHttp3ErrorUnix()))
	}
	table.flush()
	return nil
}

func masqueEndpointTags(items []*daemon.GroupItem) []string {
	var tags []string
	for _, item := range items {
		if item.GetType() == C.TypeMASQUEClient {
			tags = append(tags, item.GetTag())
		}
	}
	return tags
}

func formatMasqueError(now time.Time, message string, unix int64) string {
	if message == "" {
		return ""
	}
	return F.ToString(formatHandshakeAge(now, unix), ": ", message)
}
