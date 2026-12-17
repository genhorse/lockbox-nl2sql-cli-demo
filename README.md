# LockBox NL-to-SQL CLI Demo

Lightweight **Pure Go (`CGO_ENABLED=0`)** offline NL-to-SQL command-line demo backed by a local `llama.cpp` server (`llama-server`).
Supports **SQLite** (default), **PostgreSQL**, **MySQL**, and **Oracle** with CLI connection flags and optional JSON field descriptions.

## Quick Start (SQLite Default)

```bash
go mod tidy
CGO_ENABLED=0 go build -o nl2sql-demo .
sqlite3 hr_demo.db < hr_sqlite.sql

./nl2sql-demo \
  --driver sqlite \
  --db hr_demo.db \
  --schema-json schema_hints.json \
  --model gemma-4-12b-it \
  -q "Show each employee full name, department name, and manager full name"
```

## Multi-Database CLI Examples

```bash
# PostgreSQL
./nl2sql-demo --driver postgres --host 127.0.0.1 --port 5432 --db hrdb --user hr --password secret --schema-json schema_hints.json -q "Average salary by department"

# MySQL
./nl2sql-demo --driver mysql --host 127.0.0.1 --port 3306 --db hr --user root --password secret --schema-json schema_hints.json -q "Top 5 highest paid employees"

# Oracle
./nl2sql-demo --driver oracle --host 127.0.0.1 --port 1521 --db FREEPDB1 --user hr --password secret --schema-json schema_hints.json -q "Count employees by country"
```

## 2B vs. Gemma 4 12B Instruct on Normalized Schemas

Small 2B-class models run easily on modest office CPUs and handle single-table lookups well, but on multi-table relational schemas with joins, self-joins (`manager_id`), and nullable foreign keys (`department_id`), **Gemma 4 12B Instruct** produces significantly more reliable SQL queries.

This repository is a minimal engineering demo. Full commercial workflows—including spreadsheet-driven configuration for non-technical office staff and enterprise integrations—are part of **LockBox Analytics**.
