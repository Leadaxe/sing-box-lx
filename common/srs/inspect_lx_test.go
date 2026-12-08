package srs

import (
	"bytes"
	"encoding/json"
	"net/netip"
	"os"
	"reflect"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"testing"

	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/domain"
	"github.com/sagernet/sing/common/json/badoption"
)

// lx: SPEC 174.

// On the 1.15 line a rule holds prefixes, not strings, and upstream prints a
// prefix of one address without the mask.
func lxPrefixes(t *testing.T, values []string) badoption.Listable[*badoption.Prefixable] {
	t.Helper()
	var list badoption.Listable[*badoption.Prefixable]
	for _, value := range values {
		prefix, err := netip.ParsePrefix(value)
		if err != nil {
			t.Fatal(err)
		}
		item := badoption.Prefixable(prefix)
		list = append(list, &item)
	}
	return list
}

func lxPrefixStrings(list badoption.Listable[*badoption.Prefixable]) []string {
	var values []string
	for _, item := range list {
		prefix := netip.Prefix(*item)
		if prefix.Bits() == prefix.Addr().BitLen() {
			values = append(values, prefix.Addr().String())
		} else {
			values = append(values, prefix.String())
		}
	}
	return values
}

type lxInspectOutput struct {
	Format        string           `json:"format"`
	Version       int              `json:"version"`
	Limit         int              `json:"limit"`
	RulesTotal    int              `json:"rules_total"`
	Counts        map[string]int   `json:"counts"`
	Verdict       string           `json:"verdict"`
	CompoundRules []map[string]any `json:"compound_rules"`
	CompoundTotal int              `json:"compound_total"`
	Tree          struct {
		Version    int              `json:"version"`
		Rules      []map[string]any `json:"rules"`
		RulesTotal int              `json:"rules_total"`
	} `json:"tree"`
}

func lxInspectBinary(t *testing.T, ruleSet option.PlainRuleSet, version uint8, limit int) lxInspectOutput {
	t.Helper()
	var buffer bytes.Buffer
	if err := Write(&buffer, ruleSet, version); err != nil {
		t.Fatal(err)
	}
	return lxInspectBytes(t, buffer.Bytes(), limit)
}

func lxInspectBytes(t *testing.T, content []byte, limit int) lxInspectOutput {
	t.Helper()
	raw, err := Inspect(bytes.NewReader(content), limit)
	if err != nil {
		t.Fatal(err)
	}
	var output lxInspectOutput
	if err = json.Unmarshal(raw, &output); err != nil {
		t.Fatalf("%v in %s", err, raw)
	}
	return output
}

// lxList reads a list of the tree, which is a scalar when it has one value.
func lxList(value any) []string {
	switch typed := value.(type) {
	case nil:
		return nil
	case []any:
		result := make([]string, 0, len(typed))
		for _, item := range typed {
			result = append(result, item.(string))
		}
		return result
	case string:
		return []string{typed}
	default:
		panic("unexpected list form")
	}
}

func lxDefaultRule(rule option.DefaultHeadlessRule) option.HeadlessRule {
	return option.HeadlessRule{Type: C.RuleTypeDefault, DefaultOptions: rule}
}

// The mirror has to have the layout of the type in sing: a changed field
// there makes the viewer read garbage.
func TestLXDomainSetMirror(t *testing.T) {
	for _, pair := range [][2]reflect.Type{
		{reflect.TypeOf(domain.Matcher{}), reflect.TypeOf(lxMatcherMirror{})},
		{reflect.TypeOf(domain.AdGuardMatcher{}), reflect.TypeOf(lxMatcherMirror{})},
	} {
		theirs, ours := pair[0], pair[1]
		if theirs.NumField() != 1 || theirs.Field(0).Type.Kind() != reflect.Pointer {
			t.Fatalf("%s: want one pointer field, got %d fields", theirs, theirs.NumField())
		}
		theirSet, ourSet := theirs.Field(0).Type.Elem(), ours.Field(0).Type.Elem()
		if theirSet.NumField() != ourSet.NumField() || theirSet.Size() != ourSet.Size() {
			t.Fatalf("%s: %d fields, %d bytes; mirror has %d fields, %d bytes", theirSet, theirSet.NumField(), theirSet.Size(), ourSet.NumField(), ourSet.Size())
		}
		for index := range theirSet.NumField() {
			theirField, ourField := theirSet.Field(index), ourSet.Field(index)
			if theirField.Name != ourField.Name || theirField.Type != ourField.Type || theirField.Offset != ourField.Offset {
				t.Fatalf("%s field %d: %s %s at %d, mirror has %s %s at %d", theirSet, index,
					theirField.Name, theirField.Type, theirField.Offset, ourField.Name, ourField.Type, ourField.Offset)
			}
		}
	}
}

