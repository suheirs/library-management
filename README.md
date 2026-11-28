
# Library Management System - Parts I and II

## Project Overview

The service manages operations on books, such as searching,
adding, buying, removing, borrowing and returning books,
as well as adding copies to existing books.

Each book is identified by its unique title and contains information about its author, publication year, total number of copies and number of available copies.

Each physical copy has a unique CopyID within its book and a status
indicating whether it is available or borrowed.

Clients communicate with the service through a REST API, which
uses gRPC calls to communicate with the library server.

In Part II, the server uses an executor and a state machine to process
library commands and update the library state. Unlike Part I,
the operations now make real changes to the state.

## Prerequisites

Before building and running the project, make sure the following tools are installed:

- Go >= 1.26
- Protocol Buffers compiler (protoc)
- GNU Make
- curl

The project was developed and tested on Ubuntu using WSL2.

The required code generators are installed using the make setup command.

## Build

Run the following commands from the project root directory.

Install the required code generators (one-time setup):

```sh
make setup
```

Generate the REST and gRPC code and build the project:

```sh
make build
```

The build command generates the required code from the OpenAPI
and protobuf specifications, including the state machine definitions
in sm.proto. It also checks the Go code using go vet and compiles
the server.

The executable is created at `bin/server`.

## Run the Servers

Start the first server in a terminal:

```sh
make run
```

Start the second server in another terminal:

```sh
make run2
```

| Server | HTTP port | gRPC port |
|--------|-----------|-----------|
| n1     | 8080      | 50051     |
| n2     | 8081      | 50052     |

The first server handles REST requests by issuing gRPC calls
to its own gRPC service. The gRPC service sends commands to
the executor, which processes them using the state machine.

The second server forwards REST requests to the gRPC service
of n1.

In Part II, the library maintains its state while the server is running.
The server starts with an empty library unless a snapshot is provided.
Restarting without a snapshot resets the library state.

Keep n1 running during the demonstration.
When testing forwarding, n2 must also be running.
To stop a server, press Ctrl+C in its terminal.

## Demonstration

The `etc/demo.sh` script demonstrates all eight library operations,
including successful responses and error cases.

In Part II, the operations modify the library state. 
The script also demonstrates that changes remain visible to later
requests while the server is running, and tests concurrent writes.

Start the first server using:
```sh
make run
```
Then, in another terminal, run:


```sh
make demo
```

To test the second server (n2), run:

```sh
make run2
```
Then run:

```sh
./etc/demo.sh http://localhost:8081
```
The second server forwards requests to n1 through gRPC.

The demonstration should run on an initially empty library.
Since the server now maintains state, restart n1 before running
the demonstration again.

The `etc/check.sh` script automatically checks the HTTP status codes,
state changes, forwarding between servers, and concurrent writes.

To run the automatic checks:

```sh
./etc/check.sh
```

## REST API Overview

The Library Management System provides eight operations:

| Method | Path | Operation |
|---|---|---|
| GET | `/v1/books` | GetAllBooks |
| GET | `/v1/books/{Booktitle}` | GetBook |
| POST | `/v1/books` | AddBook |
| PATCH | `/v1/books/{Booktitle}` | AddCopies |
| DELETE | `/v1/books/{Booktitle}` | RemoveBook |
| PATCH | `/v1/books/{Booktitle}/copies/{CopyID}` | BorrowBook |
| PATCH | `/v1/books/{Booktitle}/copies/{CopyID}` | ReturnBook |
| DELETE | `/v1/books/{Booktitle}/copies/{CopyID}` | BuyBook |

Each book has a unique title, and each physical copy has a CopyID
that identifies it within the book.

BorrowBook and ReturnBook use the same PATCH endpoint.
Setting the copy status to "borrowed" borrows the copy, while setting
it to "available" returns the copy.

BuyBook uses DELETE to remove a specific available copy from the library.

Read operations allow clients to choose between sequential
and linearizable consistency.

Write operations are defined as linearizable.
The distributed consistency guarantees will be implemented in Part III.

The complete API specification is available in `api/openapi.yaml`.


## API Documentation

Once the server is running, the REST API can be viewed and
tested using the following tools:

- Swagger UI: http://localhost:8080/docs
- Swagger Editor: http://localhost:8080/editor
- OpenAPI specification: http://localhost:8080/openapi.yaml

Swagger UI allows users to explore the eight REST operations
and send HTTP requests using the "Try it out" feature.

Swagger Editor allows users to view, edit and validate the
OpenAPI specification.

The same tools are also available on the second server
through port 8081.

The REST API is defined in `api/openapi.yaml`, and the gRPC
service is defined in `proto/booklibrary/v1/booklibrary.proto`.

## Project Structure

| File or Directory | Description |
|---|---|
| `api/openapi.yaml` | REST API specification |
| `api/oapi-codegen.yaml` | REST code generator configuration |
| `api/spec.go` | Serves the OpenAPI specification |
| `api/docs.html` | Swagger UI |
| `api/editor.html` | Swagger Editor |
| `proto/booklibrary/v1/booklibrary.proto` | gRPC service and message definitions |
| `proto/booklibrary/v1/sm.proto` | State machine state, commands and results |
| `internal/grpcsvc/server.go` | gRPC service that submits commands to the executor |
| `internal/grpcsvc/convert.go` | Converts gRPC requests into state machine commands |
| `internal/httpapi/handlers.go` | REST handlers, RPC calls and error mapping |
| `internal/sm/sm.go` | State machine implementation |
| `internal/sm/sm_test.go` | State machine tests |
| `internal/executor/executor.go` | Processes commands sequentially through a queue |
| `internal/executor/executor_test.go` | Executor tests |
| `cmd/server/main.go` | Initializes and connects the HTTP and gRPC servers |
| `etc/demo.sh` | Demonstration of the library operations |
| `etc/check.sh` | Automatic end-to-end tests |
| `Makefile` | Commands for generating, building, testing and running the project |
| `go.mod` | Go module and dependencies |
| `gen/` | Automatically generated REST and gRPC code |

The generated code in `gen/` should not be edited manually.
It is regenerated using `make build`.


## State Machine

In Part II, the library state contains the books and their individual copies.
Each copy has an identifier and a status indicating whether it is
available or borrowed.

Library operations are represented as commands.
The executor processes these commands one at a time,
and the state machine applies them to the library state.

The state machine is deterministic, meaning that the same commands
applied to the same initial state produce the same results.

If a command fails, the library state remains unchanged.

The system also supports snapshots, which can be used to restore
the library state when starting the server.

## Testing

The project includes tests for the state machine and executor,
as well as end-to-end tests of the REST API.

To run the state machine tests:

```sh
go test ./internal/sm -v
```

To run all tests:

```sh
make test
```

To check for data races:

```sh
go test -race ./...
```

To run the automatic end-to-end checks:

```sh
./etc/check.sh
```

The tests check successful operations, error cases, state changes,
deterministic execution, snapshots and concurrent writes.