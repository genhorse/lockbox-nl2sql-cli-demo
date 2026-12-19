package main

import (
    "bytes"
    "database/sql"
    "encoding/json"
    "errors"
    "flag"
    "fmt"
    "io"
    "net/http"
    "net/url"
    "os"
    "regexp"
    "strconv"
    "strings"
    "time"

    _ "github.com/go-sql-driver/mysql"
    _ "github.com/lib/pq"
    _ "github.com/sijms/go-ora/v2"
    _ "modernc.org/sqlite"
)

const defaultLLMTimeout = 420 * time.Second

// TableHint holds optional table and column descriptions loaded from a JSON file.
type TableHint struct {
    Description string            `json:"description"`
    Columns     map[string]string `json:"columns"`
}

// SchemaHints represents optional business descriptions for tables and columns.
type SchemaHints struct {
    Tables map[string]TableHint `json:"tables"`
}

type cliOptions struct {
    Driver      string
    Host        string
    Port        int
    DBName      string
    User        string
    Password    string
    DSN         string
    SchemaJSON  string
    LLMURL      string
    Model       string
    LLMTimeout  time.Duration
    Question    string
    Limit       int
    PrintPrompt bool
    DryRunSQL   bool
}

type chatMessage struct {
    Role    string `json:"role"`
    Content string `json:"content"`
}

type chatCompletionRequest struct {
    Model              string                 `json:"model"`
    Messages           []chatMessage          `json:"messages"`
    Temperature        float64                `json:"temperature"`
    Stream             bool                   `json:"stream"`
    ChatTemplateKwargs map[string]interface{} `json:"chat_template_kwargs,omitempty"`
}

type chatCompletionResponse struct {
    Choices []struct {
	Message chatMessage `json:"message"`
    } `json:"choices"`
    Error *struct {
	Message string `json:"message"`
    } `json:"error,omitempty"`
}

var (
    forbiddenKeywords = regexp.MustCompile(`(?i)\b(INSERT|UPDATE|DELETE|DROP|ALTER|CREATE|REPLACE|TRUNCATE|GRANT|REVOKE|EXEC|EXECUTE|MERGE|CALL|PRAGMA|ATTACH|DETACH|VACUUM|BEGIN|COMMIT|ROLLBACK)\b`)
    codeFenceRegex    = regexp.MustCompile("(?s)\x60{3}(?:sql)?\\s*(.*?)\\s*\x60{3}")
    thoughtRegex      = regexp.MustCompile(`(?s)<\|?thought\|?>.*?</?\|?thought\|?>`)
)

var limitKeywordRegex = regexp.MustCompile(`(?i)\bLIMIT\s+\d+\b`)

// Resolve LLM timeout from LLM_TIMEOUT_SEC (seconds or Go duration) with a safe fallback.
func resolveLLMTimeout() time.Duration {
    raw := strings.TrimSpace(os.Getenv("LLM_TIMEOUT_SEC"))
    if raw == "" {
        return defaultLLMTimeout
    }
    if secs, err := strconv.Atoi(raw); err == nil && secs > 0 {
        return time.Duration(secs) * time.Second
    }
    if dur, err := time.ParseDuration(raw); err == nil && dur > 0 {
        return dur
    }
    return defaultLLMTimeout
}

func resolveDefaultPort(driver string, port int) int {
    if port > 0 {
	return port
    }
    switch strings.ToLower(driver) {
    case "oracle":
	return 1521
    case "postgres", "postgresql":
	return 5432
    case "mysql":
	return 3306
    default:
	return 0
    }
}

func normalizeDriver(driver string) (string, error) {
    d := strings.ToLower(strings.TrimSpace(driver))
    switch d {
    case "", "sqlite", "sqlite3":
	return "sqlite", nil
    case "postgres", "postgresql", "pq":
	return "postgres", nil
    case "mysql":
	return "mysql", nil
    case "oracle":
	return "oracle", nil
    default:
	return "", fmt.Errorf("unsupported database driver: %s", driver)
    }
}

