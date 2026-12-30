//go:build with_lxd

package main

import (
	"fmt"
	"slices"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/lxd"

	"github.com/spf13/cobra"
)

// lx: SPEC 219 — the administrator's switch of what the core's config may use,
// security.allowed_features of daemon.json. It needs the rights to that file.

var commandLxdFeature = &cobra.Command{
	Use:   "feature",
	Short: "Allow or deny what the core's config may use on this machine (daemon.json, needs sudo for a system service)",
}

func init() {
	commandLxd.AddCommand(commandLxdFeature)
	commandLxdFeature.AddCommand(&cobra.Command{
		Use:   "list",
		Short: "List the features and whether each is allowed",
		Args:  cobra.NoArgs,
		Run: func(cmd *cobra.Command, args []string) {
			if err := lxdFeatureList(cmd); err != nil {
				log.Fatal(err)
			}
		},
	})
	for _, action := range []struct {
		name  string
		short string
		allow bool
	}{
		{"allow", "Allow a feature", true},
		{"deny", "Deny a feature", false},
	} {
		commandLxdFeature.AddCommand(&cobra.Command{
			Use:       action.name + " <name>",
			Short:     action.short,
			Args:      cobra.ExactArgs(1),
			ValidArgs: adapter.SecurityFeatureNamesLx(),
			Run: func(cmd *cobra.Command, args []string) {
				if err := lxdFeatureSet(cmd, args[0], action.allow); err != nil {
					log.Fatal(err)
				}
			},
		})
	}
}

func lxdFeatureList(cmd *cobra.Command) error {
	stateDir, err := clientStateDir(cmd)
	if err != nil {
		return err
	}
	config, _, err := lxd.LoadDaemonConfig(stateDir)
	if err != nil {
		return err
	}
	for _, name := range adapter.SecurityFeatureNamesLx() {
		state := "denied"
		if slices.Contains(config.AllowedFeatures, name) {
			state = "allowed"
		}
		fmt.Printf("%-30s %s\n", name, state)
	}
	return nil
}

func lxdFeatureSet(cmd *cobra.Command, name string, allow bool) error {
	stateDir, err := clientStateDir(cmd)
	if err != nil {
		return err
	}
	changed, err := lxd.SetFeature(stateDir, name, allow)
	if err != nil {
		return err
	}
	if !changed {
		fmt.Println(name, "is set so already")
		return nil
	}
	fmt.Println("daemon.json is updated; restart the daemon for it to take effect")
	return nil
}
