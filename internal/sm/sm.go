// PART II, STEP 2 — The command logic of the key-value store (the EXAMPLE).
//
// Package sm is the state machine: a state, and commands that read it or
// update it. It is pure: no I/O, no clocks, no randomness, no goroutines, no
// locks, no globals. Every replica that starts from the same state and runs
// the same commands in the same order ends in the same state, with the same
// results (Part III relies on this).
//
//   - Execute runs one command on the state: it updates the state in place
//     and returns the Result for the client. It is the only code that
//     changes the state.
//   - A command that fails changes nothing: a Write is all or nothing.
//
// Entries in the state are never modified, only replaced, so results may
// share them with the state.
package sm

import (
	"slices"
	"strconv"
	"strings"

	booklibraryv1 "github.com/your-team/kvs/gen/booklibrary/v1"
	"google.golang.org/protobuf/proto"
)

// NewState returns the empty state.
func NewState() *booklibraryv1.State {
	return &booklibraryv1.State{
		Books:           map[string]*booklibraryv1.Book{},
		NextCopyNumbers: map[string]int64{},
	}
}

// Execute runs one command on s: it updates s and returns the Result.
// A failed command leaves s unchanged: a Write is all or nothing.
func Execute(s *booklibraryv1.State, c *booklibraryv1.Command) *booklibraryv1.Result {

	switch k := c.GetKind().(type) {
	case *booklibraryv1.Command_Getallbooks:
		return GetAllBooks(s, k.Getallbooks)
	case *booklibraryv1.Command_Getbook:
		return getBook(s, k.Getbook)
	case *booklibraryv1.Command_Addbook:
		return addBook(s, k.Addbook)
	case *booklibraryv1.Command_Addcopies:
		return addCopies(s, k.Addcopies)
	case *booklibraryv1.Command_Removebook:
		return removeBook(s, k.Removebook)
	case *booklibraryv1.Command_Borrowbook:
		return borrowBook(s, k.Borrowbook)
	case *booklibraryv1.Command_Buybook:
		return buyBook(s, k.Buybook)
	case *booklibraryv1.Command_Returnbook:
		return returnBook(s, k.Returnbook)
	default:
		return fail(booklibraryv1.Code_CODE_INVALID_ARGUMENT, "empty command")
	}
}

// ---- snapshots ----

// TakeSnapshot copies the state into a Snapshot; applied = commands so far.
func TakeSnapshot(s *booklibraryv1.State, applied int64) *booklibraryv1.Snapshot {
	return &booklibraryv1.Snapshot{
		State: proto.Clone(s).(*booklibraryv1.State), Applied: applied}
}

// Restore returns the state stored in a snapshot, as a fresh copy.
func Restore(snap *booklibraryv1.Snapshot) (*booklibraryv1.State, int64) {

	if snap == nil || snap.GetState() == nil {
		return NewState(), 0
	}
	s := proto.Clone(snap.GetState()).(*booklibraryv1.State)
	if s.Books == nil {
		s.Books = map[string]*booklibraryv1.Book{}
	}
	if s.NextCopyNumbers == nil {
		s.NextCopyNumbers = map[string]int64{}
	}
	return s, snap.GetApplied()
}

// ---- GetAllBooks ----
func GetAllBooks(s *booklibraryv1.State, q *booklibraryv1.GetAllBooks) *booklibraryv1.Result {

	if q.GetLimit() < 0 {
		return fail(booklibraryv1.Code_CODE_INVALID_ARGUMENT, "limit must be >= 0")
	}
	var books []*booklibraryv1.Book
	for _, book := range s.GetBooks() {
		if q.Author != nil && !strings.Contains(strings.ToLower(book.GetAuthor()), strings.ToLower(q.GetAuthor())) {
			continue
		}
		if q.Year != nil && book.GetYear() != q.GetYear() {
			continue
		}
		books = append(books, proto.Clone(book).(*booklibraryv1.Book))
	}
	slices.SortFunc(books, func(a, b *booklibraryv1.Book) int { return strings.Compare(a.GetBooktitle(), b.GetBooktitle()) })
	if l := int(q.GetLimit()); l > 0 && len(books) > l {
		books = books[:l]
	}
	return &booklibraryv1.Result{
		Code:  booklibraryv1.Code_CODE_OK,
		Books: books,
	}
}

// ---- GetBook ----
func getBook(s *booklibraryv1.State, q *booklibraryv1.GetBook) *booklibraryv1.Result {

	book, exists := s.GetBooks()[q.GetBooktitle()]
	if !exists {
		return fail(booklibraryv1.Code_CODE_NOT_FOUND, "book not found: "+q.GetBooktitle())
	}

	return &booklibraryv1.Result{
		Code: booklibraryv1.Code_CODE_OK,
		Books: []*booklibraryv1.Book{
			proto.Clone(book).(*booklibraryv1.Book),
		},
	}
}

