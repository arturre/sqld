package database

import (
	"database/sql"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	
	_ "github.com/mattn/go-sqlite3"
	"github.com/arturre/sqld/internal/auth"
	"github.com/arturre/sqld/internal/metrics"
)

type Manager struct {
	rootPath string
	configDB *sql.DB
}

func NewManager(rootPath string) (*Manager, error) {
	// Clean and validate rootPath to prevent path traversal
	rootPath = filepath.Clean(rootPath)
	if strings.Contains(rootPath, "..") {
		return nil, fmt.Errorf("root path contains path traversal characters")
	}
	
	if err := os.MkdirAll(rootPath, 0700); err != nil {
		return nil, fmt.Errorf("failed to create root path: %w", err)
	}
	
	configPath := filepath.Join(rootPath, "sqld_config.db")
	// Ensure config path is within rootPath
	if !strings.HasPrefix(filepath.Clean(configPath), filepath.Clean(rootPath)) {
		return nil, fmt.Errorf("config database path outside root directory")
	}
	
	configDB, err := sql.Open("sqlite3", configPath)
	if err != nil {
		return nil, fmt.Errorf("failed to open config database: %w", err)
	}
	
	m := &Manager{
		rootPath: rootPath,
		configDB: configDB,
	}
	
	if err := m.initTables(); err != nil {
		configDB.Close()
		return nil, err
	}
	return m, nil
}

func (m *Manager) initTables() error {
	if _, err := m.configDB.Exec(`CREATE TABLE IF NOT EXISTS databases (
		id INTEGER PRIMARY KEY,
		name TEXT UNIQUE NOT NULL,
		frozen INTEGER DEFAULT 0
	)`); err != nil {
		return fmt.Errorf("failed to create databases table: %w", err)
	}
	
	if _, err := m.configDB.Exec(`CREATE TABLE IF NOT EXISTS users (
		id INTEGER PRIMARY KEY,
		username TEXT UNIQUE NOT NULL,
		password TEXT NOT NULL,
		role TEXT NOT NULL,
		database_name TEXT NOT NULL
	)`); err != nil {
		return fmt.Errorf("failed to create users table: %w", err)
	}
	return nil
}

func (m *Manager) CreateDatabase(name, username, password string) error {
	if err := validateDatabaseName(name); err != nil {
		return err
	}
	dbPath := filepath.Join(m.rootPath, name+".db")
	db, err := sql.Open("sqlite3", dbPath)
	if err != nil {
		return fmt.Errorf("failed to create database: %w", err)
	}
	db.Close()
	
	// Create database entry
	_, err = m.configDB.Exec("INSERT INTO databases (name, frozen) VALUES (?, 0)", name)
	if err != nil {
		return fmt.Errorf("failed to register database: %w", err)
	}
	
	// Create dbadmin user
	return m.CreateUser(username, password, "dbadmin", name)
}

func (m *Manager) DeleteDatabase(name string) error {
	if err := validateDatabaseName(name); err != nil {
		return err
	}
	dbPath := filepath.Join(m.rootPath, name+".db")
	if err := os.Remove(dbPath); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("failed to delete database file: %w", err)
	}
	
	_, err := m.configDB.Exec("DELETE FROM databases WHERE name = ?", name)
	if err != nil {
		return fmt.Errorf("failed to unregister database: %w", err)
	}
	return nil
}

func (m *Manager) ListDatabases() ([]string, error) {
	rows, err := m.configDB.Query("SELECT name FROM databases")
	if err != nil {
		return nil, fmt.Errorf("failed to query databases: %w", err)
	}
	defer rows.Close()
	
	var databases []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, fmt.Errorf("failed to scan database name: %w", err)
		}
		databases = append(databases, name)
	}
	return databases, nil
}

func (m *Manager) CreateUser(username, password, role, database string) error {
	hashedPassword, err := auth.HashPassword(password)
	if err != nil {
		return fmt.Errorf("failed to hash password: %w", err)
	}
	
	_, err = m.configDB.Exec("INSERT INTO users (username, password, role, database_name) VALUES (?, ?, ?, ?)",
		username, hashedPassword, role, database)
	
	if err != nil {
		return fmt.Errorf("failed to create user: %w", err)
	}
	
	metrics.UserOperations.WithLabelValues(database, "create").Inc()
	metrics.UserOperationsOverall.WithLabelValues("create").Inc()
	return nil
}

func (m *Manager) UpdateUser(username, password, role, database string) error {
	hashedPassword, err := auth.HashPassword(password)
	if err != nil {
		return fmt.Errorf("failed to hash password: %w", err)
	}
	
	_, err = m.configDB.Exec("UPDATE users SET password = ?, role = ?, database_name = ? WHERE username = ?",
		hashedPassword, role, database, username)
	
	if err != nil {
		return fmt.Errorf("failed to update user: %w", err)
	}
	
	metrics.UserOperations.WithLabelValues(database, "update").Inc()
	metrics.UserOperationsOverall.WithLabelValues("update").Inc()
	return nil
}

