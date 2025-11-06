package main

import (
	"encoding/json"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"
	
	"github.com/gorilla/mux"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/arturre/sqld/internal/config"
	"github.com/arturre/sqld/internal/database"
	"github.com/arturre/sqld/internal/metrics"
	ws "github.com/arturre/sqld/internal/websocket"
)

type Server struct {
	config  *config.Config
	manager *database.Manager
	tmpl    *template.Template
	hub     *ws.Hub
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

type QueryRequest struct {
	Query string `json:"query"`
}

type StatementRequest struct {
	Statement string `json:"statement"`
}

type DumpRequest struct {
	OutputPath string `json:"output_path"`
}

func main() {
	cfg, err := config.Load("config.yaml")
	if err != nil {
		log.Fatal("Failed to load config:", err)
	}
	
	hub := ws.NewHub()
	go hub.Run()
	
	manager, err := database.NewManager(cfg.Server.RootPath)
	if err != nil {
		log.Fatal("Failed to initialize database manager:", err)
	}
	
	server := &Server{
		config:  cfg,
		manager: manager,
		tmpl:    template.Must(template.ParseGlob("web/templates/*.html")),
		hub:     hub,
	}
	
	// Management API server
	r := mux.NewRouter()
	api := r.PathPrefix("/api").Subrouter()
	api.Use(server.authMiddleware)
	
	// Database endpoints
	api.HandleFunc("/databases", server.handleListDatabases).Methods("GET")
	api.HandleFunc("/databases", server.handleCreateDatabase).Methods("POST")
	api.HandleFunc("/databases/{name}", server.handleDeleteDatabase).Methods("DELETE")
	api.HandleFunc("/databases/{name}/freeze", server.handleFreezeDatabase).Methods("POST")
	api.HandleFunc("/databases/{name}/unfreeze", server.handleUnfreezeDatabase).Methods("POST")
	api.HandleFunc("/databases/{name}/dump", server.handleDumpDatabase).Methods("POST")
	api.HandleFunc("/databases/{name}/restore", server.handleRestoreDatabase).Methods("POST")
	api.HandleFunc("/databases/{name}/stats", server.handleDatabaseStats).Methods("GET")
	api.HandleFunc("/metrics/overall", server.handleOverallMetrics).Methods("GET")
	api.HandleFunc("/metrics/database/{name}", server.handleDatabaseMetrics).Methods("GET")
	
	// User endpoints
	api.HandleFunc("/users", server.handleListUsers).Methods("GET")
	api.HandleFunc("/users", server.handleCreateUser).Methods("POST")
	api.HandleFunc("/users/{username}", server.handleUpdateUser).Methods("PUT")
	api.HandleFunc("/users/{username}", server.handleDeleteUser).Methods("DELETE")
	
	// Auth endpoint
	r.HandleFunc("/api/auth", server.handleAuth).Methods("POST")
	
	// Health endpoints
	r.HandleFunc("/health/live", server.handleLiveness).Methods("GET")
	r.HandleFunc("/health/ready", server.handleReadiness).Methods("GET")
	
	// WebSocket endpoint
	r.HandleFunc("/ws", server.hub.HandleWebSocket)
	
	// Web UI endpoints
	r.HandleFunc("/", server.handleWebHome).Methods("GET")
	r.HandleFunc("/login", server.handleWebLogin).Methods("GET", "POST")
	r.HandleFunc("/logout", server.handleWebLogout).Methods("GET")
	
	// Database API server
	apiRouter := mux.NewRouter()
	dbAPI := apiRouter.PathPrefix("/db").Subrouter()
	dbAPI.Use(server.dbAuthMiddleware)
	
	// Database CRUD endpoints
	dbAPI.HandleFunc("/{database}/query", server.handleQuery).Methods("POST")
	dbAPI.HandleFunc("/{database}/exec", server.handleExec).Methods("POST")
	
	// Start metrics updater
	metrics.StartMetricsUpdater()
	go func() {
		ticker := time.NewTicker(60 * time.Second)
		defer ticker.Stop()
		for range ticker.C {
			server.manager.UpdateMetrics()
		}
	}()
	
	// Start all servers
	addr := cfg.Server.Host + ":" + strconv.Itoa(cfg.Server.Port)
	apiAddr := cfg.Server.Host + ":" + strconv.Itoa(cfg.Server.APIPort)
	metricsAddr := cfg.Server.Host + ":" + strconv.Itoa(cfg.Server.MetricsPort)
	
	log.Printf("Management server starting on %s", sanitizeLogOutput(addr))
	log.Printf("Database API server starting on %s", sanitizeLogOutput(apiAddr))
	log.Printf("Metrics server starting on %s", sanitizeLogOutput(metricsAddr))
	
	// Start metrics server
	go func() {
		http.Handle("/metrics", promhttp.Handler())
		log.Fatal(http.ListenAndServe(metricsAddr, nil))
	}()
	
	// Start database API server
	go func() {
		log.Fatal(http.ListenAndServe(apiAddr, apiRouter))
	}()
	
	// Start management server
	log.Fatal(http.ListenAndServe(addr, r))
}

func (s *Server) authMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Record REST operation
		metrics.RestOperationsOverall.WithLabelValues(r.Method, r.URL.Path).Inc()
		
		username, password, ok := r.BasicAuth()
		if !ok {
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}
		
		// Check superadmin
		if username == s.config.SuperAdmin.Username && password == s.config.SuperAdmin.Password {
			next.ServeHTTP(w, r)
			return
		}
		
		// For user operations, only allow dbadmin users
		if r.URL.Path != "/api/databases" {
			if user, ok := s.manager.AuthenticateUser(username, password); ok && user.Role == "dbadmin" {
				next.ServeHTTP(w, r)
				return
			}
		} else {
			// Database operations allowed for any authenticated user
			if _, ok := s.manager.AuthenticateUser(username, password); ok {
				next.ServeHTTP(w, r)
				return
			}
		}
		
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
	})
}

