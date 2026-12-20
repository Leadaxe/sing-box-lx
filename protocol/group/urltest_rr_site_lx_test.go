// lx:begin SPEC 019 round_robin: a site moves as a whole (ALGORITHM_BALANCER §4.4, K6, K7)

package group

import (
	"context"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/service"
	"github.com/sagernet/sing/service/pause"
)

// siteFixture is a shiftFixture with the list ["process","base_domain"] and a program
// whose site example.com starts on the first slot of the pool.
type siteFixture struct {
	*shiftFixture
	process string
}

func newSiteFixture(t *testing.T, tags []string, pool []string) *siteFixture {
	t.Helper()
	f := &siteFixture{shiftFixture: newShiftFixture(t, tags, pool)}
	f.s.balancer.stickyHash = []string{C.URLTestStickyProcess, C.URLTestStickyBaseDomain}
	for i := 0; ; i++ {
		f.process = "/app/" + strconv.Itoa(i)
		if f.key("www").sticky%uint64(len(pool)) == 0 {
			return f
		}
	}
}

func (f *siteFixture) ctx(host string) context.Context {
	return adapter.WithContext(context.Background(), &adapter.InboundContext{
		Domain: host + ".example.com", ProcessInfo: &adapter.ConnectionOwner{ProcessPaths: []string{f.process}},
	})
}

func (f *siteFixture) key(host string) rrKey {
	return f.s.balancer.rrKeyOf(f.ctx(host), siteAddr(host+".example.com"))
}

// refuse makes the nodes refuse host explicitly, and only them.
func (f *siteFixture) refuse(host string, nodes ...string) {
	for _, node := range f.fb {
		node.set(&node.openFail, host+".example.com", false)
	}
	for _, tag := range nodes {
		f.fb[tag].set(&f.fb[tag].openFail, host+".example.com", true)
	}
}

// open is a connection to host with one message; it reports whether a byte came back.
func (f *siteFixture) open(t *testing.T, host string) bool {
	t.Helper()
	_, answered := f.dial(t, f.ctx(host), host+".example.com")
	f.waitCheck(t)
	return answered
}

// stands is the slot of the key of host by the records, by its node.
func (f *siteFixture) stands(host string) string {
	pool, key := f.pool(), f.key(host)
	n := len(pool)
	return pool[(int(key.sticky%uint64(n))+f.s.balancer.memory.shifts.shiftOf(key)%n)%n]
}

// shiftOf is the shift that gives key its slot.
func (t *rrShiftTable) shiftOf(key rrKey) int {
	shift, _ := t.slotShift(key)
	return shift
}

// own is the shift of its own of host and its K5 counter.
func (f *siteFixture) own(host string) (shift int, marked bool, run int32) {
	table := &f.s.balancer.memory.shifts
	table.access.RLock()
	defer table.access.RUnlock()
	if e := table.entries[f.key(host).table]; e != nil {
		return e.shift, e.marked, e.run.Load()
	}
	return 0, false, 0
}

// moves is the K7 counter of the site; -1 without a record.
func (f *siteFixture) moves() int {
	table := &f.s.balancer.memory.shifts
	table.access.RLock()
	defer table.access.RUnlock()
	if e := table.entries[f.key("www").base]; e != nil {
		return e.moves
	}
	return -1
}

func (f *siteFixture) expect(t *testing.T, when string, moves int, stands map[string]string) {
	t.Helper()
	if got := f.moves(); got != moves {
		t.Fatalf("%s: %d moves, want %d", when, got, moves)
	}
	for host, want := range stands {
		if got := f.stands(host); got != want {
			t.Fatalf("%s: %s stands on %s, want %s", when, host, got, want)
		}
		picked, _ := f.s.balancer.pickKeyed(f.ctx(host), N.NetworkTCP, siteAddr(host+".example.com"), nil, func(tag string) adapter.Outbound { return f.fb[tag] })
		if picked.Tag() != want {
			t.Fatalf("%s: %s is picked on %s, want %s", when, host, picked.Tag(), want)
		}
	}
}

var abc = []string{"a", "b", "c"}

