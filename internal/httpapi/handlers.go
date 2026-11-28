// Package httpapi implements the  Library Management RESTful API.
//
// Each HTTP handler converts a REST request into a gRPC call,
// then converts the gRPC response or error into an HTTP response.
//
// REST client -> HTTP handlers -> gRPC Library service
//
// The HTTP handlers do not store the library state.
// The state is managed by the gRPC service and its executor.
package httpapi

// ---------------------------------------------------------------------------
// Imports
// ---------------------------------------------------------------------------
import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	booklibraryv1 "github.com/your-team/kvs/gen/booklibrary/v1"
	"github.com/your-team/kvs/gen/rest"
)

// ---------------------------------------------------------------------------
// Handlers
// ---------------------------------------------------------------------------

// Handlers implements rest.StrictServerInterface.
// It uses a gRPC client to communicate with the library service.
type Handlers struct {
	Library booklibraryv1.BooklibraryClient
}

// ---------------------------------------------------------------------------
// REST operations — Reads
// ---------------------------------------------------------------------------

// GetAllBooks implements [rest.StrictServerInterface].
// GET /v1/books
func (h *Handlers) GetAllBooks(ctx context.Context, request rest.GetAllBooksRequestObject) (rest.GetAllBooksResponseObject, error) {
	p := request.Params

	in := &booklibraryv1.GetAllBooksRequest{
		Author:      p.Author,
		Limit:       int32(deref(p.Limit)),
		Consistency: toProtoConsistency(p.Consistency),
	}
	if p.Year != nil {
		year := int64(*p.Year)
		in.Year = &year
	}
	stream, err := h.Library.GetAllBooks(ctx, in)
	if err != nil {
		return nil, err
	}
	books, err := recvBooks(stream)
	if err != nil {
		return nil, err
	}
	return rest.GetAllBooks200JSONResponse{Books: books}, nil
}

// GetBook implements [rest.StrictServerInterface].
// GET /v1/books/{Booktitle}
func (h *Handlers) GetBook(ctx context.Context, request rest.GetBookRequestObject) (rest.GetBookResponseObject, error) {
	out, err := h.Library.GetBook(ctx, &booklibraryv1.GetBookRequest{
		Booktitle:   request.Booktitle,
		Consistency: toProtoConsistency(request.Params.Consistency),
	})
	if err != nil {
		return nil, err
	}
	return rest.GetBook200JSONResponse(bookFromProto(out.GetBook())), nil
}

// ---------------------------------------------------------------------------
// REST operations — Writes
// ---------------------------------------------------------------------------

// AddBook implements [rest.StrictServerInterface].
// POST /v1/books — add a new book to the library.
func (h *Handlers) AddBook(ctx context.Context, request rest.AddBookRequestObject) (rest.AddBookResponseObject, error) {

	out, err := h.Library.AddBook(ctx, &booklibraryv1.AddBookRequest{
		Booktitle: request.Body.Booktitle,
		Author:    request.Body.Author,
		Year:      request.Body.Year,
		Copies:    request.Body.Copies,
	})
	if err != nil {
		return nil, err
	}
	b := bookFromProto(out.GetBook())
	return rest.AddBook201JSONResponse(b), nil
}

// AddCopies implements [rest.StrictServerInterface].
// PATCH /v1/books/{Booktitle} — add copies to an existing book.
func (h *Handlers) AddCopies(ctx context.Context, request rest.AddCopiesRequestObject) (rest.AddCopiesResponseObject, error) {
	out, err := h.Library.AddCopies(ctx, &booklibraryv1.AddCopiesRequest{
		Booktitle: request.Booktitle,
		Copies:    request.Body.Copies,
	})
	if err != nil {
		return nil, err
	}
	return rest.AddCopies200JSONResponse(bookFromProto(out.GetBook())), nil
}

// RemoveBook implements [rest.StrictServerInterface].
// DELETE /v1/books/{Booktitle}
func (h *Handlers) RemoveBook(ctx context.Context, request rest.RemoveBookRequestObject) (rest.RemoveBookResponseObject, error) {
	if _, err := h.Library.RemoveBook(ctx, &booklibraryv1.RemoveBookRequest{
		Booktitle: request.Booktitle}); err != nil {
		return nil, err
	}
	return rest.RemoveBook204Response{}, nil
}

// UpdateCopy implements [rest.StrictServerInterface].
// PATCH /v1/books/{Booktitle}/copies/{CopyID}
func (h *Handlers) UpdateCopy(ctx context.Context, request rest.UpdateCopyRequestObject) (rest.UpdateCopyResponseObject, error) {

	if request.Body == nil {
		return nil, status.Error(codes.InvalidArgument, "request body is required")
	}
	var book *booklibraryv1.Book
	switch string(request.Body.Status) {
	case "borrowed":
		out, err := h.Library.BorrowBook(ctx, &booklibraryv1.BorrowBookRequest{
			Booktitle: request.Booktitle,
			CopyID:    request.CopyID,
			Userid:    request.Body.UserId,
		})
		if err != nil {
			return nil, err
		}
		book = out.GetBook()
	case "available":
		out, err := h.Library.ReturnBook(ctx, &booklibraryv1.ReturnBookRequest{
			Booktitle: request.Booktitle,
			CopyID:    request.CopyID,
			Userid:    request.Body.UserId,
		})
		if err != nil {
			return nil, err
		}
		book = out.GetBook()
	default:
		return nil, status.Error(codes.InvalidArgument, "invalid copy status")
	}
	return rest.UpdateCopy200JSONResponse(bookFromProto(book)), nil
}

