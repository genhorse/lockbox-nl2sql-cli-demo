# lockbox-nl2sql-cli-demo

Pure Go (`CGO_ENABLED=0`) offline NL-to-SQL CLI demo powered by a local `llama.cpp` (`llama-server`).
Supports **SQLite** (default), **PostgreSQL**, **MySQL**, and **Oracle** with optional JSON schema descriptions (`schema_hints.json`) and built-in read-only SQL validation.

> **Note:** This repository is a minimal, MIT-licensed engineering demo. It does not include commercial **LockBox Analytics** components (desktop launcher, Excel batch execution engine, schema-guard retry loop, or configuration UI).

## Features

- **Zero CGO dependencies** — compiles to a single static binary on Windows, Linux, and macOS.
- **4 database drivers:** `sqlite`, `postgres`, `mysql`, `oracle`.
- **Automatic schema introspection** + optional business descriptions via `--schema-json`.
- **Read-only guard:** blocks DDL/DML keywords (`INSERT`, `UPDATE`, `DELETE`, `DROP`, etc.) and enforces row limits (`--limit`).
- **Deterministic inference:** `temperature: 0.0`, `"enable_thinking": false`.

## Build

```bash
CGO_ENABLED=0 go build -o nl2sql-demo .
# Windows:
# CGO_ENABLED=0 go build -o nl2sql-demo.exe .
```

## 1. Start `llama-server` Separately

This CLI talks to any OpenAI-compatible `llama-server` endpoint (default: `http://127.0.0.1:8080/v1/chat/completions`). Start the server first with whichever GGUF model fits your hardware.

### Option A — `gemma-4-E2B-it-Q4_K_M.gguf` (Fastest on CPU)

```bash
./llama-server \
  -m ./models/gemma-4-E2B-it-Q4_K_M.gguf \
  --host 127.0.0.1 \
  --port 8080 \
  -t 8 \
  -c 4096 \
  --reasoning off
```

### Option B — `gemma-4-12B-it-Q4_K_M.gguf` (Balanced Accuracy & Speed)

```bash
./llama-server \
  -m ./models/gemma-4-12B-it-Q4_K_M.gguf \
  --host 127.0.0.1 \
  --port 8080 \
  -t 8 \
  -c 4096 \
  --reasoning off
```

### Option C — `gemma-4-31B-it-Q4_K_M.gguf` (Highest Accuracy, Slowest on CPU)

```bash
./llama-server \
  -m ./models/gemma-4-31B-it-Q4_K_M.gguf \
  --host 127.0.0.1 \
  --port 8080 \
  -t 8 \
  -c 4096
```

## 2. Create Demo SQLite Database

```bash
sqlite3 hr_demo.db < hr_sqlite.sql
```

## 3. Run the CLI

```bash
./nl2sql-demo \
  --driver sqlite \
  --db hr_demo.db \
  --schema-json schema_hints.json \
  -q "Show each country name, city, department name, manager full name, employee count, and average salary for departments with average salary above 8000"
```

### CLI Flags

| Flag | Default | Description |
| :--- | :--- | :--- |
| `--driver` | `sqlite` | Database driver: `sqlite`, `postgres`, `mysql`, `oracle` |
| `--host` | `127.0.0.1` | Database host |
| `--port` | `0` | Database port (`0` = default per driver) |
| `--db` | `hr_demo.db` | Database name, service name (Oracle), or SQLite file path |
| `--user` | *(empty)* | Database username |
| `--password` | *(empty)* | Database password |
| `--dsn` | *(empty)* | Full DSN override |
| `--schema-json` | *(empty)* | Optional JSON file with table and column descriptions |
| `--llm-url` | `http://127.0.0.1:8080/v1/chat/completions` | Local `llama-server` chat completions URL |
| `-q` | *(required)* | Natural language question |
| `--limit` | `50` | Maximum rows (`0` to disable) |
| `--print-prompt` | `false` | Print constructed prompt to stdout |
| `--dry-run` | `false` | Generate and validate SQL without executing |

## Benchmark: Gemma 4 `E2B` vs `12B` vs `31B` (8 CPU Threads, No GPU)

Test query (4-table join + self-join + aggregation + `HAVING`):
> *"Show each country name, city, department name, manager full name, employee count, and average salary for departments with average salary above 8000"*