// Scenario 39: a host refused on the node of the site is answered on the retry, and
// the whole site goes to the node of the answer.
func TestRRSite_39_movesOnRetry(t *testing.T) {
	f := newSiteFixture(t, abc, abc)
	f.refuse("d1", "a")
	f.expect(t, "start", -1, map[string]string{"d1": "a", "www": "a", "auth": "a"})
	if !f.open(t, "d1") {
		t.Fatal("the retry through b answers")
	}
	f.expect(t, "after the retry", 1, map[string]string{"d1": "b", "www": "b", "auth": "b"})
	if shift, marked, run := f.own("d1"); shift != 0 || marked || run != 0 {
		t.Fatalf("the record of d1 is erased: %d %v %d", shift, marked, run)
	}
	if state := f.s.PoolHeal(); state.ShiftedKeys != 0 || state.MarkedKeys != 0 {
		t.Fatalf("a moved site is no shifted key: %+v", state)
	}
	aDials := f.dials("a")
	if !f.open(t, "d1") || !f.open(t, "auth") || f.dials("a") != aDials {
		t.Fatal("the site goes through b")
	}
	// A site of its own and another program stay.
	for name, metadata := range map[string]*adapter.InboundContext{
		"another site":    {Domain: "www.other.org", ProcessInfo: &adapter.ConnectionOwner{ProcessPaths: []string{f.process}}},
		"another program": {Domain: "www.example.com", ProcessInfo: &adapter.ConnectionOwner{ProcessPaths: []string{f.process + "/other"}}},
	} {
		key := f.s.balancer.rrKeyOf(adapter.WithContext(context.Background(), metadata), siteAddr(metadata.Domain))
		if key.base == 0 || key.base == f.key("www").base {
			t.Fatalf("precondition: %s has a base key of its own", name)
		}
		if f.s.balancer.memory.shifts.shiftOf(key) != 0 {
			t.Fatalf("%s is shifted", name)
		}
	}
}

// Scenario 40: a host refused everywhere goes round alone, gets the mark and returns
// to the slot of the site; the site does not move.
func TestRRSite_40_deadHost(t *testing.T) {
	f := newSiteFixture(t, abc, abc)
	f.refuse("d0", "a", "b", "c")
	for i, want := range []string{"b", "c", "a"} {
		if f.open(t, "d0") {
			t.Fatal("d0 answers nowhere")
		}
		if !f.open(t, "www") {
			t.Fatal("www answers")
		}
		f.expect(t, "refusal "+strconv.Itoa(i+1), -1, map[string]string{"d0": want, "www": "a"})
	}
	if _, marked, _ := f.own("d0"); !marked {
		t.Fatal("|P| refusals in a row: the mark")
	}
	// K5 with a base key: the marked key stands on the slot of the site, wherever it is.
	f.refuse("d1", "a")
	f.open(t, "d1")
	f.expect(t, "a move erases the mark", 1, map[string]string{"d0": "b", "www": "b"})
	if _, marked, _ := f.own("d0"); marked {
		t.Fatal("K6 erases the marks of the site")
	}
	for range 3 {
		f.open(t, "d0")
	}
	f.expect(t, "marked on a moved site", 1, map[string]string{"d0": "b", "www": "b"})
	if shift, marked, _ := f.own("d0"); !marked || shift != 0 {
		t.Fatalf("marked again: %d %v", shift, marked)
	}
	// The mark lifted, the key has no shift of its own: an answer moves nothing.
	f.s.balancer.rrResetMarks()
	f.refuse("d0")
	f.open(t, "d0")
	f.expect(t, "after the mark", 0, map[string]string{"d0": "b", "www": "b"})
}

