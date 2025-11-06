package metrics

import (
	"os"
	"runtime"
	"time"
	
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

var (
	// Database metrics
	DatabaseSizeBytes = promauto.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "sqld_database_size_bytes",
			Help: "Size of database files in bytes",
		},
		[]string{"database"},
	)
	
	DatabaseUsers = promauto.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "sqld_database_users_total",
			Help: "Number of users per database",
		},
		[]string{"database"},
	)
	
	// User operations
	UserOperations = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "sqld_user_operations_total",
			Help: "Total user CRUD operations",
		},
		[]string{"database", "operation"},
	)
	
	UserOperationsOverall = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "sqld_user_operations_overall_total",
			Help: "Total user CRUD operations overall",
		},
		[]string{"operation"},
	)
	
	// REST operations
	RestOperations = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "sqld_rest_operations_total",
			Help: "Total REST operations per database",
		},
		[]string{"database", "method", "endpoint"},
	)
	
	RestOperationsOverall = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "sqld_rest_operations_overall_total",
			Help: "Total REST operations overall",
		},
		[]string{"method", "endpoint"},
	)
	
	// System metrics
	OpenFileDescriptors = promauto.NewGauge(
		prometheus.GaugeOpts{
			Name: "sqld_open_file_descriptors",
			Help: "Number of open file descriptors",
		},
	)
	
	MemoryUsageBytes = promauto.NewGauge(
		prometheus.GaugeOpts{
			Name: "sqld_memory_usage_bytes",
			Help: "Memory usage in bytes",
		},
	)
	
	CPUUsagePercent = promauto.NewGauge(
		prometheus.GaugeOpts{
			Name: "sqld_cpu_usage_percent",
			Help: "CPU usage percentage",
		},
	)
	
	UsersTotal = promauto.NewGauge(
		prometheus.GaugeOpts{
			Name: "sqld_users_total",
			Help: "Total number of users across all databases",
		},
	)
)

func UpdateSystemMetrics() {
	// Memory usage
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	MemoryUsageBytes.Set(float64(m.Alloc))
	
	// File descriptors (Unix-like systems)
	if fds := getOpenFileDescriptors(); fds >= 0 {
		OpenFileDescriptors.Set(float64(fds))
	}
}

func getOpenFileDescriptors() int {
	// Count files in /proc/self/fd (Linux/Unix)
	if entries, err := os.ReadDir("/proc/self/fd"); err == nil {
		return len(entries)
	}
	return -1
}

func StartMetricsUpdater() {
	go func() {
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		
		for range ticker.C {
			UpdateSystemMetrics()
		}
	}()
}