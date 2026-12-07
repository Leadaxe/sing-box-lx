package rule

// lx: SPEC 159 — whether the running core reloads this rule-set when its file
// changes.
//
// Since upstream 1.14.8 a local rule-set no longer watches its own file: the
// router's RuleSetUpdater holds one watcher for all of them and, when it
// starts, takes only the sets a rule refers to. A set declared in the config
// and used by no rule stays on the content it was started with until the next
// start. The lxd daemon asks before it waits for a reload that will not come.
func (s *LocalRuleSet) ReloadsOnChangeLx() bool {
	return s.path != "" && s.refs.Load() > 0
}
