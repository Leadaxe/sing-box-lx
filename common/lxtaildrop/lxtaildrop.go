// Package lxtaildrop carries the daemon's hook into the core's Taildrop
// receiver (lx: SPEC 181 §5.1). Outside the daemon (libbox, the CLI) the hook
// is nil and received files keep the upstream owner and mode.
package lxtaildrop

import "os"

// FileCreated is called with every file the core creates in a Taildrop folder
// (the partial file of a receive, also on a resumed receive), right after it
// is opened. An error fails the receive. The daemon sets it before the core
// starts and gives the file to tailscale.taildrop_owner with mode 0600.
var FileCreated func(file *os.File) error