// ---- addBook ----
func addBook(s *booklibraryv1.State, q *booklibraryv1.AddBook) *booklibraryv1.Result {
	title := q.GetBooktitle()
	if title == "" || q.GetAuthor() == "" {
		return fail(booklibraryv1.Code_CODE_INVALID_ARGUMENT,
			"book title and author are required")
	}
	if q.GetCopies() <= 0 {
		return fail(booklibraryv1.Code_CODE_INVALID_ARGUMENT,
			"copies must be positive")
	}
	if _, exists := s.GetBooks()[title]; exists {
		return fail(booklibraryv1.Code_CODE_ALREADY_EXISTS,
			"book already exists: "+title)
	}
	book := &booklibraryv1.Book{
		Booktitle:       title,
		Author:          q.GetAuthor(),
		Year:            q.GetYear(),
		TotalCopies:     q.GetCopies(),
		AvailableCopies: q.GetCopies(),
	}
	next := s.GetNextCopyNumbers()[title]
	if next <= 0 {
		next = 1
	}
	for i := int64(0); i < q.GetCopies(); i++ {
		copy := &booklibraryv1.Copy{
			CopyID: "Copy" + strconv.FormatInt(next, 10),
			Status: "available",
		}

		book.Copies = append(book.Copies, copy)
		next++
	}
	// Commit the changes only after validation.
	if s.Books == nil {
		s.Books = map[string]*booklibraryv1.Book{}
	}
	if s.NextCopyNumbers == nil {
		s.NextCopyNumbers = map[string]int64{}
	}
	s.Books[title] = book
	s.NextCopyNumbers[title] = next
	return &booklibraryv1.Result{
		Code:  booklibraryv1.Code_CODE_OK,
		Books: []*booklibraryv1.Book{book},
	}
}

// ---- addCopies ----
func addCopies(s *booklibraryv1.State, q *booklibraryv1.AddCopies) *booklibraryv1.Result {

	title := q.GetBooktitle()
	if q.GetCopies() <= 0 {
		return fail(booklibraryv1.Code_CODE_INVALID_ARGUMENT,
			"copies must be positive")
	}
	old, exists := s.GetBooks()[title]
	if !exists {
		return fail(booklibraryv1.Code_CODE_NOT_FOUND,
			"book not found: "+title)
	}
	book := proto.Clone(old).(*booklibraryv1.Book)
	next := s.GetNextCopyNumbers()[title]
	if next <= 0 {
		next = old.GetTotalCopies() + 1
	}
	for i := int64(0); i < q.GetCopies(); i++ {
		copy := &booklibraryv1.Copy{
			CopyID: "Copy" + strconv.FormatInt(next, 10),
			Status: "available",
		}
		book.Copies = append(book.Copies, copy)
		next++
	}
	book.TotalCopies += q.GetCopies()
	book.AvailableCopies += q.GetCopies()
	if s.NextCopyNumbers == nil {
		s.NextCopyNumbers = map[string]int64{}
	}
	// Commit.
	s.Books[title] = book
	s.NextCopyNumbers[title] = next
	return &booklibraryv1.Result{
		Code:  booklibraryv1.Code_CODE_OK,
		Books: []*booklibraryv1.Book{book},
	}
}

// ---- RemoveBook ----
func removeBook(s *booklibraryv1.State, q *booklibraryv1.RemoveBook) *booklibraryv1.Result {

	title := q.GetBooktitle()
	book, exists := s.GetBooks()[title]
	if !exists {
		return fail(booklibraryv1.Code_CODE_NOT_FOUND,
			"book not found: "+title)
	}
	if book.GetTotalCopies() != book.GetAvailableCopies() {
		return fail(booklibraryv1.Code_CODE_FAILED_PRECONDITION,
			"cannot remove a book with borrowed copies")
	}
	for _, copy := range book.GetCopies() {
		if copy.GetStatus() != "available" {
			return fail(booklibraryv1.Code_CODE_FAILED_PRECONDITION,
				"cannot remove a book with borrowed copies")
		}
	}
	delete(s.Books, title)
	return &booklibraryv1.Result{
		Code: booklibraryv1.Code_CODE_OK,
	}
}