// Scenario 41: no node serves both hosts. The site makes |P| moves and stops on the
// node of the last answer; then each host goes on by itself, and the answers of the
// others do not give it new moves. An event that lifts the marks does, and the slots
// stay.
func TestRRSite_41_circle(t *testing.T) {
	f := newSiteFixture(t, abc, abc)
	f.refuse("d1", "b", "c")
	f.refuse("d2", "a")
	f.open(t, "d2")
	f.expect(t, "d2 refused on a", 1, map[string]string{"d1": "b", "d2": "b", "www": "b"})
	if f.open(t, "d1") {
		t.Fatal("d1 is refused on b and on the retry through c")
	}
	f.expect(t, "d1 refused on b", 1, map[string]string{"d1": "c", "d2": "b", "www": "b"})
	if !f.open(t, "d1") {
		t.Fatal("the retry through a answers")
	}
	f.expect(t, "d1 answered on a", 2, map[string]string{"d1": "a", "d2": "a", "www": "a"})
	f.open(t, "d2")
	f.expect(t, "d2 answered on b", 3, map[string]string{"d1": "b", "d2": "b", "www": "b"})
	for range 5 {
		f.open(t, "www")
	}
	f.open(t, "d1")
	if !f.open(t, "d1") {
		t.Fatal("d1 answers on a")
	}
	f.expect(t, "the site is stopped", 3, map[string]string{"d1": "a", "d2": "b", "www": "b"})
	if shift, _, run := f.own("d1"); shift == 0 || run != 0 {
		t.Fatalf("a host of a stopped site lives by K1–K5, an answer restarts its circle: shift %d run %d", shift, run)
	}
	f.s.balancer.rrResetMarks()
	f.expect(t, "K7 is zeroed", 0, map[string]string{"d1": "a", "d2": "b", "www": "b"})
	f.open(t, "d1")
	f.expect(t, "a new circle", 1, map[string]string{"d1": "a", "d2": "a", "www": "a"})
}

// K7 is zeroed by the first answer of the scheduled run.
func TestRRSite_K7_scheduledRun(t *testing.T) {
	f := newSiteFixture(t, abc, abc)
	f.refuse("d1", "a")
	f.open(t, "d1")
	f.g.balancePool(context.Background())
	f.expect(t, "the scheduled run", 0, map[string]string{"d1": "b", "www": "b"})
}

// K7 is zeroed by the manual run and by the signal of a network change, on a paused
// device too, where the signal starts no run. The slot stays.
func TestRRSite_K7_manualAndNetwork(t *testing.T) {
	for name, event := range map[string]func(f *siteFixture){
		"manual": func(f *siteFixture) {
			if result, err := f.s.URLTest(context.Background()); err != nil || len(result) != len(abc) {
				t.Fatalf("the manual run: %v %v", result, err)
			}
		},
		"network": func(f *siteFixture) {
			f.g.pause = service.FromContext[pause.Manager](pause.WithDefaultManager(f.g.ctx))
			f.g.pause.DevicePause()
			f.s.InterfaceUpdated(context.Background())
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := newSiteFixture(t, abc, abc)
			f.refuse("d1", "a")
			f.open(t, "d1")
			f.expect(t, "a move", 1, map[string]string{"d1": "b", "www": "b"})
			event(f)
			f.expect(t, name, 0, map[string]string{"d1": "b", "www": "b"})
		})
	}
}

// The slot of a moved site is dead: the hosts with no shift of their own, a marked one
// too, go together to one live slot, and the sites of the slot spread over all the live
// slots instead of gathering on the next one. A host with a shift of its own goes on to
// the next live slot.
func TestRRSite_deadSlotSpreads(t *testing.T) {
	const programs = 300
	tags := []string{"a", "b", "c", "d"}
	f := newSiteFixture(t, tags, tags)
	pick := func(host string) string {
		node, _ := f.s.balancer.pickKeyed(f.ctx(host), N.NetworkTCP, siteAddr(host+".example.com"), nil, func(tag string) adapter.Outbound { return f.fb[tag] })
		return node.Tag()
	}
	shifts := &f.s.balancer.memory.shifts
	var processes []string
	for i := 0; len(processes) < programs; i++ {
		f.process = "/app/" + strconv.Itoa(i)
		if f.key("www").sticky%4 != 0 {
			continue
		}
		processes = append(processes, f.process)
		f.shiftOn(f.key("d1"), 0, "a")
		f.s.rrAnswered(f.key("d1"), "b")
		for _, node := range []string{"b", "c", "d", "a"} {
			f.shiftOn(f.key("marked"), shifts.shiftOf(f.key("marked")), node)
		}
		f.shiftOn(f.key("shifted"), shifts.shiftOf(f.key("shifted")), "a")
		if _, marked, _ := f.own("marked"); !marked || pick("www") != "b" || pick("shifted") != "b" {
			t.Fatal("precondition: the site and its hosts stand on b")
		}
	}
	f.g.history.DeleteURLTestHistory("b")
	count := make(map[string]int)
	for _, f.process = range processes {
		node := pick("www")
		count[node]++
		for _, host := range []string{"d1", "auth", "api", "marked"} {
			if got := pick(host); got != node {
				t.Fatalf("%s goes to %s, www to %s", host, got, node)
			}
		}
		if got := pick("shifted"); got != "c" {
			t.Fatalf("a host with a shift of its own goes to %s, want the next live slot", got)
		}
	}
	for _, tag := range []string{"a", "c", "d"} {
		if count[tag] < programs/3*7/10 {
			t.Fatalf("the sites of a dead slot spread over the live ones: %v", count)
		}
	}
}

