#!/usr/bin/env sh

# Part II — End-to-end check of the Library Management System.
# Tests real state, error responses, forwarding, and concurrent writes.
# Run from the project root: ./etc/check.sh

set -eu
cd "$(dirname "$0")/.."

step() { printf '\n== %s\n' "$*"; }

step "1/5 generators"
command -v protoc >/dev/null || { echo "protoc not found"; exit 1; }
make setup >/dev/null
protoc --version

step "2/5 generate, vet, build"
make build

step "3/5 start n1 (:18080/:15051) and n2 (:18081 -> n1)"

# Start with an empty library.
./bin/server -id n1 -http :18080 -grpc :15051 >/tmp/library-n1.log 2>&1 & P1=$!
./bin/server -id n2 -http :18081 -grpc :15052 -target localhost:15051 >/tmp/library-n2.log 2>&1 & P2=$!

trap 'kill "$P1" "$P2" 2>/dev/null || true' EXIT

ready=0
for i in 1 2 3 4 5 6 7 8 9 10; do
    if curl -sf -o /dev/null http://localhost:18080/openapi.yaml &&
       curl -sf -o /dev/null http://localhost:18081/openapi.yaml; then
        ready=1
        break
    fi
    sleep 0.3
done

if [ "$ready" -ne 1 ]; then
    echo "Servers did not start"
    exit 1
fi

step "4/5 operations on real state"

FAIL=0
J='Content-Type: application/json'
B=http://localhost:18080

# Check an HTTP response code.
expect() {
    want=$1 m=$2 p=$3
    shift 3

    got=$(curl -s -o /tmp/library-check-body -w '%{http_code}' -X "$m" "$B$p" "$@") || {
        echo "FAIL request: $m $p"
        FAIL=1
        return
    }
    if [ "$got" = "$want" ]; then
        printf '  ok   %s %-6s %s\n' "$got" "$m" "$p"
    else
        printf '  FAIL %s %-6s %s (want %s)\n' "$got" "$m" "$p" "$want"
        FAIL=1
    fi
}

# Check that the response contains the expected data.
body() {
    if grep -Fq "$1" /tmp/library-check-body; then
        printf '  ok   body contains %s\n' "$1"
    else
        printf '  FAIL body missing %s\n' "$1"
        FAIL=1
    fi
}

# --- AddBook -------------------------------------------------------------

expect 201 POST "/v1/books" -H "$J" -d '{"Booktitle":"Book A","author":"Sara","year":2020,"Copies":2}'
expect 201 POST "/v1/books" -H "$J" -d '{"Booktitle":"Book B","author":"Suheir","year":2018,"Copies":1}'
expect 409 POST "/v1/books" -H "$J" -d '{"Booktitle":"Book A","author":"Sara","year":2020,"Copies":2}'
expect 400 POST "/v1/books" -H "$J" -d '{"Booktitle":"Book C","author":"Sara","year":2020,"Copies":0}'
expect 400 POST "/v1/books" -H "$J" -d '{"Booktitle":"Book C","author":"","year":2020,"Copies":2}'


# --- GetAllBooks ---------------------------------------------------------

expect 200 GET "/v1/books"
body '"Booktitle":"Book A"'

expect 200 GET "/v1/books?author=Sara"
body '"Booktitle":"Book A"'

expect 200 GET "/v1/books?year=2018"
body '"Booktitle":"Book B"'

expect 200 GET "/v1/books?limit=1"

expect 200 GET "/v1/books?consistency=linearizable"

expect 400 GET "/v1/books?limit=-1"


# --- GetBook -------------------------------------------------------------

expect 200 GET "/v1/books/Book%20A"
body '"totalCopies":2'

expect 200 GET "/v1/books/Book%20A?consistency=linearizable"

expect 404 GET "/v1/books/Unknown"


# --- AddCopies -----------------------------------------------------------

expect 200 PATCH "/v1/books/Book%20A" -H "$J" -d '{"copies":2}'
body '"totalCopies":4'

expect 200 GET "/v1/books/Book%20A"
body '"availableCopies":4'

expect 400 PATCH "/v1/books/Book%20A" -H "$J" -d '{"copies":-2}'

expect 404 PATCH "/v1/books/Unknown" -H "$J" -d '{"copies":2}'


