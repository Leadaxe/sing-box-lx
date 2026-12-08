//go:build with_lx_command

package main

import (
	"github.com/spf13/cobra"
	"google.golang.org/protobuf/types/known/emptypb"
)

// lx: SPEC 172 — clear the DNS cache of the running core over the command
// API, for a core that runs without clash_api.

var commandAPIDNS = &cobra.Command{
	Use:   "dns",
	Short: "DNS of the running core",
}

var commandAPIDNSClearCache = &cobra.Command{
	Use:   "clear-cache",
	Short: "Clear the DNS cache (FakeIP is not touched)",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		clientConn, client, err := createAPIClient()
		if err != nil {
			return err
		}
		defer clientConn.Close()
		_, err = client.ClearDNSCache(globalCtx, &emptypb.Empty{})
		return err
	},
}

func init() {
	commandAPIDNS.AddCommand(commandAPIDNSClearCache)
	commandAPIRoot.AddCommand(commandAPIDNS)
}
