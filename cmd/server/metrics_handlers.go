package main

import (
	"encoding/json"
	"net/http"
	"runtime"
	
	"github.com/gorilla/mux"
	"github.com/prometheus/client_golang/prometheus"
	dto "github.com/prometheus/client_model/go"
	"github.com/arturre/sqld/internal/metrics"
)

type OverallMetrics struct {
	TotalUsers      float64            `json:"total_users"`
	TotalDatabases  int                `json:"total_databases"`
	MemoryUsageMB   float64            `json:"memory_usage_mb"`
	OpenFDs         float64            `json:"open_file_descriptors"`
	UserOperations  map[string]float64 `json:"user_operations"`
	RestOperations  map[string]float64 `json:"rest_operations"`
}

type DatabaseMetrics struct {
	DatabaseName   string             `json:"database_name"`
	SizeBytes      float64            `json:"size_bytes"`
	SizeMB         float64            `json:"size_mb"`
	UserCount      float64            `json:"user_count"`
	UserOperations map[string]float64 `json:"user_operations"`
	RestOperations map[string]float64 `json:"rest_operations"`
}

func (s *Server) handleOverallMetrics(w http.ResponseWriter, r *http.Request) {
	// Get memory stats
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	
	// Get databases count
	databases, err := s.manager.ListDatabases()
	if err != nil {
		http.Error(w, "Failed to list databases", http.StatusInternalServerError)
		return
	}
	
	// Get metrics values
	totalUsers := getMetricValue(metrics.UsersTotal)
	memoryUsage := float64(m.Alloc) / 1024 / 1024 // Convert to MB
	openFDs := getMetricValue(metrics.OpenFileDescriptors)
	
	// Get user operations
	userOps := make(map[string]float64)
	userOps["create"] = getCounterValue(metrics.UserOperationsOverall, "create")
	userOps["update"] = getCounterValue(metrics.UserOperationsOverall, "update")
	userOps["delete"] = getCounterValue(metrics.UserOperationsOverall, "delete")
	
	// Get REST operations (simplified)
	restOps := make(map[string]float64)
	restOps["GET"] = getRestOperationsCount("GET")
	restOps["POST"] = getRestOperationsCount("POST")
	restOps["PUT"] = getRestOperationsCount("PUT")
	restOps["DELETE"] = getRestOperationsCount("DELETE")
	
	overall := OverallMetrics{
		TotalUsers:      totalUsers,
		TotalDatabases:  len(databases),
		MemoryUsageMB:   memoryUsage,
		OpenFDs:         openFDs,
		UserOperations:  userOps,
		RestOperations:  restOps,
	}
	
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(overall); err != nil {
		http.Error(w, "Failed to encode response", http.StatusInternalServerError)
		return
	}
}

func (s *Server) handleDatabaseMetrics(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	dbName := vars["name"]
	
	if dbName == "" {
		http.Error(w, "Database name is required", http.StatusBadRequest)
		return
	}
	
	// Get database stats
	stats, err := s.manager.GetDatabaseStats(dbName)
	if err != nil {
		http.Error(w, "Failed to get database stats", http.StatusInternalServerError)
		return
	}
	
	// Get user operations for this database
	userOps := make(map[string]float64)
	userOps["create"] = getDatabaseCounterValue(metrics.UserOperations, dbName, "create")
	userOps["update"] = getDatabaseCounterValue(metrics.UserOperations, dbName, "update")
	userOps["delete"] = getDatabaseCounterValue(metrics.UserOperations, dbName, "delete")
	
	// Get REST operations for this database
	restOps := make(map[string]float64)
	restOps["GET"] = getDatabaseRestOperationsCount(dbName, "GET")
	restOps["POST"] = getDatabaseRestOperationsCount(dbName, "POST")
	restOps["PUT"] = getDatabaseRestOperationsCount(dbName, "PUT")
	restOps["DELETE"] = getDatabaseRestOperationsCount(dbName, "DELETE")
	
	dbMetrics := DatabaseMetrics{
		DatabaseName:   dbName,
		SizeBytes:      float64(stats.SizeBytes),
		SizeMB:         float64(stats.SizeBytes) / 1024 / 1024,
		UserCount:      float64(stats.UserCount),
		UserOperations: userOps,
		RestOperations: restOps,
	}
	
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(dbMetrics); err != nil {
		http.Error(w, "Failed to encode response", http.StatusInternalServerError)
		return
	}
}

func getMetricValue(gauge prometheus.Gauge) float64 {
	metric := &dto.Metric{}
	gauge.Write(metric)
	if metric.Gauge != nil {
		return metric.Gauge.GetValue()
	}
	return 0
}

func getCounterValue(counter *prometheus.CounterVec, operation string) float64 {
	metric := &dto.Metric{}
	counter.WithLabelValues(operation).Write(metric)
	if metric.Counter != nil {
		return metric.Counter.GetValue()
	}
	return 0
}

func getDatabaseCounterValue(counter *prometheus.CounterVec, database, operation string) float64 {
	metric := &dto.Metric{}
	counter.WithLabelValues(database, operation).Write(metric)
	if metric.Counter != nil {
		return metric.Counter.GetValue()
	}
	return 0
}

func getRestOperationsCount(method string) float64 {
	total := 0.0
	ch := make(chan prometheus.Metric, 100)
	go func() {
		metrics.RestOperationsOverall.Collect(ch)
		close(ch)
	}()
	
	for m := range ch {
		metric := &dto.Metric{}
		if err := m.Write(metric); err == nil && metric.Counter != nil {
			for _, label := range metric.Label {
				if label.GetName() == "method" && label.GetValue() == method {
					total += metric.Counter.GetValue()
					break
				}
			}
		}
	}
	return total
}

func getDatabaseRestOperationsCount(database, method string) float64 {
	total := 0.0
	ch := make(chan prometheus.Metric, 100)
	go func() {
		metrics.RestOperations.Collect(ch)
		close(ch)
	}()
	
	for m := range ch {
		metric := &dto.Metric{}
		if err := m.Write(metric); err == nil && metric.Counter != nil {
			matchDB := false
			matchMethod := false
			for _, label := range metric.Label {
				if label.GetName() == "database" && label.GetValue() == database {
					matchDB = true
				}
				if label.GetName() == "method" && label.GetValue() == method {
					matchMethod = true
				}
			}
			if matchDB && matchMethod {
				total += metric.Counter.GetValue()
			}
		}
	}
	return total
}