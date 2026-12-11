//go:build with_lxd && !linux && !darwin

package lxd

import "errors"

// renameNoReplace: no atomic rename without replacement here; the foreign
// entry stays and Taildrop is off (SPEC 181 §4.2).
func renameNoReplace(from string, to string) error {
	return errors.New("renaming without replacement is not supported on this system")
}
