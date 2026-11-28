// PART II, STEP 3 — Testing the command logic (the EXAMPLE, a few cases).
//
// The logic has no I/O, so no server is needed: build a state, run a
// command, compare the Result's code and the state after it with what you
// expect. States and commands are written in protobuf's text format
// (prototext): short and readable. Extend this with every command and every
// error of YOUR service.
package sm

import (
	"testing"

	kvsv1 "github.com/your-team/kvs/gen/kvs/v1"
	"google.golang.org/protobuf/encoding/prototext"
	"google.golang.org/protobuf/proto"
)

// fixture returns a FRESH state on every call, so tests cannot change each
// other's input.
func fixture(t *testing.T) *kvsv1.State {
	return state(t, `
		entries { key: "fruit/apple"    value { value: "red"    version: 3 } }
		entries { key: "fruit/banana"   value { value: "yellow" version: 1 } }
		entries { key: "counter/visits" value { value: "41"     version: 7 } }`)
}

// state reads a State written in prototext and copies each map key into its
// entry, so the text need not repeat the key.
func state(t *testing.T, text string) *kvsv1.State {
	s := parse(t, text, &kvsv1.State{})
	for k, e := range s.GetEntries() {
		e.Key = k
	}
	return s
}

// parse reads a message written in prototext into m.
func parse[M proto.Message](t *testing.T, text string, m M) M {
	t.Helper()
	if err := prototext.Unmarshal([]byte(text), m); err != nil {
		t.Fatalf("bad prototext: %v", err)
	}
	return m
}

// Short names for the codes in the table below.
const (
	OK       = kvsv1.Code_CODE_OK
	NotFound = kvsv1.Code_CODE_NOT_FOUND
	Failed   = kvsv1.Code_CODE_FAILED_PRECONDITION
)

// Shown in the assignment PDF: §V, p. LII

func TestExecute(t *testing.T) {
	tests := []struct {
		name    string
		command string // a Command, in prototext
		code    kvsv1.Code
		after   string // the State after it, in prototext; "" = unchanged
	}{
		{"read one key", `read { key: "fruit/apple" }`, OK, ``},
		{"read a missing key", `read { key: "nope" }`, NotFound, ``},
		{"set an existing key: value replaced, version 3 -> 4",
			`write { mutations { key: "fruit/apple" set: "green" } }`, OK, `
		entries { key: "fruit/apple"    value { value: "green"  version: 4 } }
		entries { key: "fruit/banana"   value { value: "yellow" version: 1 } }
		entries { key: "counter/visits" value { value: "41"     version: 7 } }`},
		{"increment twice in one command adds up",
			`write { mutations { key: "counter/visits" increment: 1 }
			  mutations { key: "counter/visits" increment: 1 } }`, OK, `
		entries { key: "fruit/apple"    value { value: "red"    version: 3 } }
		entries { key: "fruit/banana"   value { value: "yellow" version: 1 } }
		entries { key: "counter/visits" value { value: "43"     version: 9 } }`},
		{"a failed condition writes nothing, not even the first mutation",
			`write { mutations { key: "new" set: "x" }
			  mutations { key: "fruit/apple" set: "x"
			              condition { version: 1 } } }`,
			Failed, ``},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := fixture(t)
			r := Execute(s, parse(t, tc.command, &kvsv1.Command{}))
			if r.GetCode() != tc.code {
				t.Errorf("code %v, want %v", r.GetCode(), tc.code)
			}
			want := fixture(t) // "" = the state is unchanged
			if tc.after != "" {
				want = state(t, tc.after)
			}
			if !proto.Equal(s, want) {
				t.Errorf("state after = %v, want %v", s, want)
			}
		})
	}
}

// A snapshot brings the state back.
func TestSnapshot(t *testing.T) {
	s := fixture(t)
	r := Execute(s, parse(t, `write { mutations { key: "fruit/banana" delete: true } }`, &kvsv1.Command{}))
	if r.GetCode() != kvsv1.Code_CODE_OK || !r.GetChanges()[0].GetDeleted() {
		t.Fatalf("delete: %v", r)
	}
	back, applied := Restore(TakeSnapshot(s, 1))
	if !proto.Equal(back, s) || applied != 1 {
		t.Fatalf("restored %v (applied %d), want %v (1)", back, applied, s)
	}
}
