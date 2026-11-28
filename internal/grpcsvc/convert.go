// PART II, STEP 1 — Converters between the API messages (kvs.proto) and the
// state machine's commands and results (sm.proto). Written by hand, one per
// RPC: the state machine never sees a gRPC request, and the API never sees a
// Command. (The EXAMPLE; write the converters of your own service.)
package grpcsvc

import (
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	booklibraryv1 "github.com/your-team/kvs/gen/booklibrary/v1"
)

// Convert a GetBook gRPC request into a state-machine command.
func getBookCommand(r *booklibraryv1.GetBookRequest) *booklibraryv1.Command {
	q := &booklibraryv1.GetBook{
		Booktitle:   r.GetBooktitle(),
		Consistency: r.GetConsistency(),
	}
	return &booklibraryv1.Command{
		Kind: &booklibraryv1.Command_Getbook{Getbook: q},
	}
}

// getAllBooksCommand: GetAllBooks RPC -> a GetAllBooks command.
func getAllBooksCommand(r *booklibraryv1.GetAllBooksRequest) *booklibraryv1.Command {
	q := &booklibraryv1.GetAllBooks{
		Author:      r.Author,
		Year:        r.Year,
		Limit:       r.GetLimit(),
		Consistency: r.GetConsistency(),
	}
	return &booklibraryv1.Command{
		Kind: &booklibraryv1.Command_Getallbooks{Getallbooks: q},
	}
}

// Shown in the assignment PDF: §V, p. LI

// addBookCommand: AddBook RPC -> an AddBook command.
func addBookCommand(r *booklibraryv1.AddBookRequest) *booklibraryv1.Command {
	q := &booklibraryv1.AddBook{
		Booktitle: r.GetBooktitle(),
		Author:    r.GetAuthor(),
		Year:      r.GetYear(),
		Copies:    r.GetCopies(),
	}
	return &booklibraryv1.Command{
		Kind: &booklibraryv1.Command_Addbook{Addbook: q},
	}
}

// addCopiesCommand: addCopies RPC -> an addCopies command.
func addCopiesCommand(r *booklibraryv1.AddCopiesRequest) *booklibraryv1.Command {

	q := &booklibraryv1.AddCopies{
		Booktitle: r.GetBooktitle(),
		Copies:    r.GetCopies(),
	}
	return &booklibraryv1.Command{
		Kind: &booklibraryv1.Command_Addcopies{Addcopies: q},
	}
}

// removeBookCommand: removeBook RPC -> an removeBook command.
func removeBookCommand(r *booklibraryv1.RemoveBookRequest) *booklibraryv1.Command {

	q := &booklibraryv1.RemoveBook{
		Booktitle: r.GetBooktitle(),
	}
	return &booklibraryv1.Command{
		Kind: &booklibraryv1.Command_Removebook{Removebook: q},
	}
}

// borrowBookCommand: borrowBook RPC -> an borrowBook command.
func borrowBookCommand(r *booklibraryv1.BorrowBookRequest) *booklibraryv1.Command {

	q := &booklibraryv1.BorrowBook{
		Booktitle: r.GetBooktitle(),
		Userid:    r.GetUserid(),
		CopyID:    r.GetCopyID(),
	}

	return &booklibraryv1.Command{
		Kind: &booklibraryv1.Command_Borrowbook{Borrowbook: q},
	}
}

// returnBookCommand: returnBook RPC -> an returnBook command.
func returnBookCommand(r *booklibraryv1.ReturnBookRequest) *booklibraryv1.Command {

	q := &booklibraryv1.ReturnBook{
		Booktitle: r.GetBooktitle(),
		Userid:    r.GetUserid(),
		CopyID:    r.GetCopyID(),
	}

	return &booklibraryv1.Command{
		Kind: &booklibraryv1.Command_Returnbook{Returnbook: q},
	}
}

// buyBookCommand: buyBook RPC -> an buyBook command.
func buyBookCommand(r *booklibraryv1.BuyBookRequest) *booklibraryv1.Command {

	q := &booklibraryv1.BuyBook{
		Booktitle: r.GetBooktitle(),
		CopyID:    r.GetCopyID(),
	}

	return &booklibraryv1.Command{
		Kind: &booklibraryv1.Command_Buybook{Buybook: q},
	}
}

// bookResults
func bookResults(r *booklibraryv1.Result) (*booklibraryv1.Book, error) {

	if err := toStatus(r); err != nil {
		return nil, err
	}
	if len(r.GetBooks()) == 0 {
		return nil, status.Error(codes.Internal, "no book in result")
	}
	return r.GetBooks()[0], nil
}

// toStatus converts state-machine result codes into gRPC errors.
// The REST layer later converts these errors into HTTP status codes.
func toStatus(r *booklibraryv1.Result) error {

	if r == nil {
		return status.Error(codes.Internal, "missing result")
	}
	switch r.GetCode() {
	case booklibraryv1.Code_CODE_OK:
		return nil
	case booklibraryv1.Code_CODE_NOT_FOUND:
		return status.Error(codes.NotFound, r.GetMessage())
	case booklibraryv1.Code_CODE_INVALID_ARGUMENT:
		return status.Error(codes.InvalidArgument, r.GetMessage())
	case booklibraryv1.Code_CODE_FAILED_PRECONDITION:
		return status.Error(codes.FailedPrecondition, r.GetMessage())
	case booklibraryv1.Code_CODE_ALREADY_EXISTS:
		return status.Error(codes.AlreadyExists, r.GetMessage())
	default:
		return status.Errorf(codes.Internal, "unknown result code %v: %s", r.GetCode(), r.GetMessage())
	}
}