func lxDomainFixture(count int) (domains, suffixes []string) {
	for index := range count {
		number := strconv.Itoa(index)
		domains = append(domains, "host"+number+".example.com")
		suffixes = append(suffixes, "suffix"+number+".example.org")
		suffixes = append(suffixes, ".dotted"+number+".example.net")
	}
	// A domain and a suffix of the same name; an IDN; a suffix under a domain.
	domains = append(domains, "both.example", "пример.рф", "deep.host0.example.com")
	suffixes = append(suffixes, "both.example", "почта.рф")
	return
}

// The counters and the kept values are those of Read with recovery, which is
// domain.Matcher.Dump().
func TestLXInspectDomainsMatchDump(t *testing.T) {
	domains, suffixes := lxDomainFixture(300)
	ruleSet := option.PlainRuleSet{Rules: []option.HeadlessRule{
		lxDefaultRule(option.DefaultHeadlessRule{Domain: domains, DomainSuffix: suffixes}),
	}}
	for _, version := range []uint8{C.RuleSetVersion1, C.RuleSetVersion2, C.RuleSetVersionCurrent} {
		t.Run("v"+strconv.Itoa(int(version)), func(t *testing.T) {
			var buffer bytes.Buffer
			if err := Write(&buffer, ruleSet, version); err != nil {
				t.Fatal(err)
			}
			recovered, err := Read(bytes.NewReader(buffer.Bytes()), true)
			if err != nil {
				t.Fatal(err)
			}
			wantDomains := []string(recovered.Options.Rules[0].DefaultOptions.Domain)
			wantSuffixes := []string(recovered.Options.Rules[0].DefaultOptions.DomainSuffix)
			for _, limit := range []int{1, 7, 100, 5000} {
				output := lxInspectBytes(t, buffer.Bytes(), limit)
				if output.Counts["domain"] != len(wantDomains) || output.Counts["domain_suffix"] != len(wantSuffixes) {
					t.Fatalf("limit %d: counts %v, want %d domains and %d suffixes", limit, output.Counts, len(wantDomains), len(wantSuffixes))
				}
				rule := output.Tree.Rules[0]
				lxCheckList(t, rule, "domain", wantDomains, limit)
				lxCheckList(t, rule, "domain_suffix", wantSuffixes, limit)
			}
		})
	}
}

func lxCheckList(t *testing.T, rule map[string]any, key string, want []string, limit int) {
	t.Helper()
	got := lxList(rule[key])
	total, cut := rule[key+"_total"]
	if len(want) > limit {
		if !cut || int(total.(float64)) != len(want) {
			t.Fatalf("%s_total = %v, want %d", key, total, len(want))
		}
		want = want[:limit]
	} else if cut {
		t.Fatalf("%s_total = %v on a list that was not cut", key, total)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%s: got %d values %.5q…, want %d values %.5q…", key, len(got), got, len(want), want)
	}
}

