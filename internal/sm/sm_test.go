// PART II, STEP 3 — Testing the library state machine.
//
// The logic has no I/O, so no server is needed: build a state, run a
// command, compare the Result's code and the state after it with what you
// expect. States and commands are written in protobuf's text format
// (prototext): short and readable. Extend this with every command and every
// error of YOUR service.
package sm

import (
	"testing"

	booklibraryv1 "github.com/your-team/kvs/gen/booklibrary/v1"

	"google.golang.org/protobuf/encoding/prototext"
	"google.golang.org/protobuf/proto"
)

// fixture returns a FRESH state on every call, so tests cannot change each
// other's input.
func fixture(t *testing.T) *booklibraryv1.State {
	return parse(t, `
        books {
            key: "Book A"
            value {
                booktitle: "Book A"
                author: "Sara"
                year: 2020
                totalCopies: 2
                availableCopies: 2
                copies {CopyID: "Copy1" status: "available"
                }
                copies { CopyID: "Copy2" status: "available"
                }
            }
        }
        nextCopyNumbers {key: "Book A" value: 3}
    `, &booklibraryv1.State{})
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
	OK       = booklibraryv1.Code_CODE_OK
	NotFound = booklibraryv1.Code_CODE_NOT_FOUND
	Failed   = booklibraryv1.Code_CODE_FAILED_PRECONDITION
	Invalid  = booklibraryv1.Code_CODE_INVALID_ARGUMENT
)

func TestAddBook(t *testing.T) {
	s := NewState()
	command := parse(t, `
        addbook {
            booktitle: "Book A"
            author: "Sara"
            year: 2020
            copies: 2
        }
    `, &booklibraryv1.Command{})
	result := Execute(s, command)
	if result.GetCode() != booklibraryv1.Code_CODE_OK {
		t.Fatalf("AddBook failed: %v", result)
	}
	want := fixture(t)
	if !proto.Equal(s, want) {
		t.Errorf("state after AddBook = %v, want %v", s, want)
	}
}

func TestAddCopies(t *testing.T) {

	s := fixture(t)
	command := parse(t, `
        addcopies { booktitle: "Book A" copies: 2 }
    `, &booklibraryv1.Command{})
	result := Execute(s, command)
	if result.GetCode() != booklibraryv1.Code_CODE_OK {
		t.Fatalf("AddCopies failed: %v", result)
	}
	want := parse(t, `
        books {
            key: "Book A"
            value {
                booktitle: "Book A"
                author: "Sara"
                year: 2020
                totalCopies: 4
                availableCopies: 4
                copies { CopyID: "Copy1" status: "available" }
                copies { CopyID: "Copy2" status: "available"}
                copies { CopyID: "Copy3" status: "available"}
                copies { CopyID: "Copy4" status: "available"}
            }
        }
        nextCopyNumbers { key: "Book A" value: 5}
    `, &booklibraryv1.State{})
	if !proto.Equal(s, want) {
		t.Errorf("state after AddCopies = %v, want %v", s, want)
	}
}

// Shown in the assignment PDF: §V, p. LII
func TestExecute(t *testing.T) {
	tests := []struct {
		name    string
		command string
		code    booklibraryv1.Code
	}{
		{"get existing book", `getbook { booktitle: "Book A" }`, OK},
		{"get missing book", `getbook { booktitle: "Unknown" }`, NotFound},
		{"negative limit", `getallbooks { limit: -1 }`, Invalid},
		{"borrow missing copy", `borrowbook {
                booktitle: "Book A"
                userid: "user1"
                CopyID: "Copy9"
            }`, NotFound},
		{
			"return a copy that was not borrowed", `returnbook {
                booktitle: "Book A"
                userid: "user1"
                CopyID: "Copy1"
            }`, Failed},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := fixture(t)
			r := Execute(s, parse(t, tc.command, &booklibraryv1.Command{}))
			if r.GetCode() != tc.code {
				t.Errorf("code %v, want %v", r.GetCode(), tc.code)
			}
			want := fixture(t)
			if !proto.Equal(s, want) {
				t.Errorf("state changed unexpectedly: %v", s)
			}
		})
	}
}

