package main

import (
	"crypto/rand"
	"encoding/base64"
	"net/http"
	"strings"
	"sync"
)

var (
	sessions = make(map[string]map[string]string)
	sessionMu sync.RWMutex
)

func (s *Server) handleWebHome(w http.ResponseWriter, r *http.Request) {
	session := s.getWebSession(r)
	if session == nil {
		safeRedirect(w, r, "/login")
		return
	}

	data := map[string]interface{}{
		"Username": session["username"],
		"Role":     session["role"],
		"Database": session["database"],
	}

	if err := s.tmpl.ExecuteTemplate(w, "dashboard.html", data); err != nil {
		http.Error(w, "Failed to render template", http.StatusInternalServerError)
		return
	}
}

func (s *Server) handleWebLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method == "GET" {
		if err := s.tmpl.ExecuteTemplate(w, "login.html", nil); err != nil {
			http.Error(w, "Failed to render template", http.StatusInternalServerError)
			return
		}
		return
	}

	if err := r.ParseForm(); err != nil {
		http.Error(w, "Invalid form data", http.StatusBadRequest)
		return
	}

	username := r.FormValue("username")
	password := r.FormValue("password")

	if username == "" || password == "" {
		data := map[string]string{"Error": "Username and password are required"}
		if err := s.tmpl.ExecuteTemplate(w, "login.html", data); err != nil {
			http.Error(w, "Failed to render template", http.StatusInternalServerError)
			return
		}
		return
	}

	// Check superadmin
	if username == s.config.SuperAdmin.Username && password == s.config.SuperAdmin.Password {
		sessionID := createSession(map[string]string{
			"username": username,
			"role":     "superadmin",
			"database": "",
		})
		if sessionID == "" {
			http.Error(w, "Failed to create session", http.StatusInternalServerError)
			return
		}
		http.SetCookie(w, &http.Cookie{
			Name:     "session",
			Value:    sessionID,
			Path:     "/",
			HttpOnly: true,
			SameSite: http.SameSiteStrictMode,
		})
		safeRedirect(w, r, "/")
		return
	}

	// Check regular users
	if user, ok := s.manager.AuthenticateUser(username, password); ok {
		sessionID := createSession(map[string]string{
			"username": username,
			"role":     user.Role,
			"database": user.Database,
		})
		if sessionID == "" {
			http.Error(w, "Failed to create session", http.StatusInternalServerError)
			return
		}
		http.SetCookie(w, &http.Cookie{
			Name:     "session",
			Value:    sessionID,
			Path:     "/",
			HttpOnly: true,
			SameSite: http.SameSiteStrictMode,
		})
		safeRedirect(w, r, "/")
		return
	}

	data := map[string]string{"Error": "Invalid credentials"}
	if err := s.tmpl.ExecuteTemplate(w, "login.html", data); err != nil {
		http.Error(w, "Failed to render template", http.StatusInternalServerError)
		return
	}
}

func (s *Server) handleWebLogout(w http.ResponseWriter, r *http.Request) {
	cookie, err := r.Cookie("session")
	if err == nil {
		deleteSession(cookie.Value)
	}
	http.SetCookie(w, &http.Cookie{
		Name:     "session",
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
	})
	safeRedirect(w, r, "/login")
}

func (s *Server) getWebSession(r *http.Request) map[string]string {
	cookie, err := r.Cookie("session")
	if err != nil {
		return nil
	}
	return getSession(cookie.Value)
}

func createSession(data map[string]string) string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		// Log error and return empty string to indicate failure
		return ""
	}
	sessionID := base64.URLEncoding.EncodeToString(b)
	sessionMu.Lock()
	defer sessionMu.Unlock()
	sessions[sessionID] = data
	return sessionID
}

func getSession(sessionID string) map[string]string {
	sessionMu.RLock()
	defer sessionMu.RUnlock()
	return sessions[sessionID]
}

func deleteSession(sessionID string) {
	sessionMu.Lock()
	delete(sessions, sessionID)
	sessionMu.Unlock()
}

func safeRedirect(w http.ResponseWriter, r *http.Request, defaultPath string) {
	path := defaultPath
	if redirect := r.URL.Query().Get("redirect"); redirect != "" {
		// Only allow simple relative paths without protocols or special characters
		// Additional validation to prevent SSRF
		if strings.HasPrefix(redirect, "/") && !strings.HasPrefix(redirect, "//") && 
		   !strings.Contains(redirect, ":") && !strings.Contains(redirect, "@") &&
		   !strings.Contains(redirect, "..") && !strings.Contains(redirect, "?") &&
		   !strings.Contains(redirect, "#") && len(redirect) < 100 {
			path = redirect
		}
	}
	http.Redirect(w, r, path, http.StatusSeeOther)
}