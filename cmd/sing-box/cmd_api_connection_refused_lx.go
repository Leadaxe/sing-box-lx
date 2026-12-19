//go:build with_lx_command

package main

import (
	"strconv"

	"github.com/sagernet/sing-box/daemon"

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
		stream, err := client.SubscribeRefused(globalCtx, &daemon.SubscribeRefusedRequest{})
		if err != nil {
			return err
		}
		update, err := stream.Recv()
		if err != nil {
			return err
		}
		table := tableWriter{
			header:       []string{"LAST", "COUNT", "NETWORK", "SOURCE", "DESTINATION", "PROCESS", "METHOD", "RULE"},
			emptyMessage: "no refused connections",
		}
		for _, entry := range update.GetEntries() {
			connection := &daemon.Connection{Destination: entry.Destination, Domain: entry.Domain, ProcessInfo: entry.ProcessInfo}
			destination := connectionDestination(connection)
			if entry.QueryType != 0 {
				destination += " " + mDNS.Type(entry.QueryType).String()
			}
			table.addRow(
				formatConnectionTime(entry.LastAt),
				strconv.FormatInt(entry.Count, 10),
				entry.Network,
				entry.Source,
				destination,
				connectionColumns["process"].value(connection, nil),
				entry.Method,
				"["+strconv.Itoa(int(entry.RuleIndex))+"] "+entry.Rule,
			)
		}
		table.flush()
		return nil
	},
}

func init() {
	commandAPIConnection.AddCommand(commandAPIConnectionRefused)
}
