#!/usr/bin/env sh
# Run Oracle HR schema scripts idempotently inside FREEPDB1.
set -eu

ORACLE_SID_VAL="${ORACLE_SID:-FREE}"
PDB_NAME="${ORACLE_SERVICE:-FREEPDB1}"
APP_USER="${ORACLE_APP_USER:-hr}"
APP_PASS="${ORACLE_APP_USER_PASSWORD:-change_me}"
SCRIPT_DIR="/opt/oracle-hr"

if [ ! -d "$SCRIPT_DIR" ]; then
    SCRIPT_DIR="$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)"
fi

TABLE_COUNT="$(sqlplus -s / as sysdba <<EOF | tr -d '[:space:]'
WHENEVER SQLERROR EXIT FAILURE
SET HEADING OFF FEEDBACK OFF PAGESIZE 0 VERIFY OFF ECHO OFF
ALTER SESSION SET CONTAINER = ${PDB_NAME};
SELECT COUNT(*) FROM all_tables WHERE owner = UPPER('${APP_USER}') AND table_name = 'EMPLOYEES';
EXIT;
EOF
)"

if [ "${TABLE_COUNT:-0}" -gt 0 ]; then
    echo "Oracle HR schema already initialized for ${APP_USER} in ${PDB_NAME}, skipping."
    exit 0
fi

cd "$SCRIPT_DIR"

# Ensure APP_USER can create objects and has tablespace quota in FREEPDB1.
sqlplus -s / as sysdba <<EOF
WHENEVER SQLERROR EXIT FAILURE
ALTER SESSION SET CONTAINER = ${PDB_NAME};
ALTER USER ${APP_USER} IDENTIFIED BY "${APP_PASS}" QUOTA UNLIMITED ON USERS;
GRANT CREATE SESSION, CREATE TABLE, CREATE VIEW, CREATE SEQUENCE, CREATE PROCEDURE, CREATE TRIGGER TO ${APP_USER};
EXIT;
EOF

# Execute HR scripts in order; if hr_install.sql prompts or reconnects, run parts explicitly.
if [ -f "$SCRIPT_DIR/hr_create.sql" ] && [ -f "$SCRIPT_DIR/hr_populate.sql" ]; then
    sqlplus -s "${APP_USER}/${APP_PASS}@//127.0.0.1:1521/${PDB_NAME}" <<EOF
WHENEVER SQLERROR EXIT FAILURE
SET DEFINE OFF
@${SCRIPT_DIR}/hr_create.sql
@${SCRIPT_DIR}/hr_populate.sql
EOF
    if [ -f "$SCRIPT_DIR/hr_code.sql" ]; then
        sqlplus -s "${APP_USER}/${APP_PASS}@//127.0.0.1:1521/${PDB_NAME}" <<EOF
SET DEFINE OFF
@${SCRIPT_DIR}/hr_code.sql
EOF
    fi
elif [ -f "$SCRIPT_DIR/hr_install.sql" ]; then
    sqlplus -s / as sysdba <<EOF
ALTER SESSION SET CONTAINER = ${PDB_NAME};
@${SCRIPT_DIR}/hr_install.sql
EOF
fi

echo "Oracle HR schema initialization finished for ${APP_USER}."