func (s *Server) handleAuth(w http.ResponseWriter, r *http.Request) {
	var req UserRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}
	
	w.Header().Set("Content-Type", "application/json")
	// Check superadmin
	if req.Username == s.config.SuperAdmin.Username && req.Password == s.config.SuperAdmin.Password {
		if err := json.NewEncoder(w).Encode(map[string]string{"status": "success", "role": "superadmin"}); err != nil {
			http.Error(w, "Failed to encode response", http.StatusInternalServerError)
		}
		return
	}
	
	// Check regular users
	if user, ok := s.manager.AuthenticateUser(req.Username, req.Password); ok {
		if err := json.NewEncoder(w).Encode(map[string]interface{}{
			"status":   "success",
			"role":     user.Role,
			"database": user.Database,
		}); err != nil {
			http.Error(w, "Failed to encode response", http.StatusInternalServerError)
		}
		return
	}
	
	http.Error(w, "Invalid credentials", http.StatusUnauthorized)
}

func (s *Server) handleListDatabases(w http.ResponseWriter, r *http.Request) {
	databases, err := s.manager.ListDatabases()
	if err != nil {
		http.Error(w, "Failed to list databases", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(databases); err != nil {
		http.Error(w, "Failed to encode response", http.StatusInternalServerError)
	}
}

func (s *Server) handleCreateDatabase(w http.ResponseWriter, r *http.Request) {
	var req DatabaseRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}
	
	if req.Username == "" || req.Password == "" {
		http.Error(w, "Username and password required for database admin", http.StatusBadRequest)
		return
	}
	
	if err := s.manager.CreateDatabase(req.Name, req.Username, req.Password); err != nil {
		http.Error(w, "Failed to create database", http.StatusInternalServerError)
		return
	}
	
	// Broadcast database creation event
	s.hub.BroadcastMessage("database_created", map[string]string{
		"name":  req.Name,
		"admin": req.Username,
	})
	
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	if err := json.NewEncoder(w).Encode(map[string]string{"status": "created"}); err != nil {
		http.Error(w, "Failed to encode response", http.StatusInternalServerError)
	}
}

func (s *Server) handleDeleteDatabase(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	name := vars["name"]
	
	if err := s.manager.DeleteDatabase(name); err != nil {
		http.Error(w, "Failed to delete database", http.StatusInternalServerError)
		return
	}
	
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(map[string]string{"status": "deleted"}); err != nil {
		http.Error(w, "Failed to encode response", http.StatusInternalServerError)
	}
}

func (s *Server) handleListUsers(w http.ResponseWriter, r *http.Request) {
	users, err := s.manager.ListUsers()
	if err != nil {
		http.Error(w, "Failed to list users", http.StatusInternalServerError)
		return
	}
	
	// Remove password hashes from response
	var response []map[string]string
	for _, user := range users {
		response = append(response, map[string]string{
			"username": user.Username,
			"role":     user.Role,
			"database": user.Database,
		})
	}
	
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(response); err != nil {
		http.Error(w, "Failed to encode response", http.StatusInternalServerError)
	}
}

func (s *Server) handleCreateUser(w http.ResponseWriter, r *http.Request) {
	username, password, _ := r.BasicAuth()
	
	// Check if user is dbadmin for the target database
	var req UserRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}
	
	if username != s.config.SuperAdmin.Username {
		if user, ok := s.manager.AuthenticateUser(username, password); !ok || user.Role != "dbadmin" || user.Database != req.Database {
			http.Error(w, "Only database admin can create users for this database", http.StatusForbidden)
			return
		}
	}
	
	if err := s.manager.CreateUser(req.Username, req.Password, req.Role, req.Database); err != nil {
		http.Error(w, "Failed to create user", http.StatusInternalServerError)
		return
	}
	
	// Broadcast user creation event
	s.hub.BroadcastMessage("user_created", map[string]string{
		"username": req.Username,
		"role":     req.Role,
		"database": req.Database,
	})
	
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	if err := json.NewEncoder(w).Encode(map[string]string{"status": "created"}); err != nil {
		http.Error(w, "Failed to encode response", http.StatusInternalServerError)
	}
}

