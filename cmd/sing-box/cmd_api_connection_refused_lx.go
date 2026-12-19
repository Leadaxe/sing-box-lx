//go:build with_lx_command

package main

import (
	"strconv"

	"github.com/sagernet/sing-box/daemon"
	E "github.com/sagernet/sing/common/exceptions"

	mDNS "github.com/miekg/dns"
	"github.com/spf13/cobra"
)

// lx: SPEC 189 — what the reject rules of the running core ended.

var commandAPIConnectionRefused = &cobra.Command{
	Use:   "refused",
	Short: "List connections and DNS queries ended by a reject rule",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		clientConn, client, err := createAPIClient()
		if err != nil {
			return err
		}
		defer clientConn.Close()
		stream, err := client.SubscribeConnections(globalCtx, &daemon.SubscribeConnectionsRequest{IncludeRefused: true})
		if err != nil {
			return err
		}
		update, err := stream.Recv()
		if err != nil {
			return err
		}
		if !update.GetRefusedIncluded() {
			return E.New("the core does not report refused connections")
		}
		table := tableWriter{
			header:       []string{"LAST", "COUNT", "NETWORK", "SOURCE", "DESTINATION", "PROCESS", "METHOD", "RULE"},
			emptyMessage: "no refused connections",
		}
		for _, event := range update.GetEvents() {
			connection := event.GetConnection()
			refused := connection.GetRefused()
			if refused == nil {
				continue
			}
			destination := connectionDestination(connection)
			if refused.QueryType != 0 {
				destination += " " + mDNS.Type(refused.QueryType).String()
			}
			table.addRow(
				formatConnectionTime(refused.LastAt),
				strconv.FormatInt(refused.Count, 10),
				connection.Network,
				connection.Source,
				destination,
				connectionColumns["process"].value(connection, nil),
				refused.Method,
				"["+strconv.Itoa(int(refused.RuleIndex))+"] "+connection.Rule,
			)
		}
		table.flush()
		return nil
	},
}

func init() {
	commandAPIConnection.AddCommand(commandAPIConnectionRefused)
}
