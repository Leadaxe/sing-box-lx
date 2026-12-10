//go:build with_lxd

package lxd

import (
	"encoding/json"
	"os"
	"path/filepath"

	E "github.com/sagernet/sing/common/exceptions"
)

// core_close_timeout.json: the record of an exit on the core close deadline
// (SPEC 182). Written atomically like every file of the
// state; removed by a successful apply, start or rollback.
func (s *store) coreCloseTimeoutPath() string {
	return filepath.Join(s.dir, "core_close_timeout.json")
}

func (s *store) SaveCoreCloseTimeout(record coreCloseTimeout) error {
	encoded, err := json.MarshalIndent(record, "", "  ")
	if err != nil {
		return err
	}
	return s.writeAtomic(s.coreCloseTimeoutPath(), encoded)
}

// LoadCoreCloseTimeout returns nil, nil when there is no record.
func (s *store) LoadCoreCloseTimeout() (*coreCloseTimeout, error) {
	content, exists, err := readOptional(s.coreCloseTimeoutPath())
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, nil
	}
	var record coreCloseTimeout
	if err = json.Unmarshal([]byte(content), &record); err != nil {
		return nil, E.Cause(err, "decode ", filepath.Base(s.coreCloseTimeoutPath()))
	}
	return &record, nil
}

func (s *store) ClearCoreCloseTimeout() {
	os.Remove(s.coreCloseTimeoutPath())
}
