//go:build with_lxd && linux

package lxd

import (
	"syscall"
	"testing"
)

type fakeNofile struct {
	limit      syscall.Rlimit
	nrOpen     uint64
	privileged bool
	sets       int
}

func (f *fakeNofile) host() nofileSyscalls {
	return nofileSyscalls{
		get: func() (syscall.Rlimit, error) { return f.limit, nil },
		set: func(limit syscall.Rlimit) error {
			f.sets++
			if limit.Cur > limit.Max {
				return syscall.EINVAL
			}
			if limit.Max > f.limit.Max && (!f.privileged || (f.nrOpen > 0 && limit.Max > f.nrOpen)) {
				return syscall.EPERM
			}
			f.limit = limit
			return nil
		},
		nrOpen: func() uint64 { return f.nrOpen },
	}
}

func TestRaiseNofile(t *testing.T) {
	for _, test := range []struct {
		name       string
		start      syscall.Rlimit
		nrOpen     uint64
		privileged bool
		want       syscall.Rlimit
		wantErr    bool
		wantSets   int
	}{
		// lex: procd started the daemon with the system default.
		{name: "root, default limit", start: syscall.Rlimit{Cur: 4095, Max: 4096}, nrOpen: 1048576, privileged: true, want: syscall.Rlimit{Cur: 1000000, Max: 1000000}, wantSets: 1},
		{name: "recipe already applied", start: syscall.Rlimit{Cur: 1000000, Max: 1000000}, nrOpen: 1048576, privileged: true, want: syscall.Rlimit{Cur: 1000000, Max: 1000000}},
		{name: "higher than target is left alone", start: syscall.Rlimit{Cur: 1048576, Max: 1048576}, nrOpen: 1048576, privileged: true, want: syscall.Rlimit{Cur: 1048576, Max: 1048576}},
		{name: "nr_open below target", start: syscall.Rlimit{Cur: 1024, Max: 4096}, nrOpen: 65536, privileged: true, want: syscall.Rlimit{Cur: 65536, Max: 65536}, wantSets: 1},
		{name: "user service: soft to hard, shortfall reported", start: syscall.Rlimit{Cur: 1024, Max: 524288}, nrOpen: 1048576, want: syscall.Rlimit{Cur: 524288, Max: 524288}, wantErr: true, wantSets: 2},
		{name: "user service at its hard limit", start: syscall.Rlimit{Cur: 4096, Max: 4096}, nrOpen: 1048576, want: syscall.Rlimit{Cur: 4096, Max: 4096}, wantErr: true, wantSets: 1},
		{name: "soft below a sufficient hard limit", start: syscall.Rlimit{Cur: 1024, Max: 1048576}, nrOpen: 1048576, want: syscall.Rlimit{Cur: 1000000, Max: 1048576}, wantSets: 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			fake := &fakeNofile{limit: test.start, nrOpen: test.nrOpen, privileged: test.privileged}
			before, after, err := raiseNofile(fake.host(), serviceNofile)
			if before != test.start {
				t.Fatalf("before = %+v, want %+v", before, test.start)
			}
			if (err != nil) != test.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, test.wantErr)
			}
			if after != test.want || fake.limit != test.want {
				t.Fatalf("after = %+v, host = %+v, want %+v", after, fake.limit, test.want)
			}
			if fake.sets != test.wantSets {
				t.Fatalf("setrlimit calls = %d, want %d", fake.sets, test.wantSets)
			}
		})
	}
}

// The real host: whatever the outcome, the reported limit is the one the
// kernel holds, and it never goes down.
func TestRaiseNofileOnHost(t *testing.T) {
	start, err := hostNofile.get()
	if err != nil {
		t.Skip(err)
	}
	t.Cleanup(func() { _ = hostNofile.set(start) })
	_, after, _ := raiseNofile(hostNofile, serviceNofile)
	now, err := hostNofile.get()
	if err != nil {
		t.Fatal(err)
	}
	if now != after {
		t.Fatalf("reported %+v, kernel holds %+v", after, now)
	}
	if now.Cur < start.Cur || now.Max < start.Max {
		t.Fatalf("limit went down: %+v → %+v", start, now)
	}
}