// Scenario 42: the move erases the record of another host with a shift of its own.
func TestRRSite_42_erasesOthers(t *testing.T) {
	f := newSiteFixture(t, abc, abc)
	f.refuse("d2", "a", "b", "c")
	f.open(t, "d2")
	f.open(t, "d2")
	f.expect(t, "d2 is shifted alone", -1, map[string]string{"d2": "c", "www": "a"})
	f.refuse("d1", "a")
	f.open(t, "d1")
	f.expect(t, "d1 moved the site", 1, map[string]string{"d1": "b", "d2": "b", "www": "b"})
	if shift, marked, run := f.own("d2"); shift != 0 || marked || run != 0 {
		t.Fatalf("the record of d2 is erased: %d %v %d", shift, marked, run)
	}
	f.refuse("d2", "b")
	f.open(t, "d2")
	f.expect(t, "d2 refused on b, answered on c", 2, map[string]string{"d1": "c", "d2": "c", "www": "c"})
}

// Scenario 43: closes without a byte have no retry; K2 shifts the host on the second
// one, and its next connection moves the site.
func TestRRSite_43_silentClose(t *testing.T) {
	f := newSiteFixture(t, abc, abc)
	f.fb["a"].set(&f.fb["a"].silent, "d1.example.com", true)
	if f.open(t, "d1") {
		t.Fatal("closed without a byte")
	}
	f.expect(t, "one sign", -1, map[string]string{"d1": "a", "www": "a"})
	f.open(t, "www")
	f.open(t, "d1")
	f.expect(t, "two signs", -1, map[string]string{"d1": "b", "www": "a"})
	if !f.open(t, "d1") {
		t.Fatal("d1 answers on b")
	}
	f.expect(t, "the answer", 1, map[string]string{"d1": "b", "www": "b"})
}

// Scenario 44: a pool of one slot never moves a site, a pool of two stops after two.
func TestRRSite_44_smallPools(t *testing.T) {
	one := newSiteFixture(t, []string{"a", "b"}, []string{"a"})
	one.refuse("d1", "a")
	for range 3 {
		one.open(t, "d1")
		one.open(t, "www")
	}
	one.expect(t, "one slot", -1, map[string]string{"d1": "a", "www": "a"})

	two := newSiteFixture(t, []string{"a", "b"}, []string{"a", "b"})
	two.refuse("d1", "a")
	two.refuse("d2", "b")
	two.open(t, "d1")
	two.expect(t, "d1 to b", 1, map[string]string{"d2": "b", "www": "b"})
	two.open(t, "d2")
	two.expect(t, "d2 to a", 2, map[string]string{"d1": "a", "www": "a"})
	two.open(t, "d1")
	two.open(t, "d1")
	two.expect(t, "stopped", 2, map[string]string{"d1": "b", "d2": "a", "www": "a"})
}

// K6 on a bypass: the own slot of the host is under suspicion, and the answer comes
// from the next one.
func TestRRSite_K6_detour(t *testing.T) {
	f := newSiteFixture(t, abc, abc)
	f.shiftOn(f.key("d1"), 0, "a")
	now := rrClock(rrNow())
	f.s.balancer.trackOf("b").suspectAt(now, now)
	if !f.open(t, "d1") {
		t.Fatal("c answers")
	}
	f.s.balancer.trackOf("b").clearSuspicion()
	f.expect(t, "the answer on the bypass", 1, map[string]string{"d1": "c", "www": "c"})
}

