package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

type CLI struct {
	baseURL  string
	username string
	password string
}

type DatabaseRequest struct {
	Name     string `json:"name"`
	Username string `json:"username"`
	Password string `json:"password"`
}

type UserRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
	Role     string `json:"role"`
	Database string `json:"database"`
}

type DumpRequest struct {
	OutputPath string `json:"output_path"`
}

type DatabaseStats struct {
	Name       string `json:"name"`
	SizeBytes  int64  `json:"size_bytes"`
	TableCount int    `json:"table_count"`
	UserCount  int    `json:"user_count"`
}

func main() {
	if len(os.Args) < 2 {
		printUsage()
		return
	}

	cli := &CLI{baseURL: "http://localhost:8080"}
	command := os.Args[1]
	
	if command == "login" {
		if len(os.Args) != 4 {
			fmt.Println("Usage: cli login <username> <password>")
			return
		}
		cli.username = os.Args[2]
		cli.password = os.Args[3]
		fmt.Println("Logged in successfully")
		return
	}
	
	switch command {
	case "create-db":
		if len(os.Args) != 5 {
			fmt.Println("Usage: cli create-db <name> <admin-username> <admin-password>")
			return
		}
		cli.createDatabase(os.Args[2], os.Args[3], os.Args[4])
		
	case "list-db":
		cli.listDatabases()
		
	case "delete-db":
		if len(os.Args) != 3 {
			fmt.Println("Usage: cli delete-db <name>")
			return
		}
		cli.deleteDatabase(os.Args[2])
		
	case "freeze-db":
		if len(os.Args) != 3 {
			fmt.Println("Usage: cli freeze-db <name>")
			return
		}
		cli.freezeDatabase(os.Args[2])
		
	case "unfreeze-db":
		if len(os.Args) != 3 {
			fmt.Println("Usage: cli unfreeze-db <name>")
			return
		}
		cli.unfreezeDatabase(os.Args[2])
		
	case "dump-db":
		if len(os.Args) != 4 {
			fmt.Println("Usage: cli dump-db <name> <output-path>")
			return
		}
		cli.dumpDatabase(os.Args[2], os.Args[3])
		
	case "restore-db":
		if len(os.Args) != 4 {
			fmt.Println("Usage: cli restore-db <name> <file-path>")
			return
		}
		cli.restoreDatabase(os.Args[2], os.Args[3])
		
	case "create-user":
		if len(os.Args) != 6 {
			fmt.Println("Usage: cli create-user <username> <password> <role> <database>")
			return
		}
		cli.createUser(os.Args[2], os.Args[3], os.Args[4], os.Args[5])
		
	case "list-users":
		cli.listUsers()
		
	case "delete-user":
		if len(os.Args) != 3 {
			fmt.Println("Usage: cli delete-user <username>")
			return
		}
		cli.deleteUser(os.Args[2])
		
	case "stats-db":
		if len(os.Args) != 3 {
			fmt.Println("Usage: cli stats-db <name>")
			return
		}
		cli.getDatabaseStats(os.Args[2])
		
	default:
		printUsage()
	}
}

func printUsage() {
	fmt.Println("SQLite Database Manager CLI")
	fmt.Println("Usage:")
	fmt.Println("  cli login <username> <password>")
	fmt.Println("  cli create-db <name> <admin-username> <admin-password>")
	fmt.Println("  cli list-db")
	fmt.Println("  cli delete-db <name>")
	fmt.Println("  cli freeze-db <name>")
	fmt.Println("  cli unfreeze-db <name>")
	fmt.Println("  cli dump-db <name> <output-path>")
	fmt.Println("  cli restore-db <name> <file-path>")
	fmt.Println("  cli stats-db <name>")
	fmt.Println("  cli create-user <username> <password> <role> <database>")
	fmt.Println("  cli list-users")
	fmt.Println("  cli delete-user <username>")
}

func sanitize(s string) string {
	s = strings.ReplaceAll(s, "\n", "")
	s = strings.ReplaceAll(s, "\r", "")
	s = strings.ReplaceAll(s, "\t", " ")
	return s
}