// ---- borrowBook ----
func borrowBook(s *booklibraryv1.State, q *booklibraryv1.BorrowBook) *booklibraryv1.Result {

	if q.GetUserid() == "" || q.GetCopyID() == "" {
		return fail(booklibraryv1.Code_CODE_INVALID_ARGUMENT,
			"user ID and copy ID are required")
	}
	old, exists := s.GetBooks()[q.GetBooktitle()]
	if !exists {
		return fail(booklibraryv1.Code_CODE_NOT_FOUND,
			"book not found: "+q.GetBooktitle())
	}
	index := -1
	for i, copy := range old.GetCopies() {
		if copy.GetCopyID() == q.GetCopyID() {
			index = i
			break
		}
	}
	if index == -1 {
		return fail(booklibraryv1.Code_CODE_NOT_FOUND,
			"copy not found: "+q.GetCopyID())
	}
	if old.Copies[index].GetStatus() != "available" {
		return fail(booklibraryv1.Code_CODE_FAILED_PRECONDITION,
			"copy is not available")
	}
	for _, copy := range old.GetCopies() {
		if copy.GetStatus() == "borrowed" &&
			copy.GetBorrowedBy() == q.GetUserid() {

			return fail(booklibraryv1.Code_CODE_FAILED_PRECONDITION,
				"user already borrowed this book")
		}
	}
	book := proto.Clone(old).(*booklibraryv1.Book)
	book.Copies[index].Status = "borrowed"
	book.Copies[index].BorrowedBy = q.GetUserid()
	book.AvailableCopies--
	s.Books[q.GetBooktitle()] = book
	return &booklibraryv1.Result{
		Code:  booklibraryv1.Code_CODE_OK,
		Books: []*booklibraryv1.Book{book},
	}
}

// ---- ReturnBook ----
func returnBook(s *booklibraryv1.State, q *booklibraryv1.ReturnBook) *booklibraryv1.Result {

	if q.GetUserid() == "" || q.GetCopyID() == "" {
		return fail(booklibraryv1.Code_CODE_INVALID_ARGUMENT,
			"user ID and copy ID are required")
	}
	old, exists := s.GetBooks()[q.GetBooktitle()]
	if !exists {
		return fail(booklibraryv1.Code_CODE_NOT_FOUND,
			"book not found: "+q.GetBooktitle())
	}
	index := -1
	for i, copy := range old.GetCopies() {
		if copy.GetCopyID() == q.GetCopyID() {
			index = i
			break
		}
	}
	if index == -1 {
		return fail(booklibraryv1.Code_CODE_NOT_FOUND,
			"copy not found: "+q.GetCopyID())
	}
	copy := old.Copies[index]
	if copy.GetStatus() != "borrowed" ||
		copy.GetBorrowedBy() != q.GetUserid() {

		return fail(booklibraryv1.Code_CODE_FAILED_PRECONDITION,
			"user did not borrow this copy")
	}
	book := proto.Clone(old).(*booklibraryv1.Book)
	book.Copies[index].Status = "available"
	book.Copies[index].BorrowedBy = ""
	book.AvailableCopies++
	s.Books[q.GetBooktitle()] = book
	return &booklibraryv1.Result{
		Code:  booklibraryv1.Code_CODE_OK,
		Books: []*booklibraryv1.Book{book},
	}
}

// ---- buyBook ----
func buyBook(s *booklibraryv1.State, q *booklibraryv1.BuyBook) *booklibraryv1.Result {

	if q.GetCopyID() == "" {
		return fail(booklibraryv1.Code_CODE_INVALID_ARGUMENT,
			"copy ID is required")
	}
	old, exists := s.GetBooks()[q.GetBooktitle()]
	if !exists {
		return fail(booklibraryv1.Code_CODE_NOT_FOUND,
			"book not found: "+q.GetBooktitle())
	}
	index := -1
	for i, copy := range old.GetCopies() {
		if copy.GetCopyID() == q.GetCopyID() {
			index = i
			break
		}
	}
	if index == -1 {
		return fail(booklibraryv1.Code_CODE_NOT_FOUND,
			"copy not found: "+q.GetCopyID())
	}
	if old.Copies[index].GetStatus() != "available" {
		return fail(booklibraryv1.Code_CODE_FAILED_PRECONDITION,
			"cannot buy a borrowed copy")
	}
	book := proto.Clone(old).(*booklibraryv1.Book)
	book.Copies = append(book.Copies[:index], book.Copies[index+1:]...)
	book.TotalCopies--
	book.AvailableCopies--
	s.Books[q.GetBooktitle()] = book
	return &booklibraryv1.Result{
		Code:  booklibraryv1.Code_CODE_OK,
		Books: []*booklibraryv1.Book{book},
	}
}

func fail(c booklibraryv1.Code, msg string) *booklibraryv1.Result {
	return &booklibraryv1.Result{Code: c, Message: msg}
}