func (m *Manager) DeleteUser(username string) error {
	// Get user's database before deletion for metrics
	var database string
	_ = m.configDB.QueryRow("SELECT database_name FROM users WHERE username = ?", username).Scan(&database)
	
	_, err := m.configDB.Exec("DELETE FROM users WHERE username = ?", username)
	if err != nil {
		return fmt.Errorf("failed to delete user: %w", err)
	}
	
	if database != "" {
		metrics.UserOperations.WithLabelValues(database, "delete").Inc()
		metrics.UserOperationsOverall.WithLabelValues("delete").Inc()
	}
	return nil
}

func (m *Manager) ListUsers() ([]*auth.User, error) {
	rows, err := m.configDB.Query("SELECT username, password, role, database_name FROM users")
	if err != nil {
		return nil, fmt.Errorf("failed to query users: %w", err)
	}
	defer rows.Close()
	
	var users []*auth.User
	for rows.Next() {
		var user auth.User
		if err := rows.Scan(&user.Username, &user.Password, &user.Role, &user.Database); err != nil {
			return nil, fmt.Errorf("failed to scan user: %w", err)
		}
		users = append(users, &user)
	}
	return users, nil
}

func (m *Manager) AuthenticateUser(username, password string) (*auth.User, bool) {
	var user auth.User
	err := m.configDB.QueryRow("SELECT username, password, role, database_name FROM users WHERE username = ?",
		username).Scan(&user.Username, &user.Password, &user.Role, &user.Database)
	
	if err != nil {
		return nil, false
	}
	
	if auth.CheckPassword(password, user.Password) {
		return &user, true
	}
	return nil, false
}

func (m *Manager) GetUser(username string) (*auth.User, error) {
	var user auth.User
	err := m.configDB.QueryRow("SELECT username, password, role, database_name FROM users WHERE username = ?",
		username).Scan(&user.Username, &user.Password, &user.Role, &user.Database)
	
	if err != nil {
		return nil, fmt.Errorf("failed to get user: %w", err)
	}
	
	return &user, nil
}

func (m *Manager) FreezeDatabase(name string) error {
	if err := validateDatabaseName(name); err != nil {
		return err
	}
	_, err := m.configDB.Exec("UPDATE databases SET frozen = 1 WHERE name = ?", name)
	if err != nil {
		return fmt.Errorf("failed to freeze database: %w", err)
	}
	return nil
}

func (m *Manager) UnfreezeDatabase(name string) error {
	if err := validateDatabaseName(name); err != nil {
		return err
	}
	_, err := m.configDB.Exec("UPDATE databases SET frozen = 0 WHERE name = ?", name)
	if err != nil {
		return fmt.Errorf("failed to unfreeze database: %w", err)
	}
	return nil
}

func (m *Manager) IsDatabaseFrozen(name string) (bool, error) {
	if err := validateDatabaseName(name); err != nil {
		return false, err
	}
	var frozen int
	err := m.configDB.QueryRow("SELECT frozen FROM databases WHERE name = ?", name).Scan(&frozen)
	if err != nil {
		return false, fmt.Errorf("failed to check database frozen status: %w", err)
	}
	return frozen == 1, nil
}

