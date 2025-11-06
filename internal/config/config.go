package config

import (
	"os"
	"strconv"
	"gopkg.in/yaml.v2"
)

type Config struct {
	Server struct {
		Host            string `yaml:"host"`
		Port            int    `yaml:"port"`
		APIPort         int    `yaml:"api_port"`
		MetricsPort     int    `yaml:"metrics_port"`
		RootPath        string `yaml:"root_path"`
		MaxUploadSizeMB int    `yaml:"max_upload_size_mb"`
	} `yaml:"server"`
	SuperAdmin struct {
		Username string `yaml:"username"`
		Password string `yaml:"password"`
	} `yaml:"superadmin"`
}

func Load(path string) (*Config, error) {
	var config Config
	
	// Load from file if exists
	if data, err := os.ReadFile(path); err == nil {
		if err := yaml.Unmarshal(data, &config); err != nil {
			return nil, err
		}
	}
	
	// Override with environment variables
	if host := os.Getenv("SQLD_HOST"); host != "" {
		config.Server.Host = host
	}
	if port := os.Getenv("SQLD_PORT"); port != "" {
		if p, err := strconv.Atoi(port); err == nil {
			config.Server.Port = p
		}
	}
	if apiPort := os.Getenv("SQLD_API_PORT"); apiPort != "" {
		if p, err := strconv.Atoi(apiPort); err == nil {
			config.Server.APIPort = p
		}
	}
	if metricsPort := os.Getenv("SQLD_METRICS_PORT"); metricsPort != "" {
		if p, err := strconv.Atoi(metricsPort); err == nil {
			config.Server.MetricsPort = p
		}
	}
	if rootPath := os.Getenv("SQLD_ROOT_PATH"); rootPath != "" {
		config.Server.RootPath = rootPath
	}
	if maxUpload := os.Getenv("SQLD_MAX_UPLOAD_SIZE_MB"); maxUpload != "" {
		if m, err := strconv.Atoi(maxUpload); err == nil {
			config.Server.MaxUploadSizeMB = m
		}
	}
	if username := os.Getenv("SQLD_SUPERADMIN_USERNAME"); username != "" {
		config.SuperAdmin.Username = username
	}
	if password := os.Getenv("SQLD_SUPERADMIN_PASSWORD"); password != "" {
		config.SuperAdmin.Password = password
	}
	
	return &config, nil
}