# --- BorrowBook ----------------------------------------------------------
expect 200 PATCH "/v1/books/Book%20A/copies/Copy1" -H "$J" -d '{"status":"borrowed","userId":"user1"}'
expect 200 PATCH "/v1/books/Book%20A/copies/Copy2" -H "$J" -d '{"status":"borrowed","userId":"user2"}'
expect 200 GET "/v1/books/Book%20A"
body '"availableCopies":2'
expect 409 PATCH "/v1/books/Book%20A/copies/Copy1" -H "$J" -d '{"status":"borrowed","userId":"user3"}'
expect 400 PATCH "/v1/books/Book%20A/copies/Copy3" -H "$J" -d '{"status":"borrowed","userId":""}'
expect 404 PATCH "/v1/books/Unknown/copies/Copy1" -H "$J" -d '{"status":"borrowed","userId":"user1"}'
expect 404 PATCH "/v1/books/Book%20A/copies/Copy99" -H "$J" -d '{"status":"borrowed","userId":"user1"}'


# --- ReturnBook ----------------------------------------------------------

expect 409 PATCH "/v1/books/Book%20A/copies/Copy1" -H "$J" -d '{"status":"available","userId":"user2"}'
expect 409 PATCH "/v1/books/Book%20A/copies/Copy3" -H "$J" -d '{"status":"available","userId":"user1"}'
expect 400 PATCH "/v1/books/Book%20A/copies/Copy1" -H "$J" -d '{"status":"available","userId":""}'
expect 404 PATCH "/v1/books/Unknown/copies/Copy1" -H "$J" -d '{"status":"available","userId":"user1"}'
expect 200 PATCH "/v1/books/Book%20A/copies/Copy1" -H "$J" -d '{"status":"available","userId":"user1"}'
expect 200 GET "/v1/books/Book%20A"
body '"availableCopies":3'


# --- RemoveBook ----------------------------------------------------------

# Copy2 is still borrowed.
expect 409 DELETE "/v1/books/Book%20A"
expect 404 DELETE "/v1/books/Unknown"
expect 204 DELETE "/v1/books/Book%20B"
expect 404 GET "/v1/books/Book%20B"


# --- BuyBook -------------------------------------------------------------

expect 200 DELETE "/v1/books/Book%20A/copies/Copy3"
body '"totalCopies":3'
expect 409 DELETE "/v1/books/Book%20A/copies/Copy2"
expect 404 DELETE "/v1/books/Book%20A/copies/Copy99"
expect 404 DELETE "/v1/books/Unknown/copies/Copy1"


# --- Error format --------------------------------------------------------

curl -si "$B/v1/books/Unknown" |
    grep -qi '^content-type: application/problem+json' &&
    echo "  ok   problem+json errors" ||
    { echo "  FAIL problem+json errors"; FAIL=1; }


# --- Forwarding ----------------------------------------------------------

# n2 should see the state maintained by n1.
B=http://localhost:18081
expect 200 GET "/v1/books/Book%20A"
body '"totalCopies":3'
# Write through n2.
expect 200 PATCH "/v1/books/Book%20A" -H "$J" -d '{"copies":1}'
# Read through n1.
B=http://localhost:18080
expect 200 GET "/v1/books/Book%20A"
body '"totalCopies":4'
step "5/5 concurrent writes"

# 40 concurrent AddCopies operations through both servers.
PIDS=""

for i in $(seq 1 20); do
    curl -fs -o /dev/null -X PATCH "$B/v1/books/Book%20A" \
        -H "$J" -d '{"copies":1}' &
    PIDS="$PIDS $!"

    curl -fs -o /dev/null -X PATCH "http://localhost:18081/v1/books/Book%20A" \
        -H "$J" -d '{"copies":1}' &
    PIDS="$PIDS $!"
done

for pid in $PIDS; do
    if ! wait "$pid"; then
        echo "  FAIL concurrent request"
        FAIL=1
    fi
done

# The book had 4 copies before the concurrent requests.
# All 40 additions must be applied.
expect 200 GET "/v1/books/Book%20A"
body '"totalCopies":44'
body '"availableCopies":43'


# --- Forwarding failure --------------------------------------------------

# After n1 stops, n2 cannot reach the gRPC server.
kill "$P1" 2>/dev/null || true
wait "$P1" 2>/dev/null || true

B=http://localhost:18081
expect 503 GET "/v1/books/Book%20A"


echo
if [ "$FAIL" = 0 ]; then
    echo "ALL CHECKS PASSED"
else
    echo "SOME CHECKS FAILED (logs: /tmp/library-n1.log, /tmp/library-n2.log)"
    exit 1
fi