func (s *Server) handleUpdateUser(w http.ResponseWriter, r *http.Request) {
	authUsername, authPassword, _ := r.BasicAuth()
	vars := mux.Vars(r)
	targetUsername := vars["username"]
	
	var req UserRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}
	
	// Check if user is dbadmin for the target database
	if authUsername != s.config.SuperAdmin.Username {
		if user, ok := s.manager.AuthenticateUser(authUsername, authPassword); !ok || user.Role != "dbadmin" || user.Database != req.Database {
			http.Error(w, "Only database admin can update users for this database", http.StatusForbidden)
			return
		}
	}
	
	if err := s.manager.UpdateUser(targetUsername, req.Password, req.Role, req.Database); err != nil {
		http.Error(w, "Failed to update user", http.StatusInternalServerError)
		return
	}
	
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(map[string]string{"status": "updated"}); err != nil {
		http.Error(w, "Failed to encode response", http.StatusInternalServerError)
	}
}

func (s *Server) handleDeleteUser(w http.ResponseWriter, r *http.Request) {
	authUsername, authPassword, _ := r.BasicAuth()
	vars := mux.Vars(r)
	targetUsername := vars["username"]
	
	// Get target user's database to check permissions
	targetUser, err := s.manager.GetUser(targetUsername)
	if err != nil {
		http.Error(w, "User not found", http.StatusNotFound)
		return
	}
	
	// Check if user is dbadmin for the target user's database
	if authUsername != s.config.SuperAdmin.Username {
		if user, ok := s.manager.AuthenticateUser(authUsername, authPassword); !ok || user.Role != "dbadmin" || user.Database != targetUser.Database {
			http.Error(w, "Only database admin can delete users for this database", http.StatusForbidden)
			return
		}
	}
	
	if err := s.manager.DeleteUser(targetUsername); err != nil {
		http.Error(w, "Failed to delete user", http.StatusInternalServerError)
		return
	}
	
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(map[string]string{"status": "deleted"}); err != nil {
		http.Error(w, "Failed to encode response", http.StatusInternalServerError)
	}
}

func sanitizeLogOutput(s string) string {
	s = strings.ReplaceAll(s, "\n", "")
	s = strings.ReplaceAll(s, "\r", "")
	s = strings.ReplaceAll(s, "\t", " ")
	return s
}

func (s *Server) dbAuthMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		vars := mux.Vars(r)
		dbName := vars["database"]
		
		// Record database-specific REST operation
		metrics.RestOperations.WithLabelValues(dbName, r.Method, r.URL.Path).Inc()
		metrics.RestOperationsOverall.WithLabelValues(r.Method, r.URL.Path).Inc()
		
		username, password, ok := r.BasicAuth()
		if !ok {
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}
		
		// Check if database is frozen
		if frozen, err := s.manager.IsDatabaseFrozen(dbName); err == nil && frozen {
			http.Error(w, "Database is frozen", http.StatusServiceUnavailable)
			return
		}
		
		// Check superadmin
		if username == s.config.SuperAdmin.Username && password == s.config.SuperAdmin.Password {
			next.ServeHTTP(w, r)
			return
		}
		
		// Check user access to specific database
		if user, ok := s.manager.AuthenticateUser(username, password); ok && user.Database == dbName {
			next.ServeHTTP(w, r)
			return
		}
		
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
	})
}