func buildDSN(opts cliOptions) (string, string, error) {
    driver, err := normalizeDriver(opts.Driver)
    if err != nil {
	return "", "", err
    }

    if strings.TrimSpace(opts.DSN) != "" {
	return driver, strings.TrimSpace(opts.DSN), nil
    }

    host := strings.TrimSpace(opts.Host)
    if host == "" {
	host = "127.0.0.1"
    }
    port := resolveDefaultPort(driver, opts.Port)

    switch driver {
    case "sqlite":
	dbFile := strings.TrimSpace(opts.DBName)
	if dbFile == "" {
	    dbFile = "hr_demo.db"
	}
	return "sqlite", dbFile, nil
    case "postgres":
	if strings.TrimSpace(opts.DBName) == "" {
	    return "", "", errors.New("--db is required for postgres")
	}
	return "postgres", fmt.Sprintf("host=%s port=%d user=%s password=%s dbname=%s sslmode=disable",
	    host, port, opts.User, opts.Password, opts.DBName), nil
    case "mysql":
	if strings.TrimSpace(opts.DBName) == "" {
	    return "", "", errors.New("--db is required for mysql")
	}
	return "mysql", fmt.Sprintf("%s:%s@tcp(%s:%d)/%s",
	    opts.User, opts.Password, host, port, opts.DBName), nil
    case "oracle":
	if strings.TrimSpace(opts.DBName) == "" {
	    return "", "", errors.New("--db (service name or SID) is required for oracle")
	}
	auth := url.UserPassword(opts.User, opts.Password).String()
	return "oracle", fmt.Sprintf("oracle://%s@%s:%d/%s", auth, host, port, opts.DBName), nil
    default:
	return "", "", fmt.Errorf("unsupported driver: %s", driver)
    }
}

func loadSchemaHints(path string) (*SchemaHints, error) {
    if strings.TrimSpace(path) == "" {
	return nil, nil
    }
    data, err := os.ReadFile(path)
    if err != nil {
	return nil, fmt.Errorf("read schema json %s: %w", path, err)
    }
    var hints SchemaHints
    if err := json.Unmarshal(data, &hints); err != nil {
	return nil, fmt.Errorf("parse schema json %s: %w", path, err)
    }
    return &hints, nil
}