func (m *Manager) DumpDatabase(name, outputPath string) error {
	if err := validateDatabaseName(name); err != nil {
		return err
	}
	if err := validateFilePath(outputPath); err != nil {
		return err
	}
	dbPath := filepath.Clean(filepath.Join(m.rootPath, name+".db"))
	// Ensure dbPath is within rootPath
	if !strings.HasPrefix(dbPath, filepath.Clean(m.rootPath)) {
		return fmt.Errorf("database path outside root directory")
	}
	input, err := os.Open(dbPath)
	if err != nil {
		return fmt.Errorf("failed to open database file: %w", err)
	}
	defer input.Close()
	
	cleanOutputPath := filepath.Clean(outputPath)
	output, err := os.OpenFile(cleanOutputPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
	if err != nil {
		return fmt.Errorf("failed to create output file: %w", err)
	}
	defer output.Close()
	
	_, err = io.Copy(output, input)
	if err != nil {
		return fmt.Errorf("failed to copy database: %w", err)
	}
	return nil
}

func (m *Manager) ValidateSQLiteFile(filePath string) error {
	db, err := sql.Open("sqlite3", filePath)
	if err != nil {
		return fmt.Errorf("failed to open SQLite file: %w", err)
	}
	defer db.Close()
	
	// Try to query sqlite_master to verify it's a valid SQLite database
	rows, err := db.Query("SELECT name FROM sqlite_master LIMIT 1")
	if err != nil {
		return fmt.Errorf("invalid SQLite file: %w", err)
	}
	rows.Close()
	return nil
}

func (m *Manager) RestoreDatabase(name, sourcePath string) error {
	if err := validateDatabaseName(name); err != nil {
		return err
	}
	if err := validateFilePath(sourcePath); err != nil {
		return err
	}
	// Validate source file is a valid SQLite database
	cleanSource := filepath.Clean(sourcePath)
	if err := m.ValidateSQLiteFile(cleanSource); err != nil {
		return fmt.Errorf("invalid SQLite file: %v", err)
	}
	
	dbPath := filepath.Clean(filepath.Join(m.rootPath, name+".db"))
	// Ensure dbPath is within rootPath
	if !strings.HasPrefix(dbPath, filepath.Clean(m.rootPath)) {
		return fmt.Errorf("database path outside root directory")
	}
	
	// Freeze database during restore
	if err := m.FreezeDatabase(name); err != nil {
		return fmt.Errorf("failed to freeze database: %w", err)
	}
	defer func() {
		if unfreezeErr := m.UnfreezeDatabase(name); unfreezeErr != nil {
			// Log the error but don't override the main error
		}
	}()
	
	// Copy source file to database location
	source, err := os.Open(cleanSource)
	if err != nil {
		return fmt.Errorf("failed to open source file: %w", err)
	}
	defer source.Close()
	
	dest, err := os.OpenFile(dbPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
	if err != nil {
		return fmt.Errorf("failed to create destination file: %w", err)
	}
	defer dest.Close()
	
	_, err = io.Copy(dest, source)
	if err != nil {
		return fmt.Errorf("failed to restore database: %w", err)
	}
	return nil
}

type DatabaseStats struct {
	Name       string `json:"name"`
	SizeBytes  int64  `json:"size_bytes"`
	TableCount int    `json:"table_count"`
	UserCount  int    `json:"user_count"`
}

func validateDatabaseName(name string) error {
	if name == "" {
		return fmt.Errorf("database name cannot be empty")
	}
	if len(name) > 255 {
		return fmt.Errorf("database name too long")
	}
	matched, _ := regexp.MatchString(`^[a-zA-Z0-9_-]+$`, name)
	if !matched {
		return fmt.Errorf("database name contains invalid characters")
	}
	if strings.Contains(name, "..") || strings.Contains(name, "/") || strings.Contains(name, "\\") {
		return fmt.Errorf("database name contains path traversal characters")
	}
	return nil
}

func validateFilePath(path string) error {
	if path == "" {
		return fmt.Errorf("file path cannot be empty")
	}
	cleanPath := filepath.Clean(path)
	if strings.Contains(cleanPath, "..") {
		return fmt.Errorf("path contains traversal characters")
	}
	if !filepath.IsAbs(cleanPath) && strings.HasPrefix(cleanPath, "/") {
		return fmt.Errorf("relative paths outside working directory not allowed")
	}
	return nil
}

func (m *Manager) GetDatabaseStats(name string) (*DatabaseStats, error) {
	if err := validateDatabaseName(name); err != nil {
		return nil, err
	}
	dbPath := filepath.Clean(filepath.Join(m.rootPath, name+".db"))
	// Ensure dbPath is within rootPath
	if !strings.HasPrefix(dbPath, filepath.Clean(m.rootPath)) {
		return nil, fmt.Errorf("database path outside root directory")
	}
	
	// Get file size
	fileInfo, err := os.Stat(dbPath)
	if err != nil {
		return nil, fmt.Errorf("failed to get database file info: %w", err)
	}
	
	// Open database to count tables
	db, err := sql.Open("sqlite3", dbPath)
	if err != nil {
		return nil, fmt.Errorf("failed to open database: %w", err)
	}
	defer db.Close()
	
	// Count tables
	var tableCount int
	err = db.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type='table'").Scan(&tableCount)
	if err != nil {
		return nil, fmt.Errorf("failed to count tables: %w", err)
	}
	
	// Count users for this database
	var userCount int
	err = m.configDB.QueryRow("SELECT COUNT(*) FROM users WHERE database_name = ?", name).Scan(&userCount)
	if err != nil {
		return nil, fmt.Errorf("failed to count users: %w", err)
	}
	
	return &DatabaseStats{
		Name:       name,
		SizeBytes:  fileInfo.Size(),
		TableCount: tableCount,
		UserCount:  userCount,
	}, nil
}

func (m *Manager) UpdateMetrics() {
	// Update database metrics
	databases, err := m.ListDatabases()
	if err != nil {
		return
	}
	for _, dbName := range databases {
		if stats, err := m.GetDatabaseStats(dbName); err == nil {
			metrics.DatabaseSizeBytes.WithLabelValues(dbName).Set(float64(stats.SizeBytes))
			metrics.DatabaseUsers.WithLabelValues(dbName).Set(float64(stats.UserCount))
		}
	}
	
	// Update total users
	users, err := m.ListUsers()
	if err != nil {
		return
	}
	metrics.UsersTotal.Set(float64(len(users)))
}

func (m *Manager) ExecuteQuery(dbName, query string) ([]map[string]interface{}, error) {
	if err := validateDatabaseName(dbName); err != nil {
		return nil, err
	}
	if query == "" {
		return nil, fmt.Errorf("query cannot be empty")
	}
	query = strings.TrimSpace(query)
	
	// Only allow SELECT statements for queries
	if !strings.HasPrefix(strings.ToUpper(query), "SELECT") {
		return nil, fmt.Errorf("only SELECT statements are allowed in queries")
	}
	
	// Additional validation to prevent SQL injection
	if err := validateSQLQuery(query); err != nil {
		return nil, err
	}
	
	dbPath := filepath.Clean(filepath.Join(m.rootPath, dbName+".db"))
	// Ensure dbPath is within rootPath
	if !strings.HasPrefix(dbPath, filepath.Clean(m.rootPath)) {
		return nil, fmt.Errorf("database path outside root directory")
	}
	
	db, err := sql.Open("sqlite3", dbPath)
	if err != nil {
		return nil, fmt.Errorf("failed to open database: %w", err)
	}
	defer db.Close()
	
	rows, err := db.Query(query)
	if err != nil {
		return nil, fmt.Errorf("failed to execute query: %w", err)
	}
	defer rows.Close()
	
	columns, err := rows.Columns()
	if err != nil {
		return nil, fmt.Errorf("failed to get columns: %w", err)
	}
	
	var results []map[string]interface{}
	for rows.Next() {
		values := make([]interface{}, len(columns))
		valuePtrs := make([]interface{}, len(columns))
		for i := range columns {
			valuePtrs[i] = &values[i]
		}
		
		if err := rows.Scan(valuePtrs...); err != nil {
			return nil, fmt.Errorf("failed to scan row: %w", err)
		}
		
		row := make(map[string]interface{})
		for i, col := range columns {
			if b, ok := values[i].([]byte); ok {
				row[col] = string(b)
			} else {
				row[col] = values[i]
			}
		}
		results = append(results, row)
	}
	
	return results, nil
}

func validateSQLQuery(query string) error {
	upper := strings.ToUpper(query)
	// Block dangerous SQL keywords
	dangerous := []string{"DROP", "DELETE", "UPDATE", "INSERT", "ALTER", "CREATE", "TRUNCATE", "EXEC", "EXECUTE"}
	for _, keyword := range dangerous {
		if strings.Contains(upper, keyword) {
			return fmt.Errorf("query contains forbidden keyword: %s", keyword)
		}
	}
	return nil
}

func (m *Manager) ExecuteStatement(dbName, statement string) (int64, error) {
	if err := validateDatabaseName(dbName); err != nil {
		return 0, err
	}
	if statement == "" {
		return 0, fmt.Errorf("statement cannot be empty")
	}
	statement = strings.TrimSpace(statement)
	
	// Validate statement for dangerous operations
	if err := validateSQLStatement(statement); err != nil {
		return 0, err
	}
	
	dbPath := filepath.Clean(filepath.Join(m.rootPath, dbName+".db"))
	// Ensure dbPath is within rootPath
	if !strings.HasPrefix(dbPath, filepath.Clean(m.rootPath)) {
		return 0, fmt.Errorf("database path outside root directory")
	}
	
	db, err := sql.Open("sqlite3", dbPath)
	if err != nil {
		return 0, fmt.Errorf("failed to open database: %w", err)
	}
	defer db.Close()
	
	result, err := db.Exec(statement)
	if err != nil {
		return 0, fmt.Errorf("failed to execute statement: %w", err)
	}
	
	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("failed to get rows affected: %w", err)
	}
	return rowsAffected, nil
}

func validateSQLStatement(statement string) error {
	upper := strings.ToUpper(strings.TrimSpace(statement))
	// Only allow safe DML operations
	allowed := []string{"INSERT", "UPDATE", "DELETE", "CREATE TABLE", "CREATE INDEX"}
	isAllowed := false
	for _, prefix := range allowed {
		if strings.HasPrefix(upper, prefix) {
			isAllowed = true
			break
		}
	}
	if !isAllowed {
		return fmt.Errorf("statement type not allowed")
	}
	
	// Block dangerous operations
	if strings.Contains(upper, "DROP") || strings.Contains(upper, "TRUNCATE") {
		return fmt.Errorf("dangerous operation not allowed")
	}
	return nil
}