// What moves nothing: an answer to a key without a shift of its own (the retry after
// one soft sign), an answer of a shifted key on the slot of the site, through a node
// with no slot, and to a marked key.
func TestRRSite_K6_premises(t *testing.T) {
	f := newSiteFixture(t, []string{"a", "b", "c", "x"}, abc)
	f.fb["a"].siteDown.Store(true) // FAIL_NODE
	if !f.open(t, "d1") {
		t.Fatal("the retry answers")
	}
	f.fb["a"].siteDown.Store(false)
	f.expect(t, "K4 and an answer on the retry", -1, map[string]string{"d1": "a", "www": "a"})

	f.shiftOn(f.key("d1"), 0, "a")
	f.s.rrAnswered(f.key("d1"), "a")
	f.s.rrAnswered(f.key("d1"), "x")
	f.s.rrAnswered(f.key("www"), "c")
	f.s.rrAnswered(rrKey{}, "c") // UDP, no stickiness
	f.expect(t, "no premise of K6", -1, map[string]string{"d1": "b", "www": "a"})
	if _, _, run := f.own("d1"); run != 0 {
		t.Fatal("an answer on the slot of the site restarts K5")
	}

	f.shiftOn(f.key("d1"), 1, "b")
	f.shiftOn(f.key("d1"), 2, "c")
	f.shiftOn(f.key("d1"), 3, "a")
	if _, marked, _ := f.own("d1"); !marked {
		t.Fatal("three shifts: the mark")
	}
	f.s.rrAnswered(f.key("d1"), "c")
	f.expect(t, "an answer to a marked key", -1, map[string]string{"d1": "a", "www": "a"})
}

// N0: no move in a freeze, nor by a connection started in it or before it.
func TestRRSite_N0_freeze(t *testing.T) {
	f := newSiteFixture(t, abc, abc)
	f.shiftOn(f.key("d1"), 0, "a")
	watched, server := f.watchedOn(t, f.ctx("d1"), "d1.example.com", "b")
	f.s.balancer.heal.freeze()
	f.s.balancer.memory.shifts.unmarkAll()
	f.s.rrAnswered(f.key("d1"), "b")
	if !f.open(t, "d1") {
		t.Fatal("d1 answers on b")
	}
	f.expect(t, "in the freeze", -1, map[string]string{"d1": "b", "www": "a"})
	f.s.balancer.heal.epochEnd.Store(rrClock(rrNow()))
	go server.Write([]byte("ok"))
	watched.Read(make([]byte, 8))
	f.expect(t, "a connection from before the event", -1, map[string]string{"d1": "b", "www": "a"})
	f.open(t, "d1")
	f.expect(t, "after the freeze", 1, map[string]string{"d1": "b", "www": "b"})
}