func TestLXInspectIPAndPlainLists(t *testing.T) {
	var cidrs, ports []string
	for index := range 250 {
		cidrs = append(cidrs, "10."+strconv.Itoa(index)+".0.0/24")
		ports = append(ports, strconv.Itoa(1000+index)+":"+strconv.Itoa(1000+index))
	}
	cidrs = append(cidrs, "2001:db8::/32", "192.0.2.7/32")
	ruleSet := option.PlainRuleSet{Rules: []option.HeadlessRule{
		lxDefaultRule(option.DefaultHeadlessRule{IPCIDR: lxPrefixes(t, cidrs)}),
		lxDefaultRule(option.DefaultHeadlessRule{SourceIPCIDR: lxPrefixes(t, cidrs[:3])}),
		lxDefaultRule(option.DefaultHeadlessRule{PortRange: ports, DomainKeyword: []string{"ads"}}),
	}}
	var buffer bytes.Buffer
	if err := Write(&buffer, ruleSet, C.RuleSetVersionCurrent); err != nil {
		t.Fatal(err)
	}
	recovered, err := Read(bytes.NewReader(buffer.Bytes()), true)
	if err != nil {
		t.Fatal(err)
	}
	output := lxInspectBytes(t, buffer.Bytes(), 100)
	if output.Format != "binary" || output.Version != C.RuleSetVersionCurrent || output.RulesTotal != 3 || output.Limit != 100 {
		t.Fatalf("header: %+v", output)
	}
	wantCIDR := lxPrefixStrings(recovered.Options.Rules[0].DefaultOptions.IPCIDR)
	if output.Counts["ip_cidr"] != len(wantCIDR) || output.Counts["source_ip_cidr"] != 3 ||
		output.Counts["port_range"] != 250 || output.Counts["domain_keyword"] != 1 {
		t.Fatalf("counts: %v", output.Counts)
	}
	lxCheckList(t, output.Tree.Rules[0], "ip_cidr", wantCIDR, 100)
	lxCheckList(t, output.Tree.Rules[1], "source_ip_cidr", lxPrefixStrings(recovered.Options.Rules[1].DefaultOptions.SourceIPCIDR), 100)
	lxCheckList(t, output.Tree.Rules[2], "port_range", ports, 100)
	// One value is written as a scalar, as rule-set decompile writes it.
	if keyword, isString := output.Tree.Rules[2]["domain_keyword"].(string); !isString || keyword != "ads" {
		t.Fatalf("domain_keyword = %#v, want the scalar \"ads\"", output.Tree.Rules[2]["domain_keyword"])
	}
	// Rule 2 joins the destination address with the destination port.
	if output.Verdict != "compound" || output.CompoundTotal != 1 || output.CompoundRules[0]["rule"].(float64) != 2 ||
		output.CompoundRules[0]["reason"] != "groups" ||
		!reflect.DeepEqual(lxList(output.CompoundRules[0]["groups"]), []string{"destination_address", "destination_port"}) {
		t.Fatalf("verdict: %s %v", output.Verdict, output.CompoundRules)
	}
}

func TestLXInspectAdGuard(t *testing.T) {
	var lines []string
	for index := range 150 {
		lines = append(lines, "||ads"+strconv.Itoa(index)+".example.org^")
	}
	lines = append(lines, "|exact.example.com^", "tracker.example", "||sub.*.example.net^")
	ruleSet := option.PlainRuleSet{Rules: []option.HeadlessRule{
		lxDefaultRule(option.DefaultHeadlessRule{AdGuardDomain: lines}),
	}}
	var buffer bytes.Buffer
	if err := Write(&buffer, ruleSet, C.RuleSetVersion2); err != nil {
		t.Fatal(err)
	}
	recovered, err := Read(bytes.NewReader(buffer.Bytes()), true)
	if err != nil {
		t.Fatal(err)
	}
	want := []string(recovered.Options.Rules[0].DefaultOptions.AdGuardDomain)
	if len(want) != len(lines) {
		t.Fatalf("fixture: %d lines recovered, want %d", len(want), len(lines))
	}
	for _, limit := range []int{10, 1000} {
		output := lxInspectBytes(t, buffer.Bytes(), limit)
		if output.Counts["adguard_domain"] != len(want) || output.Verdict != "flat" {
			t.Fatalf("limit %d: counts %v verdict %s", limit, output.Counts, output.Verdict)
		}
		lxCheckList(t, output.Tree.Rules[0], "adguard_domain", want, limit)
	}
}

