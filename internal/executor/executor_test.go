// PART II, STEP 5 — Tests your executor must pass (the template ships them).
//
// They use only New, Submit and Run, so they work with your implementation
// of the TODOs in executor.go. Until Submit is implemented they are skipped.
// Run them with: go test -race ./internal/executor
//
//   - TestSameAsExecute: commands give the same results through the queue as
//     with sm.Execute directly (the tests of Step 3, now through the server);
//   - TestConcurrentIncrements: many goroutines at once lose no update;
//   - TestTimeout: Submit gives up when its context ends.
//
// Add tests of your own for your service's commands.
package executor

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	booklibraryv1 "github.com/your-team/kvs/gen/booklibrary/v1"
	"github.com/your-team/kvs/internal/sm"
	"google.golang.org/protobuf/encoding/prototext"
	"google.golang.org/protobuf/proto"
)

func cmd(t *testing.T, text string) *booklibraryv1.Command {
	t.Helper()
	c := &booklibraryv1.Command{}
	if err := prototext.Unmarshal([]byte(text), c); err != nil {
		t.Fatal(err)
	}
	return c
}

// start runs an executor over the empty state until the test ends.
func start(t *testing.T) *Executor {
	ctx, cancel := context.WithCancel(context.Background())
	e := New(sm.NewState())
	go e.Run(ctx)
	t.Cleanup(cancel)
	return e
}

// submit is Submit, skipping the test while the executor is a skeleton.
func submit(t *testing.T, e *Executor, c *booklibraryv1.Command) *booklibraryv1.Result {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	r, err := e.Submit(ctx, c)
	if err != nil && strings.Contains(err.Error(), "not implemented") {
		t.Skip("Step 4 not done yet: ", err)
	}
	if err != nil {
		t.Fatalf("Submit: %v", err)
	}
	return r
}

func TestSameAsExecute(t *testing.T) {
	cmds := []string{
		`addbook { booktitle: "strong girl" author: "sara" year: 1990 copies: 10 }`, //yes
		`addbook { booktitle: "happy girl" year: 1991 copies: 10 }`,                 //no author
		`addbook { booktitle: "happy girl" author: "sara" year: 1991 copies: 10 }`,  //yes
		`addbook { booktitle: "red flower" author: "suheir" year: 2000 copies: 4 }`, //yes
		`addbook { booktitle: "red flower" author: "suheir" year: 2000 copies: 4 }`, //book already exists

		`getbook { booktitle: "strong girl" }`, //the book exists
		`getbook { booktitle: "sunshine" }`,    //the book doesnt exist
		`getallbooks { author: "sara" }`,
		`getallbooks { author: "sofia" }`, //the author doesnt exist

		`addcopies { booktitle: "starred night" copies: 3 }`,                          //book doesnt exist
		`addcopies { booktitle: "starred night" copies: -3 }`,                         //negative number of copies
		`addbook { booktitle: "starred night" author: "sofia" year: 2010 copies: 5 }`, //yes
		`addcopies { booktitle: "starred night" copies: 3 }`,                          //yes

		`removebook { booktitle: "starred night" }`, //yes
		`removebook { booktitle: "starred night" }`, //book doesnt exist

		`borrowbook { booktitle: "strong girl" userid: "000" CopyID: "Copy1" }`, //yes
		`borrowbook { booktitle: "strong girl" userid: "000" CopyID: "Copy1" }`, // user borrowed

		`returnbook { booktitle: "strong girl" userid: "100" CopyID: "Copy1" }`, // user didnt borrow
		`returnbook { booktitle: "strong girl" userid: "000" CopyID: "Copy1" }`,

		`buybook { booktitle: "strong girl" CopyID: "Copy3" }`,   //yes
		`buybook { booktitle: "starred night" CopyID: "Copy4" }`, // book was removed so it doesnt exist
	}
	e, ref := start(t), sm.NewState()
	for _, c := range cmds {
		got := submit(t, e, cmd(t, c))
		if want := sm.Execute(ref, cmd(t, c)); !proto.Equal(got, want) {
			t.Errorf("%s:\n got %v\nwant %v", c, got, want)
		}
	}
}

func TestConcurrentAddCopies(t *testing.T) {
	e := start(t)

	submit(t, e, cmd(t, `addbook {
        booktitle: "Book A" author: "Sara" year: 2020 copies: 1
    }`))
	const n = 40
	add := cmd(t, `addcopies { booktitle: "Book A" copies: 1 }`)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()

			r, err := e.Submit(context.Background(), add)
			if err != nil || r.GetCode() != booklibraryv1.Code_CODE_OK {
				t.Errorf("AddCopies: %v %v", r, err)
			}
		}()
	}
	wg.Wait()
	r := submit(t, e, cmd(t, `getbook { booktitle: "Book A" }`))
	if r.GetCode() != booklibraryv1.Code_CODE_OK || len(r.GetBooks()) != 1 {
		t.Fatalf("GetBook failed: %v", r)
	}
	book := r.GetBooks()[0]
	if book.GetTotalCopies() != 41 ||
		book.GetAvailableCopies() != 41 ||
		len(book.GetCopies()) != 41 {
		t.Fatalf("copies = %d, want 41", book.GetTotalCopies())
	}
}

func TestTimeout(t *testing.T) {
	e := New(sm.NewState()) // Run not started: a command can never be executed
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	_, err := e.Submit(ctx, cmd(t, `getallbooks {}`))
	if err != nil && strings.Contains(err.Error(), "not implemented") {
		t.Skip("Step 4 not done yet: ", err)
	}
	if err != context.DeadlineExceeded {
		t.Fatalf("Submit without Run: err = %v, want context.DeadlineExceeded", err)
	}
}