// BuyBook implements [rest.StrictServerInterface].
// DELETE /v1/books/{Booktitle}/copies/{CopyID}
func (h *Handlers) BuyBook(ctx context.Context, request rest.BuyBookRequestObject) (rest.BuyBookResponseObject, error) {
	out, err := h.Library.BuyBook(ctx, &booklibraryv1.BuyBookRequest{
		Booktitle: request.Booktitle,
		CopyID:    request.CopyID,
	})
	if err != nil {
		return nil, err
	}
	return rest.BuyBook200JSONResponse(bookFromProto(out.GetBook())), nil
}

// ---------------------------------------------------------------------------
// HTTP server setup
// ---------------------------------------------------------------------------

// Compile-time check: the build fails here if a method is missing or has the
// wrong signature after you change openapi.yaml and regenerate.
var _ rest.StrictServerInterface = (*Handlers)(nil)

// NewHTTPHandler wires the strict handlers into a net/http mux.
func NewHTTPHandler(library booklibraryv1.BooklibraryClient, mux *http.ServeMux) http.Handler {
	strict := rest.NewStrictHandlerWithOptions(&Handlers{Library: library}, nil, rest.StrictHTTPServerOptions{
		// Malformed requests (bad JSON, wrong parameter types) -> 400.
		RequestErrorHandlerFunc: func(w http.ResponseWriter, r *http.Request, err error) {
			writeProblem(w, http.StatusBadRequest, err.Error())
		},
		// Errors returned by the handlers below (usually gRPC errors).
		ResponseErrorHandlerFunc: func(w http.ResponseWriter, r *http.Request, err error) {
			writeProblem(w, httpStatusFromGRPC(err), errorMessage(err))
		},
	})
	return rest.HandlerFromMux(strict, mux)
}

// ---------------------------------------------------------------------------
// gRPC streaming
// ---------------------------------------------------------------------------

// recvBooks receives the GetAllBooks gRPC stream.
// It collects books until fin is received.
// If the stream ends without fin, it returns an error.
func recvBooks(stream booklibraryv1.Booklibrary_GetAllBooksClient) ([]rest.Book, error) {
	books := []rest.Book{}
	for {
		msg, err := stream.Recv()
		if errors.Is(err, io.EOF) {
			return nil, status.Error(codes.Unavailable, "stream ended without fin")
		}
		if err != nil {
			return nil, err
		}
		if msg.GetBook() != nil {
			books = append(books, bookFromProto(msg.GetBook()))
		}
		if msg.GetFin() {
			return books, nil
		}
	}
}

// ---------------------------------------------------------------------------
// Helpers: REST <-> protobuf conversions and error mapping
// ---------------------------------------------------------------------------

// toProtoConsistency converts REST consistency into protobuf consistency.
// Sequential consistency is used when no value is provided.
func toProtoConsistency[T ~string](c *T) booklibraryv1.Consistency {
	if c != nil && string(*c) == "linearizable" {
		return booklibraryv1.Consistency_CONSISTENCY_LINEARIZABLE
	}
	return booklibraryv1.Consistency_CONSISTENCY_SEQUENTIAL // the documented default
}

// bookFromProto converts a protobuf Book into a REST Book.
func bookFromProto(b *booklibraryv1.Book) rest.Book {
	copies := []rest.Copy{}
	for _, c := range b.GetCopies() {
		copy := rest.Copy{
			CopyID: c.GetCopyID(),
			Status: rest.CopyStatus(c.GetStatus()),
		}
		if c.GetBorrowedBy() != "" {
			user := c.GetBorrowedBy()
			copy.BorrowedBy = &user
		}
		copies = append(copies, copy)
	}
	return rest.Book{
		Booktitle:       b.GetBooktitle(),
		Author:          b.GetAuthor(),
		Year:            b.GetYear(),
		TotalCopies:     b.GetTotalCopies(),
		AvailableCopies: b.GetAvailableCopies(),
		Copies:          copies,
	}
}

// deref returns the value of a pointer.
func deref[T any](p *T) T {
	var zero T
	if p == nil {
		return zero
	}
	return *p
}

// ---------------------------------------------------------------------------
// Helpers — Error handling
// ---------------------------------------------------------------------------

// httpStatusFromGRPC is the single place where gRPC status codes become HTTP
// status codes. Keep it consistent with the responses in openapi.yaml.
func httpStatusFromGRPC(err error) int {
	if _, ok := status.FromError(err); !ok {
		if errors.Is(err, context.DeadlineExceeded) {
			return http.StatusGatewayTimeout
		}
		return http.StatusInternalServerError
	}
	switch status.Code(err) {
	case codes.NotFound:
		return http.StatusNotFound // 404
	case codes.InvalidArgument:
		return http.StatusBadRequest // 400
	case codes.AlreadyExists:
		return http.StatusConflict // 409
	case codes.FailedPrecondition:
		return http.StatusConflict // 409
	case codes.Unimplemented:
		return http.StatusNotImplemented // 501
	case codes.Unavailable:
		return http.StatusServiceUnavailable // 503
	case codes.DeadlineExceeded:
		return http.StatusGatewayTimeout // 504
	default:
		return http.StatusInternalServerError // 500
	}
}

// errorMessage extracts the message from a gRPC error.
func errorMessage(err error) string {
	if st, ok := status.FromError(err); ok {
		return st.Message()
	}
	return err.Error()
}

// writeProblem writes an RFC 9457 problem-details body.
func writeProblem(w http.ResponseWriter, code int, detail string) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(rest.Problem{
		Title:  http.StatusText(code),
		Status: code,
		Detail: &detail,
	})
}