func TestLXInspectVerdict(t *testing.T) {
	domainRule := lxDefaultRule(option.DefaultHeadlessRule{DomainSuffix: []string{"example.com"}})
	addressRule := lxDefaultRule(option.DefaultHeadlessRule{DomainSuffix: []string{"example.com"}, IPCIDR: lxPrefixes(t, []string{"192.0.2.0/24"}), DomainRegex: []string{"^a"}})
	portRule := lxDefaultRule(option.DefaultHeadlessRule{Port: []uint16{443}, PortRange: []string{"8000:8100"}})
	twoGroups := lxDefaultRule(option.DefaultHeadlessRule{DomainSuffix: []string{"example.com"}, Port: []uint16{443}})
	processAndNetwork := lxDefaultRule(option.DefaultHeadlessRule{ProcessName: []string{"curl"}, Network: []string{"tcp"}})
	inverted := lxDefaultRule(option.DefaultHeadlessRule{DomainSuffix: []string{"example.com"}, Invert: true})
	logical := func(mode string, invert bool, rules ...option.HeadlessRule) option.HeadlessRule {
		return option.HeadlessRule{Type: C.RuleTypeLogical, LogicalOptions: option.LogicalHeadlessRule{Mode: mode, Rules: rules, Invert: invert}}
	}
	testCases := []struct {
		name    string
		rules   []option.HeadlessRule
		verdict string
		reasons []string
	}{
		{"flat lists", []option.HeadlessRule{domainRule, portRule}, "flat", nil},
		{"domain with ip_cidr is one group", []option.HeadlessRule{addressRule}, "flat", nil},
		{"logical or of flat rules", []option.HeadlessRule{logical(C.LogicalTypeOr, false, domainRule, portRule)}, "flat", nil},
		{"two groups", []option.HeadlessRule{domainRule, twoGroups}, "compound", []string{"groups"}},
		{"two single items", []option.HeadlessRule{processAndNetwork}, "compound", []string{"groups"}},
		{"invert", []option.HeadlessRule{inverted}, "compound", []string{"invert"}},
		{"logical and", []option.HeadlessRule{logical(C.LogicalTypeAnd, false, domainRule, portRule)}, "compound", []string{"logical_and"}},
		{"inverted logical or", []option.HeadlessRule{logical(C.LogicalTypeOr, true, domainRule)}, "compound", []string{"invert"}},
		{"compound inside logical or", []option.HeadlessRule{logical(C.LogicalTypeOr, false, domainRule, twoGroups)}, "compound", []string{"nested"}},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			ruleSet := option.PlainRuleSet{Rules: testCase.rules}
			binaryOutput := lxInspectBinary(t, ruleSet, C.RuleSetVersionCurrent, 100)
			source, err := json.Marshal(option.PlainRuleSetCompat{Version: C.RuleSetVersionCurrent, Options: ruleSet})
			if err != nil {
				t.Fatal(err)
			}
			sourceOutput := lxInspectBytes(t, source, 100)
			if sourceOutput.Format != "source" {
				t.Fatalf("format = %s", sourceOutput.Format)
			}
			for _, output := range []lxInspectOutput{binaryOutput, sourceOutput} {
				if output.Verdict != testCase.verdict {
					t.Fatalf("%s: verdict = %s, want %s", output.Format, output.Verdict, testCase.verdict)
				}
				var reasons []string
				for _, compound := range output.CompoundRules {
					reasons = append(reasons, compound["reason"].(string))
				}
				if !reflect.DeepEqual(reasons, testCase.reasons) {
					t.Fatalf("%s: reasons = %v, want %v", output.Format, reasons, testCase.reasons)
				}
			}
			// The source file and the binary one of the same set agree.
			if !reflect.DeepEqual(binaryOutput.Counts, sourceOutput.Counts) {
				t.Fatalf("counts differ: binary %v, source %v", binaryOutput.Counts, sourceOutput.Counts)
			}
		})
	}
}