func (c *CLI) makeRequest(method, endpoint string, body interface{}) (*http.Response, error) {
	if !strings.HasPrefix(endpoint, "/") {
		return nil, fmt.Errorf("invalid endpoint: must start with /")
	}
	
	// Validate endpoint to prevent SSRF
	if strings.Contains(endpoint, "..") || strings.Contains(endpoint, "//") {
		return nil, fmt.Errorf("invalid endpoint: contains dangerous characters")
	}
	
	var reqBody io.Reader
	if body != nil {
		jsonBody, err := json.Marshal(body)
		if err != nil {
			return nil, fmt.Errorf("failed to marshal request body: %w", err)
		}
		reqBody = bytes.NewBuffer(jsonBody)
	}
	
	req, err := http.NewRequest(method, c.baseURL+endpoint, reqBody)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}
	
	if c.username != "" && c.password != "" {
		req.SetBasicAuth(c.username, c.password)
	}
	
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	
	return http.DefaultClient.Do(req)
}

func (c *CLI) createDatabase(name, username, password string) {
	req := DatabaseRequest{Name: name, Username: username, Password: password}
	resp, err := c.makeRequest("POST", "/api/databases", req)
	if err != nil {
		fmt.Printf("Error: %v\n", err)
		return
	}
	defer resp.Body.Close()
	
	if resp.StatusCode == 201 {
		fmt.Printf("Database created successfully\n")
	} else {
		body, _ := io.ReadAll(resp.Body)
		fmt.Printf("Error: %s\n", sanitize(string(body)))
	}
}

func (c *CLI) listDatabases() {
	resp, err := c.makeRequest("GET", "/api/databases", nil)
	if err != nil {
		fmt.Printf("Error: %v\n", err)
		return
	}
	defer resp.Body.Close()
	
	var databases []string
	if err := json.NewDecoder(resp.Body).Decode(&databases); err != nil {
		fmt.Printf("Error decoding response: %v\n", err)
		return
	}
	
	fmt.Println("Databases:")
	for _, db := range databases {
		fmt.Printf("  - %s\n", sanitize(db))
	}
}

func (c *CLI) deleteDatabase(name string) {
	resp, err := c.makeRequest("DELETE", "/api/databases/"+name, nil)
	if err != nil {
		fmt.Printf("Error: %v\n", err)
		return
	}
	defer resp.Body.Close()
	
	if resp.StatusCode == 200 {
		fmt.Printf("Database deleted successfully\n")
	} else {
		body, _ := io.ReadAll(resp.Body)
		fmt.Printf("Error: %s\n", sanitize(string(body)))
	}
}

func (c *CLI) freezeDatabase(name string) {
	resp, err := c.makeRequest("POST", "/api/databases/"+name+"/freeze", nil)
	if err != nil {
		fmt.Printf("Error: %v\n", err)
		return
	}
	defer resp.Body.Close()
	
	if resp.StatusCode == 200 {
		fmt.Printf("Database frozen successfully\n")
	} else {
		body, _ := io.ReadAll(resp.Body)
		fmt.Printf("Error: %s\n", sanitize(string(body)))
	}
}

func (c *CLI) unfreezeDatabase(name string) {
	resp, err := c.makeRequest("POST", "/api/databases/"+name+"/unfreeze", nil)
	if err != nil {
		fmt.Printf("Error: %v\n", err)
		return
	}
	defer resp.Body.Close()
	
	if resp.StatusCode == 200 {
		fmt.Printf("Database unfrozen successfully\n")
	} else {
		body, _ := io.ReadAll(resp.Body)
		fmt.Printf("Error: %s\n", sanitize(string(body)))
	}
}

func (c *CLI) dumpDatabase(name, outputPath string) {
	req := DumpRequest{OutputPath: outputPath}
	resp, err := c.makeRequest("POST", "/api/databases/"+name+"/dump", req)
	if err != nil {
		fmt.Printf("Error: %v\n", err)
		return
	}
	defer resp.Body.Close()
	
	if resp.StatusCode == 200 {
		fmt.Printf("Database dumped successfully\n")
	} else {
		body, _ := io.ReadAll(resp.Body)
		fmt.Printf("Error: %s\n", sanitize(string(body)))
	}
}

func (c *CLI) createUser(username, password, role, database string) {
	req := UserRequest{Username: username, Password: password, Role: role, Database: database}
	resp, err := c.makeRequest("POST", "/api/users", req)
	if err != nil {
		fmt.Printf("Error: %v\n", err)
		return
	}
	defer resp.Body.Close()
	
	if resp.StatusCode == 201 {
		fmt.Printf("User created successfully\n")
	} else {
		body, _ := io.ReadAll(resp.Body)
		fmt.Printf("Error: %s\n", sanitize(string(body)))
	}
}

