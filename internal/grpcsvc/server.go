// Package grpcsvc implements the Book Library gRPC service.
//
// PART II, STEP 4 — The gRPC service now uses the state machine
// through the executor instead of returning dummy responses.
// Each RPC converts its request into a command, submits it to the
// executor, and returns the result or a gRPC error.
package grpcsvc

import (
	"context"
	"flag"
	"log"
	"os"

	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/prototext"

	booklibraryv1 "github.com/your-team/kvs/gen/booklibrary/v1"
	"github.com/your-team/kvs/internal/executor"
	"github.com/your-team/kvs/internal/sm"
)

var snapshotFile = flag.String("snapshot", "", "start from a snapshot file")

// Submitter allows the service to use either executor.
type Submitter interface {
	Submit(ctx context.Context, cmd *booklibraryv1.Command) (*booklibraryv1.Result, error)
}

// Server implements booklibraryv1.BooklibraryServer.
// The executor handles the library commands and maintains the state.
type Server struct {
	booklibraryv1.UnimplementedBooklibraryServer
	NodeID string
	exec   Submitter
}

// New starts the executor over the initial state (-snapshot) and returns
// the service.
func New(nodeID string) *Server {
	state := sm.NewState()
	if *snapshotFile != "" {
		var err error
		state, err = LoadSnapshot(*snapshotFile)
		if err != nil {
			log.Fatalf("[%s] snapshot: %v", nodeID, err)
		}
	}
	// Part III-A: use the replicated log executor.
	if Log != nil {
		return NewWith(nodeID, newLogExecutor(nodeID, state))
	}
	// Part II: use the local executor.
	exec := executor.New(state)
	go exec.Run(context.Background())
	return NewWith(nodeID, exec)
}

// NewWith returns the service over a running executor (tests).
func NewWith(nodeID string, exec Submitter) *Server {
	return &Server{NodeID: nodeID, exec: exec}
}

// LoadSnapshot reads a saved snapshot and restores the library state.
func LoadSnapshot(path string) (*booklibraryv1.State, error) {

	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	snap := &booklibraryv1.Snapshot{}
	if err := prototext.Unmarshal(data, snap); err != nil {
		return nil, err
	}
	state, _ := sm.Restore(snap)
	return state, nil
}

// run submits a command to the executor and converts the result
// into a gRPC status if the command fails.
func (s *Server) run(ctx context.Context, cmd *booklibraryv1.Command) (*booklibraryv1.Result, error) {

	res, err := s.exec.Submit(ctx, cmd)
	if err != nil {
		return nil, status.FromContextError(err).Err()
	}

	return res, toStatus(res)
}

// ---------------------------------------------------------------------------
// our own service.
// ---------------------------------------------------------------------------

// GetAllBooks streams the matching books, followed by a final fin message.
func (s *Server) GetAllBooks(req *booklibraryv1.GetAllBooksRequest, stream booklibraryv1.Booklibrary_GetAllBooksServer) error {

	res, err := s.run(stream.Context(), getAllBooksCommand(req))
	if err != nil {
		return err
	}
	for _, book := range res.GetBooks() {
		if err := stream.Send(&booklibraryv1.GetAllBooksResponse{
			Book: book,
		}); err != nil {
			return err
		}
	}
	return stream.Send(&booklibraryv1.GetAllBooksResponse{
		Fin: true,
	})
}

// GetBook returns a specific book by its title.
func (s *Server) GetBook(ctx context.Context, req *booklibraryv1.GetBookRequest) (*booklibraryv1.GetBookResponse, error) {

	res, err := s.run(ctx, getBookCommand(req))
	if err != nil {
		return nil, err
	}
	book, err := bookResults(res)
	if err != nil {
		return nil, err
	}
	return &booklibraryv1.GetBookResponse{
		Book: book,
	}, nil
}

// AddBook adds a new book to the library.
func (s *Server) AddBook(ctx context.Context, req *booklibraryv1.AddBookRequest) (*booklibraryv1.AddBookResponse, error) {

	result, err := s.run(ctx, addBookCommand(req))
	if err != nil {
		return nil, err
	}
	book, err := bookResults(result)
	if err != nil {
		return nil, err
	}
	return &booklibraryv1.AddBookResponse{Book: book}, nil
}

// AddCopies adds copies to an existing book.
func (s *Server) AddCopies(ctx context.Context, req *booklibraryv1.AddCopiesRequest) (*booklibraryv1.AddCopiesResponse, error) {

	result, err := s.run(ctx, addCopiesCommand(req))
	if err != nil {
		return nil, err
	}
	book, err := bookResults(result)
	if err != nil {
		return nil, err
	}
	return &booklibraryv1.AddCopiesResponse{Book: book}, nil
}

// RemoveBook removes a book if none of its copies are borrowed.
func (s *Server) RemoveBook(ctx context.Context, req *booklibraryv1.RemoveBookRequest) (*booklibraryv1.RemoveBookResponse, error) {

	_, err := s.run(ctx, removeBookCommand(req))
	if err != nil {
		return nil, err
	}

	return &booklibraryv1.RemoveBookResponse{}, nil
}

// BuyBook removes a specific purchased copy from the library.
func (s *Server) BuyBook(ctx context.Context, req *booklibraryv1.BuyBookRequest) (*booklibraryv1.BuyBookResponse, error) {

	result, err := s.run(ctx, buyBookCommand(req))
	if err != nil {
		return nil, err
	}
	book, err := bookResults(result)
	if err != nil {
		return nil, err
	}
	return &booklibraryv1.BuyBookResponse{Book: book}, nil
}

// BorrowBook allows a user to borrow a specific copy.
func (s *Server) BorrowBook(ctx context.Context, req *booklibraryv1.BorrowBookRequest) (*booklibraryv1.BorrowBookResponse, error) {
	result, err := s.run(ctx, borrowBookCommand(req))
	if err != nil {
		return nil, err
	}

	book, err := bookResults(result)
	if err != nil {
		return nil, err
	}

	return &booklibraryv1.BorrowBookResponse{Book: book}, nil
}

// ReturnBook allows a user to return a previously borrowed copy.
func (s *Server) ReturnBook(ctx context.Context, req *booklibraryv1.ReturnBookRequest) (*booklibraryv1.ReturnBookResponse, error) {

	result, err := s.run(ctx, returnBookCommand(req))
	if err != nil {
		return nil, err
	}
	book, err := bookResults(result)
	if err != nil {
		return nil, err
	}
	return &booklibraryv1.ReturnBookResponse{Book: book}, nil
}