// Every level is cut: the rules of the set and the rules of a logical rule.
func TestLXInspectCutsRuleLists(t *testing.T) {
	var rules, subRules []option.HeadlessRule
	for index := range 12 {
		rule := lxDefaultRule(option.DefaultHeadlessRule{DomainKeyword: []string{"k" + strconv.Itoa(index)}})
		rules = append(rules, rule)
		subRules = append(subRules, rule)
	}
	rules[0] = option.HeadlessRule{Type: C.RuleTypeLogical, LogicalOptions: option.LogicalHeadlessRule{Mode: C.LogicalTypeOr, Rules: subRules}}
	output := lxInspectBinary(t, option.PlainRuleSet{Rules: rules}, C.RuleSetVersionCurrent, 5)
	if output.RulesTotal != 12 || len(output.Tree.Rules) != 5 || output.Tree.RulesTotal != 12 {
		t.Fatalf("top level: %d rules shown, rules_total %d and %d", len(output.Tree.Rules), output.RulesTotal, output.Tree.RulesTotal)
	}
	logical := output.Tree.Rules[0]
	if logical["type"] != "logical" || logical["mode"] != "or" || len(logical["rules"].([]any)) != 5 || logical["rules_total"].(float64) != 12 {
		t.Fatalf("logical rule: %v", logical)
	}
	// Counters cover the rules that are not shown.
	if output.Counts["domain_keyword"] != 23 || output.Verdict != "flat" {
		t.Fatalf("counts %v verdict %s", output.Counts, output.Verdict)
	}
}

// A damaged file is an error, never a crash of the process that holds the
// tunnel.
func TestLXInspectMalformed(t *testing.T) {
	domains, suffixes := lxDomainFixture(50)
	var buffer bytes.Buffer
	err := Write(&buffer, option.PlainRuleSet{Rules: []option.HeadlessRule{
		lxDefaultRule(option.DefaultHeadlessRule{Domain: domains, DomainSuffix: suffixes}),
	}}, C.RuleSetVersionCurrent)
	if err != nil {
		t.Fatal(err)
	}
	content := buffer.Bytes()
	for _, damaged := range [][]byte{
		nil,
		[]byte("SRS"),
		content[:len(content)/2],
		[]byte("not a rule-set"),
		[]byte(`{"version":99,"rules":[]}`),
	} {
		if _, err = Inspect(bytes.NewReader(damaged), 100); err == nil {
			t.Fatalf("no error on %.20q", damaged)
		}
	}
	// A set whose bitmaps do not describe a tree.
	matcher := domain.NewMatcher(domains, suffixes, false)
	set := lxDomainSet(matcher)
	for index := range set.labelBitmap {
		set.labelBitmap[index] = 0
	}
	if _, _, err = lxWalkDomains(set, 10); err == nil {
		t.Fatal("no error on a set with a zeroed bitmap")
	}
	matcher = domain.NewMatcher(domains, suffixes, false)
	set = lxDomainSet(matcher)
	for index := range set.labelBitmap {
		set.labelBitmap[index] = ^uint64(0)
	}
	if _, _, err = lxWalkDomains(set, 10); err != nil {
		// All ones is a tree of one node without keys: not an error, no keys.
		t.Fatalf("unexpected error: %v", err)
	}
}

