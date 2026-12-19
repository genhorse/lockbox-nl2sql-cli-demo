# LockBox NL2SQL CLI Demo — Docker Stack

Consolidated Docker Compose stack for running `llama-server` (`llama.cpp`), database
profiles, and `nl2sql-cli` from the `docker/` directory.

Model sources and GGUF notes are documented in `models/README.md`.

## 1. Prerequisites and Configuration

1. Download a GGUF model into `docker/models/` (or set `MODELS_DIR` in `.env`).
2. Copy the example environment file:
   cp .env.example .env
3. Adjust key settings in `.env`:
   - `MODEL_FILE` — `gemma-4-E2B-it-Q4_K_M.gguf` for fast weak-CPU checks, or `gemma-4-12B-it-Q4_K_M.gguf` for higher SQL accuracy.
   - `LLM_TIMEOUT_SEC` — HTTP timeout in seconds (default `420`).
   - `DB_DRIVER` — must match the database profile you run (`sqlite`, `postgres`, `mysql`, or `oracle`).

## 2. Run the Demo

Run in the foreground so you see `llama-server`, DB init, and `nl2sql-cli` logs in one console:

- SQLite:
  DB_DRIVER=sqlite docker compose --profile sqlite up

- PostgreSQL:
  DB_DRIVER=postgres docker compose --profile postgres up

- MySQL:
  DB_DRIVER=mysql docker compose --profile mysql up

- Oracle:
  DB_DRIVER=oracle docker compose --profile oracle up

Note: `Ctrl+C` stops the attached stack. If `nl2sql-cli` falls back to SQLite, check `DB_DRIVER` in `.env` or pass it explicitly on the command line.

## 3. Oracle HR Initialization

On a fresh Oracle volume, `oracle/init_hr.sh` is mounted into the startup hook path to seed the `HR` schema idempotently. If you already had an `oracle` container before adding the hook, recreate it with its volume before re-testing.

## 4. Hardware & Model Notes

- `gemma-4-E2B-it-Q4_K_M.gguf`: faster CPU startup and smoke tests on weak Linux/WSL2 machines.
- `gemma-4-12B-it-Q4_K_M.gguf`: stronger multi-table joins and aliases, but noticeably slower on CPU (increase `LLM_TIMEOUT_SEC` if needed).

## 5. Clean Teardown (No Disk Leftovers)

Remove containers, named volumes, and locally built project images for the active profile:

docker compose --profile sqlite down -v --rmi local

Repeat with the profile you used (`postgres`, `mysql`, `oracle`) if any profile-scoped container remains. Downloaded `.gguf` files in `docker/models/` are not removed automatically.
