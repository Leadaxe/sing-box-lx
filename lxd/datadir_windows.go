//go:build with_lxd && windows

package lxd

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"time"

	E "github.com/sagernet/sing/common/exceptions"

	"golang.org/x/sys/windows"
)

// prepareDataDir brings <ProgramData>\sing-box-lxd to the norm of SPEC 103
// §2.3 before anything is written into it — daemon.json included: a file
// with the secret created under a foreign owner would inherit a foreign
// DACL. Top-down, every node through a handle opened without following
// links: the root is owned by Administrators with the protected DACL; a
// node below it out of the norm gets owner Administrators and an explicit
// protected DACL of its own — never an intermediate empty or inherited-only
// DACL, which could read as a NULL DACL before inheritance applies. Files the
// daemon created as SYSTEM with the inherited entries are in the norm and
// left alone. A reparse point or a hard-linked file inside
// refuses: changing an ACL through a link changes someone else's object, and
// the daemon's writes as SYSTEM would follow it. The warnings name who could
// read an existing daemon.json before (§4.2 p. 6).
//
// A root that another account made or may write into is not taken over: it is
// moved aside unread and a new one is made (claimDataRoot, SPEC 218 §4).
func prepareDataDir(out io.Writer, root string) ([]installWarning, error) {
	for _, privilege := range []string{"SeTakeOwnershipPrivilege", "SeRestorePrivilege"} {
		if err := enablePrivilege(privilege); err != nil {
			return nil, E.Cause(err, "take ownership of ", root)
		}
	}
	// Reading a tree whose DACL shuts administrators out needs backup
	// semantics; without the privilege the walk still takes ownership first.
	_ = enablePrivilege("SeBackupPrivilege")
	// What this process creates from here on, daemon.json included, belongs to
	// Administrators and not to the account that runs the command (SPEC 208).
	if err := createAsAdministrators(); err != nil {
		return nil, E.Cause(err, "make Administrators the owner of new files")
	}

	walker := &dataDirWalker{out: out, root: root}
	created, warnings, err := claimDataRoot(out, root)
	if err != nil {
		return nil, err
	}
	walker.changed = created
	_, statErr := os.Lstat(filepath.Join(root, "state", daemonConfigFile))
	hadSecret := statErr == nil
	if err := walker.walk(root, true); err != nil {
		return nil, err
	}
	for _, sub := range []string{"state", "logs"} {
		path := filepath.Join(root, sub)
		if _, err := os.Lstat(path); os.IsNotExist(err) {
			if err = createProtectedDir(path, dataDirSDDL); err != nil {
				return nil, E.Cause(err, "create ", path)
			}
			fmt.Fprintln(out, "lxd: created", path)
			walker.changed = true
		}
	}
	if !walker.changed {
		fmt.Fprintln(out, "lxd: data dir", root, "is protected")
	}
	if !hadSecret {
		return warnings, nil
	}
	for _, reader := range walker.readers {
		text := "WARN: " + reader.path + " was readable by " + principalName(reader.principal) +
			" before this install; rotate the admin secret in daemon.json and re-pair clients if the host is shared"
		fmt.Fprintln(out, text)
		warnings = append(warnings, installWarning{Code: warningStateDirForeign, Text: text})
	}
	return warnings, nil
}

// claimDataRoot leaves at root a directory of the service's own: an existing
// one that an administrative account made and nobody else may write into, or a
// new one with its owner and DACL from birth. Anything else under that name is
// renamed first, in one step and unread, to <root>.foreign-<unix time>; one
// that cannot be renamed refuses the install.
func claimDataRoot(out io.Writer, root string) (created bool, warnings []installWarning, err error) {
	for attempt := 0; attempt < 3; attempt++ {
		facts, readErr := readSecurityFacts(root)
		if errors.Is(readErr, fs.ErrNotExist) {
			if err = os.MkdirAll(filepath.Dir(root), 0o755); err != nil {
				return false, nil, E.Cause(err, "create ", filepath.Dir(root))
			}
			err = createProtectedDir(root, dataDirSDDL)
			if errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
				continue
			}
			if err != nil {
				return false, nil, E.Cause(err, "create ", root)
			}
			fmt.Fprintln(out, "lxd: created", root, "(Administrators, protected DACL)")
			return true, warnings, nil
		}
		other := "an account that denies administrators access"
		if readErr == nil {
			principal, foreign := dataRootForeign(facts)
			if !foreign {
				return false, warnings, nil
			}
			other = principalName(principal)
		} else if !errors.Is(readErr, windows.ERROR_ACCESS_DENIED) {
			return false, nil, readErr
		}
		aside, moveErr := moveAside(root)
		if moveErr != nil {
			return false, nil, E.Cause(moveErr, "the data folder ", root, " belongs to another account (", other,
				") and cannot be moved aside, nothing was changed; close the programs that use it or remove it, and start again")
		}
		text := "WARN: the data folder " + root + " belonged to another account (" + other + "); it is moved to " + aside +
			" and a new one is created. Pair the launcher with the service again"
		fmt.Fprintln(out, text)
		warnings = append(warnings, installWarning{Code: warningStateDirMoved, Text: text})
	}
	return false, nil, E.New("the data folder ", root, " is taken by another program each time it is created; nothing was installed")
}

