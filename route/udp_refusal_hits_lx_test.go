//go:build with_lx_command

package route

import "testing"

// SPEC 191 R3: a repeat counts as a match of the rule that refused it.
func TestUDPRefusal_R3_RuleHits(t *testing.T) {
	s := newURStand(t, urDomainRule)
	s.refused("the whole ClientHello", urHello)
	s.refused("a fragment", urFragment)
	s.refused("a fragment", urFragment)
	if hits := s.router.RuleHits(); hits[1] != 3 {
		t.Errorf("hits = %v, want 3 for the reject rule", hits)
	}
}
