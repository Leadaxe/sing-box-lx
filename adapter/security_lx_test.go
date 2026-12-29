package adapter

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/sagernet/sing/common/logger"
	"github.com/sagernet/sing/service"

	"github.com/stretchr/testify/require"
)

// lx: SPEC 219

type plainSecurityPolicy struct{}

func (plainSecurityPolicy) CheckFeature(ctx context.Context, feature string) error {
	return errors.New("not supported: " + feature)
}

func TestSecurityPolicyLx(t *testing.T) {
	policy, err := NewSecurityPolicyLx("here", "tailscale.ssh_server")
	require.NoError(t, err)
	ctx := service.ContextWith(context.Background(), policy)

	require.NoError(t, CheckSecurityFeature(ctx, SecurityFeatureTailscaleSSHLx))
	require.NoError(t, CheckRefusedFeatureLx(ctx, logger.NOP(), SecurityFeatureTailscaleSSHLx, ""))

	for _, feature := range []string{SecurityFeatureNTPWriteLx, SecurityFeatureHIPWrapperLx, "a feature of tomorrow"} {
		err = CheckSecurityFeature(ctx, feature)
		require.True(t, IsSecurityFeatureRefusedLx(err), feature)
		require.EqualError(t, err, feature+" is not allowed here")
		require.Error(t, CheckRefusedFeatureLx(ctx, logger.NOP(), feature, ""))
	}

	_, err = NewSecurityPolicyLx("here", "tailscale.ssh")
	require.ErrorContains(t, err, "unknown security feature: tailscale.ssh, known: ntp.write_to_system")
}

// Without a policy everything is allowed, and the answer of upstream's policy is
// left to upstream's check.
func TestCheckRefusedFeatureLxLeavesOthers(t *testing.T) {
	require.NoError(t, CheckRefusedFeatureLx(context.Background(), logger.NOP(), SecurityFeatureNTPWriteLx, ""))
	ctx := service.ContextWith[SecurityPolicy](context.Background(), plainSecurityPolicy{})
	require.Error(t, CheckSecurityFeature(ctx, SecurityFeatureNTPWriteLx))
	require.NoError(t, CheckRefusedFeatureLx(ctx, logger.NOP(), SecurityFeatureNTPWriteLx, ""))
}

// Upstream's calls and the table of names must match: a feature upstream adds
// or renames needs a name here and a look at what is left without it.
func TestSecurityFeatureNamesLxCoverTheTree(t *testing.T) {
	call := regexp.MustCompile(`CheckSecurityFeature\(ctx, ([^\n]+)\)\n`)
	found := make(map[string]bool)
	err := filepath.WalkDir("..", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if path == filepath.Join("..", "submodules") || path != ".." && strings.HasPrefix(entry.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_lx.go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, match := range call.FindAllStringSubmatch(string(content), -1) {
			feature := strings.Trim(match[1], `"`)
			require.Contains(t, securityFeatureNamesLx, feature, path)
			found[feature] = true
		}
		return nil
	})
	require.NoError(t, err)
	require.Len(t, found, len(securityFeatureNamesLx))
}