// moveAside renames path to a free <path>.foreign-<unix time> beside it. A
// link is renamed itself, not what it points to.
func moveAside(path string) (string, error) {
	from, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return "", err
	}
	base := path + ".foreign-" + strconv.FormatInt(time.Now().Unix(), 10)
	aside := base
	for number := 1; ; number++ {
		to, err := windows.UTF16PtrFromString(aside)
		if err != nil {
			return "", err
		}
		// Without MOVEFILE_REPLACE_EXISTING: a taken name is an error.
		err = windows.MoveFileEx(from, to, 0)
		if err == nil {
			return aside, nil
		}
		if number > 100 || !errors.Is(err, windows.ERROR_ALREADY_EXISTS) && !errors.Is(err, windows.ERROR_FILE_EXISTS) {
			return "", err
		}
		aside = base + "-" + strconv.Itoa(number)
	}
}

type dataDirWalker struct {
	out     io.Writer
	root    string
	changed bool
	readers []foreignReader
}

type foreignReader struct {
	path      string
	principal aclPrincipal
}

func (walker *dataDirWalker) walk(path string, isRoot bool) error {
	directory, err := walker.normalize(path, isRoot)
	if err != nil || !directory {
		return err
	}
	entries, err := os.ReadDir(path)
	if err != nil {
		return E.Cause(err, "list ", path)
	}
	for _, entry := range entries {
		if err = walker.walk(filepath.Join(path, entry.Name()), false); err != nil {
			return err
		}
	}
	return nil
}

// normalize brings one node to the norm and reports whether it is a
// directory to descend into.
func (walker *dataDirWalker) normalize(path string, isRoot bool) (bool, error) {
	const access = windows.READ_CONTROL | windows.WRITE_DAC | windows.WRITE_OWNER
	handle, err := openNoFollow(path, access)
	var previousOwner string
	if errors.Is(err, windows.ERROR_ACCESS_DENIED) {
		// Not even readable: take ownership blind, then the owner's implicit
		// READ_CONTROL and WRITE_DAC open it.
		if err = setOwnerAdministrators(path); err != nil {
			return false, E.Cause(err, "take ownership of ", path)
		}
		previousOwner = "an owner that denied administrators access"
		handle, err = openNoFollow(path, access)
	}
	if err != nil {
		return false, E.Cause(err, "open ", path)
	}
	defer windows.CloseHandle(handle)
	facts, links, err := securityOfHandle(handle)
	if err != nil {
		return false, E.Cause(err, "read the security of ", path)
	}
	if facts.ReparsePoint {
		return false, E.New(path, " is a reparse point; remove it: Remove-Item ", path)
	}
	if !facts.Directory && links > 1 {
		return false, E.New(path, " has ", links, " hard links; remove it: Remove-Item ", path)
	}
	walker.noteReaders(path, facts)
	if previousOwner == "" && dataNodeProtected(facts, isRoot) {
		return facts.Directory, nil
	}
	walker.changed = true
	if previousOwner != "" {
		fmt.Fprintf(walker.out, "lxd: took ownership of %s (was %s)\n", path, previousOwner)
	} else if facts.Owner.SID != sidAdministrators && (isRoot || facts.Owner.SID != sidSystem) {
		fmt.Fprintf(walker.out, "lxd: took ownership of %s (was %s)\n", path, principalName(facts.Owner))
	}
	sddl := dataFileSDDL
	if facts.Directory {
		sddl = dataDirSDDL
	}
	if err = applySecurity(handle, sddl, true); err != nil {
		return false, E.Cause(err, "replace the DACL on ", path)
	}
	fmt.Fprintln(walker.out, "lxd: replaced DACL on", path)
	return facts.Directory, nil
}

// noteReaders remembers who outside the allowlist owned the tree or could
// read the state before this install (SPEC 103 §4.2 p. 6), once per SID.
func (walker *dataDirWalker) noteReaders(path string, facts securityFacts) {
	state := filepath.Join(walker.root, "state")
	inState := samePathFold(path, state) || len(path) > len(state) && samePathFold(path[:len(state)+1], state+`\`)
	for _, principal := range foreignReaders(facts) {
		isOwner := principal.SID == facts.Owner.SID
		if !isOwner && !inState {
			continue
		}
		known := false
		for _, reader := range walker.readers {
			if reader.principal.SID == principal.SID {
				known = true
				break
			}
		}
		if !known {
			walker.readers = append(walker.readers, foreignReader{path: path, principal: principal})
		}
	}
}

// dataDirSummary is the informational line of the status report: owner and
// whether the root is protected. Without administrator rights the DACL
// usually cannot be read at all, which is the norm (SPEC 103 §4.2 p. 8).
func dataDirSummary(root string) string {
	facts, err := readSecurityFacts(root)
	switch {
	case os.IsNotExist(err):
		return root + " (absent)"
	case err != nil:
		return root + " (not readable here: " + err.Error() + "; expected without administrator rights)"
	case dataNodeProtected(facts, true):
		return root + " (owner " + principalName(facts.Owner) + ", protected DACL)"
	default:
		if _, foreign := dataRootForeign(facts); foreign {
			return root + " (owner " + principalName(facts.Owner) + ", NOT the service's own — --service=install moves it aside and creates a new one)"
		}
		return root + " (owner " + principalName(facts.Owner) + ", NOT protected — --service=install brings it back)"
	}
}