// LX_INSPECT_FILES is a list of real rule-set files, separated by the path
// list separator. For each: the counters and the kept values against Read
// with recovery, and the heap of the viewer against the heap of a plain load
// and of a full decompile.
func TestLXInspectRealFiles(t *testing.T) {
	paths := os.Getenv("LX_INSPECT_FILES")
	if paths == "" {
		t.Skip("LX_INSPECT_FILES is not set")
	}
	for _, path := range strings.Split(paths, string(os.PathListSeparator)) {
		t.Run(path, func(t *testing.T) {
			content, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			loadPeak := lxHeapPeak(func() {
				ruleSet, readErr := Read(bytes.NewReader(content), false)
				if readErr != nil {
					t.Fatal(readErr)
				}
				runtime.KeepAlive(ruleSet)
			})
			var raw []byte
			inspectPeak := lxHeapPeak(func() {
				raw, err = Inspect(bytes.NewReader(content), 100)
				if err != nil {
					t.Fatal(err)
				}
			})
			var output lxInspectOutput
			if err = json.Unmarshal(raw, &output); err != nil {
				t.Fatal(err)
			}
			t.Logf("file %d bytes, output %d bytes, counts %v, verdict %s", len(content), len(raw), output.Counts, output.Verdict)
			t.Logf("heap peak over the file itself: plain load %.1f MB, inspect %.1f MB", float64(loadPeak)/1e6, float64(inspectPeak)/1e6)
			var recovered option.PlainRuleSetCompat
			dumpPeak := lxHeapPeak(func() {
				recovered, err = Read(bytes.NewReader(content), true)
				if err != nil {
					t.Fatal(err)
				}
			})
			t.Logf("heap peak of a full decompile (Dump): %.1f MB", float64(dumpPeak)/1e6)
			want := make(map[string]int)
			lxCountRecovered(recovered.Options.Rules, want)
			if !reflect.DeepEqual(output.Counts, want) {
				t.Fatalf("counts %v, Dump gives %v", output.Counts, want)
			}
			for index, rule := range output.Tree.Rules {
				recoveredRule := recovered.Options.Rules[index]
				if recoveredRule.Type != C.RuleTypeDefault {
					continue
				}
				lxCheckList(t, rule, "domain", []string(recoveredRule.DefaultOptions.Domain), 100)
				lxCheckList(t, rule, "domain_suffix", []string(recoveredRule.DefaultOptions.DomainSuffix), 100)
				lxCheckList(t, rule, "ip_cidr", lxPrefixStrings(recoveredRule.DefaultOptions.IPCIDR), 100)
				lxCheckList(t, rule, "adguard_domain", []string(recoveredRule.DefaultOptions.AdGuardDomain), 100)
			}
		})
	}
}

func lxCountRecovered(rules []option.HeadlessRule, counts map[string]int) {
	add := func(key string, length int) {
		if length > 0 {
			counts[key] += length
		}
	}
	for _, rule := range rules {
		if rule.Type == C.RuleTypeLogical {
			lxCountRecovered(rule.LogicalOptions.Rules, counts)
			continue
		}
		options := rule.DefaultOptions
		add("domain", len(options.Domain))
		add("domain_suffix", len(options.DomainSuffix))
		add("domain_keyword", len(options.DomainKeyword))
		add("domain_regex", len(options.DomainRegex))
		add("ip_cidr", len(options.IPCIDR))
		add("source_ip_cidr", len(options.SourceIPCIDR))
		add("adguard_domain", len(options.AdGuardDomain))
		add("port", len(options.Port))
		add("port_range", len(options.PortRange))
		add("source_port", len(options.SourcePort))
		add("source_port_range", len(options.SourcePortRange))
		add("process_name", len(options.ProcessName))
		add("process_path", len(options.ProcessPath))
		add("process_path_regex", len(options.ProcessPathRegex))
		add("package_name", len(options.PackageName))
		add("package_name_regex", len(options.PackageNameRegex))
		add("network", len(options.Network))
		add("query_type", len(options.QueryType))
	}
}

// lxHeapPeak samples the heap while the function runs and returns the highest
// value over the level before it. The collector is set to run often, so that
// garbage waiting for a collection adds little to the figure.
func lxHeapPeak(run func()) uint64 {
	defer debug.SetGCPercent(debug.SetGCPercent(5))
	runtime.GC()
	var before runtime.MemStats
	runtime.ReadMemStats(&before)
	done := make(chan struct{})
	result := make(chan uint64)
	go func() {
		var peak uint64
		var stats runtime.MemStats
		for {
			runtime.ReadMemStats(&stats)
			if stats.HeapAlloc > peak {
				peak = stats.HeapAlloc
			}
			select {
			case <-done:
				result <- peak
				return
			default:
			}
		}
	}()
	run()
	close(done)
	peak := <-result
	if peak < before.HeapAlloc {
		return 0
	}
	return peak - before.HeapAlloc
}
