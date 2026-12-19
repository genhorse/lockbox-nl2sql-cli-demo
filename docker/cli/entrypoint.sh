#!/bin/sh

set -eu

driver="${DB_DRIVER:-sqlite}"
llm_url="${LLM_URL:-http://127.0.0.1:8080/v1/chat/completions}"
llm_model="${LLM_MODEL:-gemma-4-12b-it}"
llm_timeout_sec="${LLM_TIMEOUT_SEC:-420}"
llm_timeout="${llm_timeout_sec}s"
question="${QUESTION:-Show each country name, city, department name, manager full name, employee count, and average salary for departments with average salary above 8000}"
schema_json="${SCHEMA_JSON:-/app/schema_hints.json}"

case "$driver" in
  sqlite)
    db_path="${SQLITE_DB_PATH:-/data/hr_demo.db}"
    exec /usr/local/bin/nl2sql-demo \
      -driver sqlite \
      -db "$db_path" \
      -schema-json "$schema_json" \
      -llm-url "$llm_url" \
      -model "$llm_model" \
      -llm-timeout "$llm_timeout" \
      -q "$question"
    ;;
  postgres)
    exec /usr/local/bin/nl2sql-demo \
      -driver postgres \
      -host "${POSTGRES_HOST:-127.0.0.1}" \
      -port "${POSTGRES_PORT:-5432}" \
      -db "${POSTGRES_DB:-hr_demo}" \
      -user "${POSTGRES_USER:-hr}" \
      -password "${POSTGRES_PASSWORD:-change_me}" \
      -schema-json "$schema_json" \
      -llm-url "$llm_url" \
      -model "$llm_model" \
      -llm-timeout "$llm_timeout" \
      -q "$question"
    ;;
  mysql)
    exec /usr/local/bin/nl2sql-demo \
      -driver mysql \
      -host "${MYSQL_HOST:-127.0.0.1}" \
      -port "${MYSQL_PORT:-3306}" \
      -db "${MYSQL_DATABASE:-hr_demo}" \
      -user "${MYSQL_USER:-hr}" \
      -password "${MYSQL_PASSWORD:-change_me}" \
      -schema-json "$schema_json" \
      -llm-url "$llm_url" \
      -model "$llm_model" \
      -llm-timeout "$llm_timeout" \
      -q "$question"
    ;;
  oracle)
    exec /usr/local/bin/nl2sql-demo \
      -driver oracle \
      -host "${ORACLE_HOST:-127.0.0.1}" \
      -port "${ORACLE_PORT:-1521}" \
      -db "${ORACLE_SERVICE:-FREEPDB1}" \
      -user "${ORACLE_APP_USER:-hr}" \
      -password "${ORACLE_APP_USER_PASSWORD:-change_me}" \
      -schema-json "$schema_json" \
      -llm-url "$llm_url" \
      -model "$llm_model" \
      -llm-timeout "$llm_timeout" \
      -q "$question"
    ;;
  *)
    echo "Unsupported DB_DRIVER: $driver" >&2
    exit 1
    ;;
esac
