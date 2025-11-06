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
	. "github.com/arturre/sqld/internal/metrics"
)

type Manager struct {
	rootPath string
	configDB *sql.DB
}

func NewManager(rootPath string) (*Manager, error) {
	if err := os.MkdirAll(rootPath, 0700); err != nil {
		return nil, fmt.Errorf("failed to create root path: %w", err)
	}
	
	configDB, err := sql.Open("sqlite3", filepath.Join(rootPath, "sqld_config.db"))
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
		return err
	}
	db.Close()
	
	// Create database entry
	_, err = m.configDB.Exec("INSERT INTO databases (name, frozen) VALUES (?, 0)", name)
	if err != nil {
		return err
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
		return err
	}
	
	_, err := m.configDB.Exec("DELETE FROM databases WHERE name = ?", name)
	return err
}

func (m *Manager) ListDatabases() ([]string, error) {
	rows, err := m.configDB.Query("SELECT name FROM databases")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	
	var databases []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		databases = append(databases, name)
	}
	return databases, nil
}

func (m *Manager) CreateUser(username, password, role, database string) error {
	hashedPassword, err := auth.HashPassword(password)
	if err != nil {
		return err
	}
	
	_, err = m.configDB.Exec("INSERT INTO users (username, password, role, database_name) VALUES (?, ?, ?, ?)",
		username, hashedPassword, role, database)
	
	if err == nil {
		UserOperations.WithLabelValues(database, "create").Inc()
		UserOperationsOverall.WithLabelValues("create").Inc()
	}
	return err
}

func (m *Manager) UpdateUser(username, password, role, database string) error {
	hashedPassword, err := auth.HashPassword(password)
	if err != nil {
		return err
	}
	
	_, err = m.configDB.Exec("UPDATE users SET password = ?, role = ?, database_name = ? WHERE username = ?",
		hashedPassword, role, database, username)
	
	if err == nil {
		UserOperations.WithLabelValues(database, "update").Inc()
		UserOperationsOverall.WithLabelValues("update").Inc()
	}
	return err
}

func (m *Manager) DeleteUser(username string) error {
	// Get user's database before deletion for metrics
	var database string
	_ = m.configDB.QueryRow("SELECT database_name FROM users WHERE username = ?", username).Scan(&database)
	
	_, err := m.configDB.Exec("DELETE FROM users WHERE username = ?", username)
	
	if err == nil && database != "" {
		UserOperations.WithLabelValues(database, "delete").Inc()
		UserOperationsOverall.WithLabelValues("delete").Inc()
	}
	return err
}

func (m *Manager) ListUsers() ([]*auth.User, error) {
	rows, err := m.configDB.Query("SELECT username, password, role, database_name FROM users")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	
	var users []*auth.User
	for rows.Next() {
		var user auth.User
		if err := rows.Scan(&user.Username, &user.Password, &user.Role, &user.Database); err != nil {
			return nil, err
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
		return nil, err
	}
	
	return &user, nil
}

func (m *Manager) FreezeDatabase(name string) error {
	if err := validateDatabaseName(name); err != nil {
		return err
	}
	_, err := m.configDB.Exec("UPDATE databases SET frozen = 1 WHERE name = ?", name)
	return err
}

func (m *Manager) UnfreezeDatabase(name string) error {
	if err := validateDatabaseName(name); err != nil {
		return err
	}
	_, err := m.configDB.Exec("UPDATE databases SET frozen = 0 WHERE name = ?", name)
	return err
}

func (m *Manager) IsDatabaseFrozen(name string) (bool, error) {
	if err := validateDatabaseName(name); err != nil {
		return false, err
	}
	var frozen int
	err := m.configDB.QueryRow("SELECT frozen FROM databases WHERE name = ?", name).Scan(&frozen)
	if err != nil {
		return false, err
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
	input, err := os.Open(dbPath)
	if err != nil {
		return err
	}
	defer input.Close()
	
	output, err := os.OpenFile(filepath.Clean(outputPath), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
	if err != nil {
		return err
	}
	defer output.Close()
	
	_, err = io.Copy(output, input)
	return err
}

func (m *Manager) ValidateSQLiteFile(filePath string) error {
	db, err := sql.Open("sqlite3", filePath)
	if err != nil {
		return err
	}
	defer db.Close()
	
	// Try to query sqlite_master to verify it's a valid SQLite database
	_, err = db.Query("SELECT name FROM sqlite_master LIMIT 1")
	return err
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
	
	// Freeze database during restore
	m.FreezeDatabase(name)
	defer m.UnfreezeDatabase(name)
	
	// Copy source file to database location
	source, err := os.Open(cleanSource)
	if err != nil {
		return err
	}
	defer source.Close()
	
	dest, err := os.OpenFile(dbPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
	if err != nil {
		return err
	}
	defer dest.Close()
	
	_, err = io.Copy(dest, source)
	return err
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
	
	// Get file size
	fileInfo, err := os.Stat(dbPath)
	if err != nil {
		return nil, err
	}
	
	// Open database to count tables
	db, err := sql.Open("sqlite3", dbPath)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	
	// Count tables
	var tableCount int
	err = db.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type='table'").Scan(&tableCount)
	if err != nil {
		return nil, err
	}
	
	// Count users for this database
	var userCount int
	err = m.configDB.QueryRow("SELECT COUNT(*) FROM users WHERE database_name = ?", name).Scan(&userCount)
	if err != nil {
		return nil, err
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
			DatabaseSizeBytes.WithLabelValues(dbName).Set(float64(stats.SizeBytes))
			DatabaseUsers.WithLabelValues(dbName).Set(float64(stats.UserCount))
		}
	}
	
	// Update total users
	users, err := m.ListUsers()
	if err != nil {
		return
	}
	UsersTotal.Set(float64(len(users)))
}

func (m *Manager) ExecuteQuery(dbName, query string) ([]map[string]interface{}, error) {
	if err := validateDatabaseName(dbName); err != nil {
		return nil, err
	}
	if query == "" {
		return nil, fmt.Errorf("query cannot be empty")
	}
	query = strings.TrimSpace(query)
	
	dbPath := filepath.Clean(filepath.Join(m.rootPath, dbName+".db"))
	db, err := sql.Open("sqlite3", dbPath)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	
	rows, err := db.Query(query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	
	columns, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	
	var results []map[string]interface{}
	for rows.Next() {
		values := make([]interface{}, len(columns))
		valuePtrs := make([]interface{}, len(columns))
		for i := range columns {
			valuePtrs[i] = &values[i]
		}
		
		if err := rows.Scan(valuePtrs...); err != nil {
			return nil, err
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

func (m *Manager) ExecuteStatement(dbName, statement string) (int64, error) {
	if err := validateDatabaseName(dbName); err != nil {
		return 0, err
	}
	if statement == "" {
		return 0, fmt.Errorf("statement cannot be empty")
	}
	statement = strings.TrimSpace(statement)
	
	dbPath := filepath.Clean(filepath.Join(m.rootPath, dbName+".db"))
	db, err := sql.Open("sqlite3", dbPath)
	if err != nil {
		return 0, err
	}
	defer db.Close()
	
	result, err := db.Exec(statement)
	if err != nil {
		return 0, err
	}
	
	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return 0, err
	}
	return rowsAffected, nil
}