// A connection picked before a move shifts nothing after it, even when the site is
// back on the same slot: neither by K1 nor with a K2 sign from before the move.
func TestRRSite_staleConnection(t *testing.T) {
	f := newSiteFixture(t, abc, abc)
	shifts := &f.s.balancer.memory.shifts
	var stale []int
	remember := func() { stale = append(stale, shifts.shiftOf(f.key("d1")), shifts.shiftOf(f.key("www"))) }
	move := func(from, to string, moves int) {
		t.Helper()
		remember()
		f.shiftOn(f.key("d1"), shifts.shiftOf(f.key("d1")), from)
		remember()
		f.s.rrAnswered(f.key("d1"), to)
		f.expect(t, "the move to "+to, moves, map[string]string{"d1": to, "www": to})
	}
	a1 := rrClock(rrNow())
	f.s.rrSoftSign(f.key("www"), shifts.shiftOf(f.key("www")), "a", a1, rrClock(rrNow()), false, true)
	if f.s.balancer.memory.k2.size.Load() != 1 {
		t.Fatal("the first sign is remembered")
	}
	move("a", "b", 1)
	if f.s.balancer.memory.k2.size.Load() != 0 {
		t.Fatal("K6 erases the K2 memory of all keys of the site")
	}
	// The sign of a connection picked before the move that comes in after it.
	f.s.rrSoftSign(f.key("www"), 0, "a", rrClock(rrNow()), rrClock(rrNow()), false, true)
	move("b", "c", 2)
	f.s.balancer.rrResetMarks()
	f.s.rrSoftSign(f.key("www"), 0, "a", rrClock(rrNow()), rrClock(rrNow()), false, true)
	move("c", "a", 1) // the marks were lifted
	current := shifts.shiftOf(f.key("www"))
	for _, shift := range stale {
		if shift == current {
			t.Fatalf("the shift %d was handed out before", shift)
		}
		for _, host := range []string{"www", "d1"} {
			for _, node := range abc {
				if _, shifted := f.s.rrShiftOn(f.key(host), shift, node, rrShiftK1); shifted {
					t.Fatalf("a connection of %s picked at %d shifted it after the move", host, shift)
				}
			}
		}
	}
	// The second sign on a, at the shift of now: the first was taken before the move.
	track := f.s.balancer.trackOf("a")
	from := rrClock(rrNow())
	f.s.rrProof(track, from, rrClock(rrNow()))
	f.s.rrSoftSign(f.key("www"), current, "a", rrClock(rrNow()), rrClock(rrNow()), false, true)
	f.expect(t, "stale signs", 1, map[string]string{"d1": "a", "www": "a"})
}

// A K2 shift K6 took over is not returned by the late answer of its SILENT; one it
// did not returns the key to the site, not to a shift of its own.
func TestRRSite_shiftBack(t *testing.T) {
	f := newSiteFixture(t, abc, abc)
	key := f.key("d1")
	shifts := &f.s.balancer.memory.shifts
	f.s.rrShiftOn(key, 0, "a", rrShiftK2Silent)
	f.s.rrAnswered(key, "b")
	f.s.rrShiftBack(key, 0, true)
	f.s.rrShiftBack(key, 0, false)
	f.expect(t, "taken over", 1, map[string]string{"d1": "b", "www": "b"})

	from := shifts.shiftOf(key)
	f.s.rrShiftOn(key, from, "b", rrShiftK2Silent)
	f.expect(t, "K2 on a moved site", 1, map[string]string{"d1": "c", "www": "b"})
	f.s.rrShiftBack(key, from, true)
	if shift, _, run := f.own("d1"); shift != 0 || run != 0 {
		t.Fatalf("d1 has no shift of its own again: %d, run %d", shift, run)
	}
	f.s.rrAnswered(key, "c")
	f.expect(t, "no shift, no move", 1, map[string]string{"d1": "b", "www": "b"})
	f.shiftOn(f.key("d2"), from, "b")
	f.s.rrAnswered(f.key("d2"), "c")
	f.expect(t, "d1 follows the site", 2, map[string]string{"d1": "c", "d2": "c", "www": "c"})

	// From a shift of its own K2 is taken back to that shift.
	from = shifts.shiftOf(key)
	f.shiftOn(key, from, "c")
	own := shifts.shiftOf(key)
	f.s.rrShiftOn(key, own, "a", rrShiftK2)
	f.s.rrShiftBack(key, own, false)
	if shift, _, _ := f.own("d1"); shift != own {
		t.Fatalf("back to its own shift %d, got %d", own, shift)
	}
}

// domain beside base_domain: the group keeps no record of a site, a host with a shift
// and an answer moves nobody.
func TestRRSite_withDomain(t *testing.T) {
	f := newSiteFixture(t, abc, abc)
	f.s.balancer.stickyHash = []string{C.URLTestStickyBaseDomain, C.URLTestStickyDomain}
	home := f.stands("www")
	f.refuse("www", home)
	if key := f.key("www"); key.base != 0 || key.table != key.sticky {
		t.Fatalf("no base key: %+v", key)
	}
	if !f.open(t, "www") || !f.open(t, "www") {
		t.Fatal("www answers on the next node")
	}
	if shift, _, _ := f.own("www"); shift != 1 || f.s.balancer.memory.shifts.size.Load() != 1 {
		t.Fatalf("one record with one shift: %d, %d records", shift, f.s.balancer.memory.shifts.size.Load())
	}
}

