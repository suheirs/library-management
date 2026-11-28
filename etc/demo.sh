#!/usr/bin/env sh
# Part II — Demonstration of the Library Management System.
# Start `make run` (and optionally `make run2`) first.
# Usage: ./etc/demo.sh [base-url]     default: http://localhost:8080
B=${1:-http://localhost:8080}
J='Content-Type: application/json'
set -x

# --- AddBook -------------------------------------------------------------
curl -si -X POST "$B/v1/books" -H "$J" -d '{"Booktitle":"Book A","author":"Sara","year":2020,"Copies":2}'
curl -si -X POST "$B/v1/books" -H "$J" -d '{"Booktitle":"Book B","author":"Suheir","year":2018,"Copies":1}'
# Errors
curl -si -X POST "$B/v1/books" -H "$J" -d '{"Booktitle":"Book A","author":"Sara","year":2020,"Copies":2}' | head -1  # 409
curl -si -X POST "$B/v1/books" -H "$J" -d '{"Booktitle":"Book C","author":"Sara","year":2020,"Copies":0}' | head -1  # 400
curl -si -X POST "$B/v1/books" -H "$J" -d '{"Booktitle":"Book C","author":"","year":2020,"Copies":2}' | head -1  # 400

# --- GetAllbooks ---------------------------------------------------------
curl -si "$B/v1/books"
curl -si "$B/v1/books?author=Sara"
curl -si "$B/v1/books?year=2018"
curl -si "$B/v1/books?limit=1"
curl -si "$B/v1/books?year=1900"
curl -si "$B/v1/books?consistency=linearizable"
curl -si "$B/v1/books?limit=-1" | head -1  # 400

# --- GetBook -------------------------------------------------------------
curl -si "$B/v1/books/Book%20A?consistency=sequential"
curl -si "$B/v1/books/Book%20A?consistency=linearizable"
curl -si "$B/v1/books/Unknown" | head -1  # 404

# --- AddCopies -----------------------------------------------------------
curl -si -X PATCH "$B/v1/books/Book%20A" -H "$J" -d '{"copies":2}'
# Verify the updated book
curl -si "$B/v1/books/Book%20A"
# Errors
curl -si -X PATCH "$B/v1/books/Book%20A" -H "$J" -d '{"copies":-2}' | head -1  # 400
curl -si -X PATCH "$B/v1/books/Unknown" -H "$J" -d '{"copies":2}' | head -1  # 404


# --- BorrowBook ----------------------------------------------------------
curl -si -X PATCH "$B/v1/books/Book%20A/copies/Copy1" -H "$J" -d '{"status":"borrowed","userId":"user1"}'
curl -si -X PATCH "$B/v1/books/Book%20A/copies/Copy2" -H "$J" -d '{"status":"borrowed","userId":"user2"}'
# Verify the borrowed copies
curl -si "$B/v1/books/Book%20A"
# Errors
curl -si -X PATCH "$B/v1/books/Book%20A/copies/Copy1" -H "$J" -d '{"status":"borrowed","userId":"user3"}' | head -1  # 409
curl -si -X PATCH "$B/v1/books/Book%20A/copies/Copy3" -H "$J" -d '{"status":"borrowed","userId":""}' | head -1  # 400
curl -si -X PATCH "$B/v1/books/Unknown/copies/Copy1" -H "$J" -d '{"status":"borrowed","userId":"user1"}' | head -1  # 404
curl -si -X PATCH "$B/v1/books/Book%20A/copies/Copy99" -H "$J" -d '{"status":"borrowed","userId":"user1"}' | head -1  # 404

# --- ReturnBook ----------------------------------------------------------
# Errors
curl -si -X PATCH "$B/v1/books/Book%20A/copies/Copy1" -H "$J" -d '{"status":"available","userId":"user2"}' | head -1  # 409
curl -si -X PATCH "$B/v1/books/Book%20A/copies/Copy3" -H "$J" -d '{"status":"available","userId":"user1"}' | head -1  # 409
curl -si -X PATCH "$B/v1/books/Book%20A/copies/Copy1" -H "$J" -d '{"status":"available","userId":""}' | head -1  # 400
curl -si -X PATCH "$B/v1/books/Unknown/copies/Copy1" -H "$J" -d '{"status":"available","userId":"user1"}' | head -1  # 404
# Successful return
curl -si -X PATCH "$B/v1/books/Book%20A/copies/Copy1" -H "$J" -d '{"status":"available","userId":"user1"}'
# Verify the returned copy
curl -si "$B/v1/books/Book%20A"

# --- RemoveBook ----------------------------------------------------------
# Book A cannot be removed because Copy2 is still borrowed
curl -si -X DELETE "$B/v1/books/Book%20A" | head -1  # 409
# Unknown book
curl -si -X DELETE "$B/v1/books/Unknown" | head -1  # 404
# Remove Book B
curl -si -X DELETE "$B/v1/books/Book%20B" | head -1  # 204
# Verify Book B no longer exists
curl -si "$B/v1/books/Book%20B" | head -1  # 404

# --- BuyBook -------------------------------------------------------------
# Buy the available Copy3
curl -si -X DELETE "$B/v1/books/Book%20A/copies/Copy3"
# Verify the updated book
curl -si "$B/v1/books/Book%20A"
# Cannot buy a borrowed copy
curl -si -X DELETE "$B/v1/books/Book%20A/copies/Copy2" | head -1  # 409
# Missing copy
curl -si -X DELETE "$B/v1/books/Book%20A/copies/Copy99" | head -1  # 404
# Missing book
curl -si -X DELETE "$B/v1/books/Unknown/copies/Copy1" | head -1  # 404


# --- Concurrent writes ---------------------------------------------------
# Five requests add one copy each to Book A at the same time.
# Expected: totalCopies = 8, availableCopies = 7
for i in 1 2 3 4 5; do
    curl -s -o /dev/null -w "AddCopies $i: %{http_code}\n" \
        -X PATCH "$B/v1/books/Book%20A" \
        -H "$J" -d '{"copies":1}' &
done
wait
# Verify that all five updates were applied
curl -si "$B/v1/books/Book%20A"


# --- docs -----------------------------------------------------------------
curl -s  "$B/openapi.yaml" | head -3
curl -si "$B/docs"   | head -1                                        # Swagger UI (open in a browser)
curl -si "$B/editor" | head -1                                        # Swagger Editor (open in a browser)