| Model (`Q4_K_M`) | Server Mode | Wall Time | Prefill / Gen | Tokens Out | Manager Join | Result |
| :--- | :--- | :--- | :--- | :--- | :--- | :--- |
| **`gemma-4-E2B-it`** | default | `21.57s` | — | — | `e.manager_id` | Execution error (`no such column: T1.city`) |
| **`gemma-4-E2B-it`** | `--reasoning off` | **`18.55s`** | `118.0 t/s` / `15.77 t/s` | `210` | `e.manager_id` (direct) | Valid SQL *(fixed `\nLIMIT` handling)* |
| **`gemma-4-E2B-it`** *(re-run)* | `--reasoning off` | `19.89s` | — | — | `e.manager_id` (direct) | Valid SQL, **6 rows** (grouped by direct manager) |
| **`gemma-4-12B-it`** | default | `103.27s` | `19.19 t/s` / `3.04 t/s` | `215` | `d.manager_id` (dept) | Valid SQL, **4 rows** (extra `JOIN regions`) |
| **`gemma-4-12B-it`** | `--reasoning off` | **`88.62s`** | `21.55 t/s` / `3.33 t/s` | `199` | `d.manager_id` (dept) | Valid minimal SQL, **4 rows** |
| **`gemma-4-31B-it`** | default | `210.73s` | `7.14 t/s` / `1.40 t/s` | `172` | `d.manager_id` (dept) | Cleanest SQL (`GROUP BY d.department_id`), **4 rows** |

### Key Takeaways

- **`E2B --reasoning off`** is ~4.8× faster than `12B` and ~11.4× faster than `31B` on pure CPU, making it practical for lightweight local machines — though on ambiguous terms like *"manager full name"* it chooses the employee's direct manager (`e.manager_id`) instead of the department manager (`d.manager_id`).
- **`12B --reasoning off`** cuts `14.65s` off default `12B`, drops the redundant `JOIN regions`, and consistently returns the 4 department-level rows.
- **`31B`** produces the cleanest SQL (`GROUP BY d.department_id`), but at ~3.5 minutes per query on 8 CPU threads it requires a long client timeout (e.g., `420s`) and is better suited for GPU servers or batch runs.

## Example Output

```text
Driver: sqlite | Time: 1m28.626s
SQL:
SELECT
  c.country_name,
  l.city,
  d.department_name,
  m.first_name || ' ' || m.last_name AS manager_full_name,
  COUNT(e.employee_id) AS employee_count,
  AVG(e.salary) AS average_salary
FROM countries c
JOIN locations l ON c.country_id = l.country_id
JOIN departments d ON l.location_id = d.location_id
JOIN employees e ON d.department_id = e.department_id
JOIN employees m ON d.manager_id = m.employee_id
GROUP BY
  c.country_name,
  l.city,
  d.department_name,
  m.first_name,
  m.last_name
HAVING
  AVG(e.salary) > 8000 LIMIT 50

--- Result ---
country_name | city | department_name | manager_full_name | employee_count | average_salary
------------------------------------------------------------------------
United Kingdom of Great Britain and Northern Ireland | London | Sales | John Singh | 2 | 13750
United States of America | Seattle | Executive | Steven King | 3 | 19333.333333333332
United States of America | Seattle | Finance | Nancy Gruenberg | 2 | 10504
United States of America | Seattle | Purchasing | Den Li | 1 | 11000

Rows: 4
```
## Running with Docker Compose

A consolidated Docker Compose stack is available in `docker/` to run `llama-server` (`llama.cpp`), database profiles (`sqlite`, `postgres`, `mysql`, `oracle`), and `nl2sql-cli` without installing Go or database servers locally.

- Model download sources and GGUF notes: `docker/models/README.md`
- Full Docker runbook (Oracle HR init, hardware notes, profiles): `docker/README.md`

### Quick Start

1. Place a GGUF model into `docker/models/` (for example, `gemma-4-E2B-it-Q4_K_M.gguf` for fast CPU checks or `gemma-4-12B-it-Q4_K_M.gguf` for higher SQL accuracy).
2. Configure the stack:
   cd docker
   cp .env.example .env
   Set `MODEL_FILE`, `LLM_TIMEOUT_SEC` (default `420`), and `DB_DRIVER` to match the profile you run.
3. Start the demo in the foreground:
   DB_DRIVER=sqlite docker compose --profile sqlite up
   Replace `sqlite` with `postgres`, `mysql`, or `oracle` as needed. Press `Ctrl+C` to stop the attached stack.

### Cleanup (No Disk Leftovers)

Remove containers, volumes, and locally built project images for the profile you used:

```text
docker compose --profile sqlite down -v --rmi local
```

Downloaded `.gguf` files in `docker/models/` are not deleted automatically.

## License

MIT

## Credits & Third-Party Schemas

- The Oracle HR sample schema scripts (`hr_create.sql`, `hr_populate.sql`, `hr_code.sql`, `hr_install.sql`) are Copyright (c) 2023 Oracle and redistributed under the MIT License (original notices preserved in the `.sql` files).