// UDP follows the slot of the site and shifts nothing.
func TestRRSite_udp(t *testing.T) {
	f := newSiteFixture(t, abc, abc)
	f.refuse("d1", "a")
	f.open(t, "d1")
	resolve := func(tag string) adapter.Outbound { return f.fb[tag] }
	node, picked := f.s.balancer.pickKeyed(f.ctx("www"), N.NetworkUDP, siteAddr("www.example.com"), nil, resolve)
	if node.Tag() != "b" {
		t.Fatalf("UDP goes through %s, the site stands on b", node.Tag())
	}
	watch, ok, _ := f.s.rrNewWatch(context.Background(), node, picked, nil, false, true)
	if !ok || watch.key.valid || watch.key.base != 0 {
		t.Fatalf("a UDP exchange carries no key: %+v", watch.key)
	}
}

// The record of a site is evicted from a full table: the site stands on its own slot
// with a new circle, and the hosts it erased stay erased.
func TestRRSite_evicted(t *testing.T) {
	f := newSiteFixture(t, abc, abc)
	table := &f.s.balancer.memory.shifts
	fill := func(from, count int) {
		table.access.Lock()
		defer table.access.Unlock()
		for i := range count {
			e := table.entry(uint64(from + i + 1))
			e.shift = 1
			table.setBase(e, uint64(i%2000)+1<<40) // sites of 4 hosts, none the site of the test
		}
	}
	f.refuse("d1", "a")
	f.open(t, "d1") // records: d1, the site
	f.shiftOn(f.key("d2"), table.shiftOf(f.key("d2")), "b")
	f.shiftOn(f.key("d3"), table.shiftOf(f.key("d3")), "b")
	f.s.rrAnswered(f.key("d2"), "c") // the second move erases d2 and d3, created after the record of the site
	f.expect(t, "two moves", 2, map[string]string{"d1": "c", "d2": "c", "d3": "c", "www": "c"})
	before := table.shiftOf(f.key("www"))
	fill(0, rrShiftTableSize-4)
	f.expect(t, "the table is full", 2, map[string]string{"www": "c"})
	fill(rrShiftTableSize, 2)
	if size := table.size.Load(); size != rrShiftTableSize {
		t.Fatalf("%d records", size)
	}
	f.invariant(t)
	f.expect(t, "evicted", -1, map[string]string{"d1": "a", "d2": "a", "d3": "a", "www": "a"})
	f.open(t, "d1")
	f.expect(t, "a new circle", 1, map[string]string{"d1": "b", "www": "b"})
	if after := table.shiftOf(f.key("www")); after <= before {
		t.Fatalf("the shift %d is not above %d, handed out before the eviction", after, before)
	}
}

// invariant: under the lock of the table every host with a shift of its own was
// shifted after the last move of its site, and no site is past its circle.
func (f *siteFixture) invariant(t *testing.T) {
	table := &f.s.balancer.memory.shifts
	table.access.RLock()
	defer table.access.RUnlock()
	hosts := 0
	for i, e := range table.hosts {
		for ; e != nil; e = e.next {
			hosts++
			if e.base == 0 || e.base%rrShiftHostLists != uint64(i) {
				t.Errorf("a record of the base key %d is in the list %d", e.base, i)
			}
		}
	}
	for _, e := range table.entries {
		if e.base != 0 {
			hosts--
		}
	}
	if hosts != 0 {
		t.Errorf("the lists hold %d records more than the table", hosts)
	}
	for _, e := range table.entries {
		if e.site && e.moves > len(abc) {
			t.Errorf("%d moves", e.moves)
		}
		if e.base == 0 || e.shift == 0 {
			continue
		}
		if site := table.entries[e.base]; site != nil && e.shift <= site.shift {
			t.Errorf("the shift %d of a host is from before the move to %d", e.shift, site.shift)
		}
	}
}