// A snapshot brings the state back.
func TestSnapshot(t *testing.T) {
	s := fixture(t)
	command := parse(t, `borrowbook {
            booktitle: "Book A"
            userid: "user1"
            CopyID: "Copy1"
        } `, &booklibraryv1.Command{})
	r := Execute(s, command)
	if r.GetCode() != booklibraryv1.Code_CODE_OK {
		t.Fatalf("borrow failed: %v", r)
	}
	back, applied := Restore(TakeSnapshot(s, 1))
	if !proto.Equal(back, s) || applied != 1 {
		t.Fatalf("restored %v (applied %d), want %v (1)", back, applied, s)
	}
}

// Test Copy Opperations
func TestCopyOperations(t *testing.T) {
	s := fixture(t)
	tests := []struct {
		command          string
		total, available int64
		copies           int
	}{
		{`borrowbook {booktitle:"Book A" userid:"user1" CopyID:"Copy1"}`, 2, 1, 2},
		{`returnbook {booktitle:"Book A" userid:"user1" CopyID:"Copy1"}`, 2, 2, 2},
		{`buybook {booktitle:"Book A" CopyID:"Copy2"}`, 1, 1, 1},
	}
	for _, tc := range tests {
		r := Execute(s, parse(t, tc.command, &booklibraryv1.Command{}))
		book := s.GetBooks()["Book A"]
		if r.GetCode() != OK || book.GetTotalCopies() != tc.total ||
			book.GetAvailableCopies() != tc.available ||
			len(book.GetCopies()) != tc.copies {
			t.Fatalf("unexpected result after %s: %v", tc.command, r)
		}
	}
	if s.GetBooks()["Book A"].Copies[0].GetCopyID() != "Copy1" {
		t.Error("wrong remaining copy")
	}
}

// Test Failed Commands
func TestFailedCommands(t *testing.T) {
	s := fixture(t)
	borrow := `borrowbook {booktitle:"Book A" userid:"user1" CopyID:"Copy1"}`
	Execute(s, parse(t, borrow, &booklibraryv1.Command{}))
	tests := []string{
		`buybook {booktitle:"Book A" CopyID:"Copy1"}`,
		`returnbook {booktitle:"Book A" userid:"user2" CopyID:"Copy1"}`,
		`borrowbook {booktitle:"Book A" userid:"user1" CopyID:"Copy2"}`,
	}
	for _, command := range tests {
		before := proto.Clone(s)
		r := Execute(s, parse(t, command, &booklibraryv1.Command{}))
		if r.GetCode() != Failed || !proto.Equal(s, before) {
			t.Errorf("failed command changed state or returned wrong code: %s", command)
		}
	}
}

// Test GetallBooks
func TestGetAllBooks(t *testing.T) {
	s := NewState()
	commands := []string{
		`addbook {booktitle:"Z Book" author:"Sara" year:2020 copies:2}`,
		`addbook {booktitle:"A Book" author:"Noor" year:2019 copies:1}`,
	}
	for _, cmd := range commands {
		Execute(s, parse(t, cmd, &booklibraryv1.Command{}))
	}
	r := Execute(s, parse(t, `getallbooks {}`, &booklibraryv1.Command{}))
	if len(r.GetBooks()) != 2 || r.GetBooks()[0].GetBooktitle() != "A Book" {
		t.Error("books are not sorted correctly")
	}
	r = Execute(s, parse(t, `getallbooks {limit:1}`, &booklibraryv1.Command{}))
	if len(r.GetBooks()) != 1 || r.GetBooks()[0].GetBooktitle() != "A Book" {
		t.Error("limit is incorrect")
	}
	r = Execute(s, parse(t, `getallbooks {author:"Sara" year:2020}`, &booklibraryv1.Command{}))
	if len(r.GetBooks()) != 1 || r.GetBooks()[0].GetBooktitle() != "Z Book" {
		t.Error("filtering is incorrect")
	}
}

