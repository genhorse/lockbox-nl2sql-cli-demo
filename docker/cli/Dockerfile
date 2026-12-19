FROM golang:1.26-alpine AS builder

RUN apk add --no-cache sqlite

WORKDIR /src
COPY go.mod go.sum* ./
RUN go mod download

COPY hr_sqlite.sql /src
COPY main.go /src
RUN CGO_ENABLED=0 GOOS=linux go build -o /out/nl2sql-demo .
RUN sqlite3 /out/hr_demo.db < /src/hr_sqlite.sql

FROM alpine:3.20
RUN apk add --no-cache ca-certificates
WORKDIR /app

COPY --from=builder /out/nl2sql-demo /usr/local/bin/nl2sql-demo
COPY --from=builder /out/hr_demo.db /app/hr_demo.db
COPY docker/cli/entrypoint.sh /app/entrypoint.sh
COPY schema_hints.json /app/schema_hints.json
RUN chmod +x /app/entrypoint.sh