func inspectDatabaseSchema(db *sql.DB, driver string) (map[string][]string, error) {
    schemaMap := make(map[string][]string)

    switch driver {
    case "sqlite":
	rows, err := db.Query(`SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%' ORDER BY name`)
	if err != nil {
	    return nil, fmt.Errorf("list sqlite tables: %w", err)
	}
	defer rows.Close()

	var tables []string
	for rows.Next() {
	    var name string
	    if err := rows.Scan(&name); err == nil {
		tables = append(tables, name)
	    }
	}

	for _, tbl := range tables {
	    safeTbl := strings.ReplaceAll(tbl, "'", "''")
	    colRows, err := db.Query(fmt.Sprintf("PRAGMA table_info('%s')", safeTbl))
	    if err != nil {
		return nil, fmt.Errorf("inspect sqlite table %s: %w", tbl, err)
	    }
	    var cols []string
	    for colRows.Next() {
		var cid int
		var colName, colType string
		var notNull, pk int
		var dfltVal interface{}
		if err := colRows.Scan(&cid, &colName, &colType, &notNull, &dfltVal, &pk); err == nil {
		    pkMark := ""
		    if pk == 1 {
			pkMark = " PRIMARY KEY"
		    }
		    cols = append(cols, fmt.Sprintf("%s %s%s", colName, colType, pkMark))
		}
	    }
	    _ = colRows.Close()
	    schemaMap[tbl] = cols
	}

    case "postgres":
	rows, err := db.Query(`
	    SELECT table_name, column_name, data_type
	    FROM information_schema.columns
	    WHERE table_schema = 'public'
	    ORDER BY table_name, ordinal_position
	`)
	if err != nil {
	    return nil, fmt.Errorf("inspect postgres schema: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
	    var tbl, col, dtype string
	    if err := rows.Scan(&tbl, &col, &dtype); err == nil {
		schemaMap[tbl] = append(schemaMap[tbl], fmt.Sprintf("%s %s", col, dtype))
	    }
	}

    case "mysql":
	rows, err := db.Query(`
	    SELECT table_name, column_name, column_type
	    FROM information_schema.columns
	    WHERE table_schema = DATABASE()
	    ORDER BY table_name, ordinal_position
	`)
	if err != nil {
	    return nil, fmt.Errorf("inspect mysql schema: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
	    var tbl, col, ctype string
	    if err := rows.Scan(&tbl, &col, &ctype); err == nil {
		schemaMap[tbl] = append(schemaMap[tbl], fmt.Sprintf("%s %s", col, ctype))
	    }
	}

    case "oracle":
	rows, err := db.Query(`
	    SELECT table_name, column_name, data_type
	    FROM user_tab_cols
	    ORDER BY table_name, column_id
	`)
	if err != nil {
	    return nil, fmt.Errorf("inspect oracle schema: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
	    var tbl, col, dtype string
	    if err := rows.Scan(&tbl, &col, &dtype); err == nil {
		schemaMap[tbl] = append(schemaMap[tbl], fmt.Sprintf("%s %s", col, dtype))
	    }
	}
    }

    return schemaMap, nil
}

func findTableHint(hints *SchemaHints, tableName string) (TableHint, bool) {
    if hints == nil || hints.Tables == nil {
	return TableHint{}, false
    }
    if h, ok := hints.Tables[tableName]; ok {
	return h, true
    }
    for k, v := range hints.Tables {
	if strings.EqualFold(k, tableName) {
	    return v, true
	}
    }
    return TableHint{}, false
}

func findColumnHint(colMap map[string]string, colName string) (string, bool) {
    if colMap == nil {
	return "", false
    }
    if d, ok := colMap[colName]; ok && d != "" {
	return d, true
    }
    for k, v := range colMap {
	if strings.EqualFold(k, colName) && v != "" {
	    return v, true
	}
    }
    return "", false
}

func buildPrompt(driver string, schemaMap map[string][]string, hints *SchemaHints, question string) string {
    var sb strings.Builder
    sb.WriteString(fmt.Sprintf("You are a SQL engineer generating a single read-only SELECT query for %s.\n", strings.ToUpper(driver)))
    sb.WriteString("Return ONLY raw SQL with no markdown code fences and no commentary.\n")

    switch driver {
    case "oracle":
	sb.WriteString("Oracle rules: do NOT use 'AS' for table aliases; use FETCH FIRST N ROWS ONLY instead of LIMIT.\n")
    case "postgres":
	sb.WriteString("PostgreSQL rules: use standard SQL and LIMIT N when limiting rows.\n")
    case "mysql":
	sb.WriteString("MySQL rules: use standard SQL and LIMIT N when limiting rows.\n")
    case "sqlite":
	sb.WriteString("SQLite rules: use standard SQLite SQL and LIMIT N when limiting rows.\n")
    }

    sb.WriteString("\nDatabase Schema & Field Descriptions:\n")
    for tbl, cols := range schemaMap {
	tHint, hasTHint := findTableHint(hints, tbl)
	if hasTHint && tHint.Description != "" {
	    sb.WriteString(fmt.Sprintf("Table %s -- %s\n", tbl, tHint.Description))
	} else {
	    sb.WriteString(fmt.Sprintf("Table %s\n", tbl))
	}

	for _, colDef := range cols {
	    colName := strings.Fields(colDef)[0]
	    if cDesc, hasCHint := findColumnHint(tHint.Columns, colName); hasCHint {
		sb.WriteString(fmt.Sprintf("  - %s -- %s\n", colDef, cDesc))
	    } else {
		sb.WriteString(fmt.Sprintf("  - %s\n", colDef))
	    }
	}
    }

    sb.WriteString("\nQuestion:\n")
    sb.WriteString(question)
    return sb.String()
}

func cleanAndValidateSQL(raw string) (string, error) {
    s := thoughtRegex.ReplaceAllString(raw, "")
    if m := codeFenceRegex.FindStringSubmatch(s); len(m) > 1 {
	s = m[1]
    }
    s = strings.ReplaceAll(s, "\x60", "")
    s = strings.TrimSpace(s)
    if strings.HasPrefix(strings.ToUpper(s), "SQL:") {
	s = strings.TrimSpace(s[4:])
    }
    s = strings.TrimRight(s, "; \t\r\n")

    if s == "" {
	return "", errors.New("empty SQL generated")
    }
    if strings.Contains(s, ";") {
	return "", errors.New("multiple SQL statements are forbidden")
    }
    upper := strings.ToUpper(s)
    if !strings.HasPrefix(upper, "SELECT") && !strings.HasPrefix(upper, "WITH") {
	return "", fmt.Errorf("only SELECT or WITH queries are allowed, got: %s", s)
    }
    if forbiddenKeywords.MatchString(upper) {
	return "", fmt.Errorf("forbidden SQL keyword detected in query: %s", s)
    }
    return s, nil
}

func applyLimit(query, driver string, maxRows int) string {
    if maxRows <= 0 {
	return query
    }
    upper := strings.ToUpper(query)
    if driver == "oracle" {
	if strings.Contains(upper, "FETCH FIRST") || strings.Contains(upper, "ROWNUM") {
	    return query
	}
	return fmt.Sprintf("SELECT * FROM (%s) FETCH FIRST %d ROWS ONLY", query, maxRows)
    }
    if strings.Contains(upper, " LIMIT ") || strings.HasSuffix(upper, " LIMIT "+fmt.Sprint(maxRows)) {
	return query
    }
    if limitKeywordRegex.MatchString(query) {
	return query
    }
    return fmt.Sprintf("%s LIMIT %d", query, maxRows)
}

func generateSQL(llmURL, model, prompt string, timeout time.Duration) (string, error) {
    if timeout <= 0 {
        timeout = defaultLLMTimeout
    }

    reqPayload := chatCompletionRequest{
        Model: model,
        Messages: []chatMessage{
            {Role: "user", Content: prompt},
        },
        Temperature: 0.0,
        Stream:      false,
        ChatTemplateKwargs: map[string]interface{}{
            "enable_thinking": false,
        },
    }

    body, err := json.Marshal(reqPayload)
    if err != nil {
	return "", fmt.Errorf("marshal request: %w", err)
    }

    // Apply the configured timeout so slow CPU runs on larger models do not fail early.
    client := &http.Client{Timeout: timeout}
    resp, err := client.Post(llmURL, "application/json", bytes.NewReader(body))
    if err != nil {
	return "", fmt.Errorf("http post to llm: %w", err)
    }
    defer resp.Body.Close()

    respBytes, err := io.ReadAll(resp.Body)
    if err != nil {
	return "", fmt.Errorf("read llm response: %w", err)
    }
    if resp.StatusCode < 200 || resp.StatusCode >= 300 {
	return "", fmt.Errorf("llm status %d: %s", resp.StatusCode, strings.TrimSpace(string(respBytes)))
    }

    var parsed chatCompletionResponse
    if err := json.Unmarshal(respBytes, &parsed); err != nil {
	return "", fmt.Errorf("decode llm response: %w", err)
    }
    if parsed.Error != nil && parsed.Error.Message != "" {
	return "", fmt.Errorf("llm error: %s", parsed.Error.Message)
    }
    if len(parsed.Choices) == 0 {
	return "", errors.New("no choices returned from llm")
    }

    return cleanAndValidateSQL(parsed.Choices[0].Message.Content)
}

func runQueryAndPrint(db *sql.DB, query string) error {
    rows, err := db.Query(query)
    if err != nil {
	return fmt.Errorf("execute query: %w", err)
    }
    defer rows.Close()

    cols, err := rows.Columns()
    if err != nil {
	return fmt.Errorf("read columns: %w", err)
    }

    fmt.Println("\n--- Result ---")
    fmt.Println(strings.Join(cols, " | "))
    fmt.Println(strings.Repeat("-", 72))

    count := 0
    for rows.Next() {
	rawVals := make([]sql.RawBytes, len(cols))
	ptrs := make([]interface{}, len(cols))
	for i := range rawVals {
	    ptrs[i] = &rawVals[i]
	}
	if err := rows.Scan(ptrs...); err != nil {
	    return fmt.Errorf("scan row: %w", err)
	}
	line := make([]string, len(cols))
	for i, v := range rawVals {
	    if v == nil {
		line[i] = "NULL"
	    } else {
		line[i] = string(v)
	    }
	}
	fmt.Println(strings.Join(line, " | "))
	count++
    }
    if err := rows.Err(); err != nil {
	return fmt.Errorf("rows error: %w", err)
    }

    fmt.Printf("\nRows: %d\n", count)
    return nil
}

func main() {
    var opts cliOptions
    flag.StringVar(&opts.Driver, "driver", "sqlite", "Database driver: sqlite, postgres, mysql, oracle")
    flag.StringVar(&opts.Host, "host", "127.0.0.1", "Database host")
    flag.IntVar(&opts.Port, "port", 0, "Database port (0 = default per driver)")
    flag.StringVar(&opts.DBName, "db", "hr_demo.db", "Database name / service / SQLite file path")
    flag.StringVar(&opts.User, "user", "", "Database username")
    flag.StringVar(&opts.Password, "password", "", "Database password")
    flag.StringVar(&opts.DSN, "dsn", "", "Optional full connection DSN override")
    flag.StringVar(&opts.SchemaJSON, "schema-json", "", "Optional JSON file with table and field descriptions")
    flag.StringVar(&opts.LLMURL, "llm-url", "http://127.0.0.1:8080/v1/chat/completions", "Local llama-server chat completions URL")
    flag.StringVar(&opts.Model, "model", "gemma-4-12b-it", "Model name on llama-server")
    flag.DurationVar(&opts.LLMTimeout, "llm-timeout", resolveLLMTimeout(), "HTTP timeout for LLM requests (e.g. 420s, 10m)")
    flag.StringVar(&opts.Question, "q", "", "Natural language question")
    flag.IntVar(&opts.Limit, "limit", 50, "Row limit (0 to disable)")
    flag.BoolVar(&opts.PrintPrompt, "print-prompt", false, "Print constructed prompt to stdout")
    flag.BoolVar(&opts.DryRunSQL, "dry-run", false, "Generate and validate SQL without executing against DB")
    flag.Parse()

    if strings.TrimSpace(opts.Question) == "" {
	fmt.Fprintln(os.Stderr, "Usage: nl2sql-demo --driver sqlite --db hr_demo.db --schema-json schema_hints.json -q \"Show employees with department name\"")
	os.Exit(1)
    }

    driver, dsn, err := buildDSN(opts)
    if err != nil {
	fmt.Fprintf(os.Stderr, "Connection error: %v\n", err)
	os.Exit(1)
    }

    hints, err := loadSchemaHints(opts.SchemaJSON)
    if err != nil {
	fmt.Fprintf(os.Stderr, "Schema JSON error: %v\n", err)
	os.Exit(1)
    }

    db, err := sql.Open(driver, dsn)
    if err != nil {
	fmt.Fprintf(os.Stderr, "Open DB error: %v\n", err)
	os.Exit(1)
    }
    defer db.Close()

    if err := db.Ping(); err != nil {
	fmt.Fprintf(os.Stderr, "Ping DB error: %v\n", err)
	os.Exit(1)
    }

    schemaMap, err := inspectDatabaseSchema(db, driver)
    if err != nil {
	fmt.Fprintf(os.Stderr, "Schema inspection error: %v\n", err)
	os.Exit(1)
    }

    prompt := buildPrompt(driver, schemaMap, hints, opts.Question)
    if opts.PrintPrompt {
	fmt.Println("=== PROMPT ===")
	fmt.Println(prompt)
	fmt.Println("==============")
    }

    start := time.Now()
    sqlQuery, err := generateSQL(opts.LLMURL, opts.Model, prompt, opts.LLMTimeout)
    elapsed := time.Since(start)
    if err != nil {
	fmt.Fprintf(os.Stderr, "NL-to-SQL error: %v\n", err)
	os.Exit(1)
    }

    sqlQuery = applyLimit(sqlQuery, driver, opts.Limit)

    fmt.Printf("Driver: %s | Model: %s | Time: %s\n", driver, opts.Model, elapsed.Round(time.Millisecond))
    fmt.Printf("SQL:\n%s\n", sqlQuery)

    if opts.DryRunSQL {
	return
    }

    if err := runQueryAndPrint(db, sqlQuery); err != nil {
	fmt.Fprintf(os.Stderr, "Execution error: %v\n", err)
	os.Exit(1)
    }
}