// Test RemoveBook
func TestRemoveBook(t *testing.T) {
	s := fixture(t)
	remove := `removebook {booktitle:"Book A"}`
	r := Execute(s, parse(t, remove, &booklibraryv1.Command{}))
	if r.GetCode() != OK || len(s.GetBooks()) != 0 {
		t.Error("RemoveBook failed")
	}
	s = fixture(t)
	borrow := `borrowbook {booktitle:"Book A" userid:"user1" CopyID:"Copy1"}`
	Execute(s, parse(t, borrow, &booklibraryv1.Command{}))
	before := proto.Clone(s)
	r = Execute(s, parse(t, remove, &booklibraryv1.Command{}))
	if r.GetCode() != Failed || !proto.Equal(s, before) {
		t.Error("RemoveBook should fail when copies are borrowed")
	}
}

func TestSameCommands(t *testing.T) {
	s1 := fixture(t)
	s2 := fixture(t)
	commands := []string{
		`addbook {booktitle:"Z Book" author:"Noor" year:2021 copies:1}`,
		`addcopies {booktitle:"Book A" copies:2}`,
		`borrowbook {booktitle:"Book A" userid:"user1" CopyID:"Copy3"}`,
		`getallbooks {}`,
		`returnbook {booktitle:"Book A" userid:"user1" CopyID:"Copy3"}`,
		`buybook {booktitle:"Book A" CopyID:"Copy4"}`,
	}
	for _, command := range commands {
		r1 := Execute(s1, parse(t, command, &booklibraryv1.Command{}))
		r2 := Execute(s2, parse(t, command, &booklibraryv1.Command{}))

		if !proto.Equal(r1, r2) || !proto.Equal(s1, s2) {
			t.Fatalf("different results or states after: %s", command)
		}
	}
}

func TestMoreErrors(t *testing.T) {
	tests := []struct {
		name, command string
		code          booklibraryv1.Code
	}{
		{"book exists", `addbook {booktitle:"Book A" author:"Sara" copies:2}`, booklibraryv1.Code_CODE_ALREADY_EXISTS},
		{"empty title", `addbook {author:"Sara" copies:2}`, Invalid},
		{"empty author", `addbook {booktitle:"New Book" copies:2}`, Invalid},
		{"invalid copies", `addbook {booktitle:"New Book" author:"Sara" copies:0}`, Invalid},
		{"add copies to missing book", `addcopies {booktitle:"Unknown" copies:2}`, NotFound},
		{"add zero copies", `addcopies {booktitle:"Book A" copies:0}`, Invalid},
		{"remove missing book", `removebook {booktitle:"Unknown"}`, NotFound},
		{"borrow without user", `borrowbook {booktitle:"Book A" CopyID:"Copy1"}`, Invalid},
		{"borrow missing book", `borrowbook {booktitle:"Unknown" userid:"user1" CopyID:"Copy1"}`, NotFound},
		{"return without user", `returnbook {booktitle:"Book A" CopyID:"Copy1"}`, Invalid},
		{"return missing book", `returnbook {booktitle:"Unknown" userid:"user1" CopyID:"Copy1"}`, NotFound},
		{"buy missing book", `buybook {booktitle:"Unknown" CopyID:"Copy1"}`, NotFound},
		{"buy missing copy", `buybook {booktitle:"Book A" CopyID:"Copy9"}`, NotFound},
		{"buy without copy ID", `buybook {booktitle:"Book A"}`, Invalid},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := fixture(t)
			before := proto.Clone(s)

			r := Execute(s, parse(t, tc.command, &booklibraryv1.Command{}))

			if r.GetCode() != tc.code || !proto.Equal(s, before) {
				t.Errorf("wrong error or state changed: %s", tc.name)
			}
		})
	}
}
