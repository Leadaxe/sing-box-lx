//go:build !with_lx_command

package main

import "github.com/sagernet/sing-box/daemon"

// Build-tag twin of cmd_api_stun_lx.go (SPEC 139 §3.5): the server never sets
// the lx fields without with_lx_command.
func writeSTUNStageLx(*daemon.STUNTestProgress) bool { return false }