func (c *CLI) listUsers() {
	resp, err := c.makeRequest("GET", "/api/users", nil)
	if err != nil {
		fmt.Printf("Error: %v\n", err)
		return
	}
	defer resp.Body.Close()
	
	var users []map[string]string
	if err := json.NewDecoder(resp.Body).Decode(&users); err != nil {
		fmt.Printf("Error decoding response: %v\n", err)
		return
	}
	
	fmt.Println("Users:")
	for _, user := range users {
		fmt.Printf("  - %s (%s) - %s\n", sanitize(user["username"]), sanitize(user["role"]), sanitize(user["database"]))
	}
}

func (c *CLI) deleteUser(username string) {
	resp, err := c.makeRequest("DELETE", "/api/users/"+username, nil)
	if err != nil {
		fmt.Printf("Error: %v\n", err)
		return
	}
	defer resp.Body.Close()
	
	if resp.StatusCode == 200 {
		fmt.Printf("User deleted successfully\n")
	} else {
		body, _ := io.ReadAll(resp.Body)
		fmt.Printf("Error: %s\n", sanitize(string(body)))
	}
}

func (c *CLI) restoreDatabase(name, filePath string) {
	// Validate file path
	if err := validateCliFilePath(filePath); err != nil {
		fmt.Printf("Invalid file path: %v\n", err)
		return
	}
	
	// Validate database name to prevent SSRF
	if strings.Contains(name, "/") || strings.Contains(name, "..") {
		fmt.Printf("Invalid database name\n")
		return
	}
	
	// Clean the file path to prevent path traversal
	cleanPath := filepath.Clean(filePath)
	
	// Open the file
	file, err := os.Open(cleanPath)
	if err != nil {
		fmt.Printf("Error opening file: %v\n", err)
		return
	}
	defer file.Close()
	
	// Create multipart form
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	
	// Add file field
	part, err := writer.CreateFormFile("database", filepath.Base(cleanPath))
	if err != nil {
		fmt.Printf("Error creating form file: %v\n", err)
		return
	}
	
	_, err = io.Copy(part, file)
	if err != nil {
		fmt.Printf("Error copying file: %v\n", err)
		return
	}
	
	writer.Close()
	
	// Create request with validated endpoint
	endpoint := "/api/databases/" + name + "/restore"
	req, err := http.NewRequest("POST", c.baseURL+endpoint, &buf)
	if err != nil {
		fmt.Printf("Error creating request: %v\n", err)
		return
	}
	
	if c.username != "" && c.password != "" {
		req.SetBasicAuth(c.username, c.password)
	}
	
	req.Header.Set("Content-Type", writer.FormDataContentType())
	
	// Send request
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		fmt.Printf("Error: %v\n", err)
		return
	}
	defer resp.Body.Close()
	
	if resp.StatusCode == 200 {
		fmt.Printf("Database restored successfully\n")
	} else {
		body, _ := io.ReadAll(resp.Body)
		fmt.Printf("Error: %s\n", sanitize(string(body)))
	}
}

func validateCliFilePath(path string) error {
	if path == "" {
		return fmt.Errorf("file path cannot be empty")
	}
	cleanPath := filepath.Clean(path)
	if strings.Contains(cleanPath, "..") {
		return fmt.Errorf("path contains traversal characters")
	}
	// Additional validation for absolute paths
	if !filepath.IsAbs(cleanPath) {
		return fmt.Errorf("path must be absolute")
	}
	return nil
}

func (c *CLI) getDatabaseStats(name string) {
	resp, err := c.makeRequest("GET", "/api/databases/"+name+"/stats", nil)
	if err != nil {
		fmt.Printf("Error: %v\n", err)
		return
	}
	defer resp.Body.Close()
	
	if resp.StatusCode == 200 {
		var stats DatabaseStats
		if err := json.NewDecoder(resp.Body).Decode(&stats); err != nil {
			fmt.Printf("Error decoding response: %v\n", err)
			return
		}
		fmt.Printf("Database: %s\n", sanitize(stats.Name))
		fmt.Printf("Size: %d bytes (%.2f MB)\n", stats.SizeBytes, float64(stats.SizeBytes)/1024/1024)
		fmt.Printf("Tables: %d\n", stats.TableCount)
		fmt.Printf("Users: %d\n", stats.UserCount)
	} else {
		body, _ := io.ReadAll(resp.Body)
		fmt.Printf("Error: %s\n", sanitize(string(body)))
	}
}