// Many connections of one site that no node serves whole, with and without the events
// that zero K7, while the records are read and checked. Meaningful under -race.
func TestRRSite_concurrent(t *testing.T) {
	for _, reset := range []bool{false, true} {
		t.Run("reset="+strconv.FormatBool(reset), func(t *testing.T) {
			f := newSiteFixture(t, []string{"a", "b", "c", "d"}, abc)
			f.refuse("d0", "a", "b", "c")
			f.refuse("d1", "b", "c")
			f.refuse("d2", "a")
			f.fb["c"].set(&f.fb["c"].silent, "d3.example.com", true)
			stop := make(chan struct{})
			var wg sync.WaitGroup
			run := func(body func(i int)) {
				wg.Add(1)
				go func() {
					defer wg.Done()
					for i := 0; ; i++ {
						select {
						case <-stop:
							return
						default:
							body(i)
						}
					}
				}()
			}
			for worker := range 8 {
				run(func(i int) {
					host := []string{"d0", "d1", "d2", "d3", "www"}[(i+worker)%5]
					f.dial(t, f.ctx(host), host+".example.com")
				})
			}
			run(func(int) { f.invariant(t); time.Sleep(time.Millisecond) })
			run(func(int) { f.s.PoolHeal(); time.Sleep(time.Millisecond) })
			if reset {
				run(func(int) { f.s.balancer.rrResetMarks(); time.Sleep(5 * time.Millisecond) })
			}
			time.Sleep(400 * time.Millisecond)
			close(stop)
			wg.Wait()
			f.waitCheck(t)
			f.invariant(t)
			if !reset && f.moves() > len(abc) {
				t.Fatalf("%d moves without an event", f.moves())
			}
		})
	}
}

// The refusals of connections picked before a move race with the move: at most one of
// them shifts the host, and only when it came before the move.
func TestRRSite_moveRacesRefusal(t *testing.T) {
	f := newSiteFixture(t, abc, abc)
	shifts := &f.s.balancer.memory.shifts
	for round := range 300 {
		f.s.balancer.rrResetMarks()
		n := len(abc)
		from := f.stands("www")
		site := shifts.shiftOf(f.key("www"))
		f.shiftOn(f.key("d1"), site, from)
		next := abc[(slotIndex(f.s.balancer.slotsSnapshot(), from)+1)%n]
		own := shifts.shiftOf(f.key("d1"))
		start := make(chan struct{})
		var wg sync.WaitGroup
		var shifted atomic.Int32
		for _, refusal := range []struct {
			host, node string
			shift      int
		}{{"d2", from, site}, {"d2", from, site}, {"d1", next, own}} {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				key := f.key(refusal.host)
				if _, ok := f.s.rrShiftOn(key, refusal.shift, refusal.node, rrShiftK1); ok && refusal.host == "d2" {
					shifted.Add(1)
				}
				f.s.rrShiftBack(key, refusal.shift, true)
			}()
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			f.s.rrAnswered(f.key("d1"), next)
		}()
		close(start)
		wg.Wait()
		f.invariant(t)
		if shifted.Load() > 1 {
			t.Fatalf("round %d: %d parallel refusals shifted d2", round, shifted.Load())
		}
		if f.moves() != 1 || f.stands("www") != next {
			t.Fatalf("round %d: %d moves, the site on %s, want %s", round, f.moves(), f.stands("www"), next)
		}
		if f.stands("d2") != next {
			t.Fatalf("round %d: d2 on %s, the move to %s erased its shift", round, f.stands("d2"), next)
		}
	}
}

// BenchmarkRRSiteMove is a move of a site with the table full, under the write lock.
func BenchmarkRRSiteMove(b *testing.B) {
	var table rrShiftTable
	var k2 rrK2Table
	key := rrKey{sticky: 3, table: 1 << 40, base: 1 << 41, valid: true}
	table.access.Lock()
	for i := range rrShiftTableSize - 2 {
		table.setBase(table.entry(uint64(i+1)), uint64(i/4+1))
	}
	table.setBase(table.entry(key.table), key.base)
	table.entry(key.base)
	table.access.Unlock()
	for i := 0; i < b.N; i++ {
		e := table.entries[key.table]
		e.shift = table.high + 1
		table.entries[key.base].moves = 0
		if _, moved := table.moveBase(key, i%3, 3, &k2); !moved && i > 0 {
			b.Fatal("no move")
		}
	}
}

// lx:end SPEC 019
