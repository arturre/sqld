# Testing Guide

This document describes the testing strategy and how to run tests for the SQLite Database Manager.

## Test Structure

The project includes comprehensive unit tests and integration tests:

### Unit Tests
- **Location**: `*_test.go` files alongside source code
- **Coverage**: All internal packages and server/CLI code
- **Purpose**: Test individual functions and components in isolation

### Integration Tests
- **Location**: `tests/integration_test.go`
- **Purpose**: Test complete workflows and API interactions
- **Requirements**: Running server instance

## Test Packages

### Internal Package Tests

#### `internal/auth/auth_test.go`
- Password hashing and verification
- Invalid hash handling

#### `internal/config/config_test.go`
- Configuration loading from files
- Environment variable overrides
- Missing file handling

#### `internal/database/manager_test.go`
- Database CRUD operations
- User management
- Authentication
- Database freeze/unfreeze
- SQL query execution
- Database statistics

#### `internal/websocket/hub_test.go`
- WebSocket hub functionality
- Message broadcasting
- Client connections

### Server Tests

#### `cmd/server/server_test.go`
- HTTP handlers
- Authentication middleware
- Database operations via API
- User management via API

#### `cmd/server/health_handlers_test.go`
- Health check endpoints
- Liveness and readiness probes

#### `cmd/server/handlers_test.go`
- Database freeze/unfreeze
- Database dump/restore
- Database statistics

### CLI Tests

#### `cmd/cli/cli_test.go`
- All CLI commands
- HTTP request handling
- Output formatting
- Error handling

## Running Tests

### Prerequisites
```bash
# Install dependencies
go mod tidy
```

### Unit Tests Only
```bash
# Using Go directly
go test -v -race ./internal/...
go test -v -race ./cmd/...

# Using Task (Recommended)
task test-unit

# Quick tests (without race detection)
task test-quick

# Verbose tests
task test-verbose
```

### Integration Tests
```bash
# Start server first (in another terminal)
go run cmd/server/main.go cmd/server/handlers.go cmd/server/health_handlers.go cmd/server/metrics_handlers.go cmd/server/web_handlers.go

# Run integration tests
go test -v -race -tags=integration ./tests/...

# Or use Task (starts server automatically)
task test-server

# Run integration tests only (requires running server)
task test-integration
```

### All Tests
```bash
# Using Task (Recommended)
task test

# Using Go directly
go test ./...
```

### Coverage Report
```bash
# Generate coverage report with Task
task test-coverage

# Or using Go directly
go test -coverprofile=coverage.out ./...
go tool cover -func=coverage.out
go tool cover -html=coverage.out -o coverage.html

# View HTML coverage report
open coverage.html
```

## Test Configuration

### Test Data
- Tests use temporary directories for isolation
- Test databases are created in `test_data/` directory
- Cleanup is automatic after test completion

### Test Server Configuration
- Uses `test_config.yaml` for integration tests
- Default credentials: admin/admin123
- Ports: 8080 (management), 8081 (database API), 9090 (metrics)

## Test Coverage Goals

The test suite aims for:
- **Unit Tests**: >90% code coverage
- **Integration Tests**: Complete API workflow coverage
- **Error Handling**: All error paths tested
- **Edge Cases**: Boundary conditions and invalid inputs

## Current Test Coverage

### Internal Packages
- ✅ `auth`: Password hashing, verification
- ✅ `config`: File loading, environment variables
- ✅ `database`: Full CRUD operations, authentication
- ✅ `websocket`: Hub functionality, broadcasting

### Server Components
- ✅ HTTP handlers for all endpoints
- ✅ Authentication middleware
- ✅ Database operations
- ✅ Health checks
- ✅ Error handling

### CLI Components
- ✅ All CLI commands
- ✅ HTTP client functionality
- ✅ Output formatting
- ✅ Error scenarios

### Integration Tests
- ✅ Complete database lifecycle
- ✅ User management workflow
- ✅ SQL operations
- ✅ Authentication flows

## Running Specific Tests

### Single Package
```bash
go test -v ./internal/auth/
```

### Single Test Function
```bash
go test -v -run TestHashPassword ./internal/auth/
```

### With Race Detection
```bash
go test -race ./...
```

### Verbose Output
```bash
go test -v ./...
# or
task test-verbose
```

## Available Task Commands

### Testing Commands
- `task test` - Run all tests (unit + integration)
- `task test-unit` - Run unit tests with race detection
- `task test-quick` - Run tests without race detection (faster)
- `task test-verbose` - Run tests with verbose output
- `task test-coverage` - Run tests with coverage report
- `task test-integration` - Run integration tests (requires running server)
- `task test-server` - Start server and run integration tests automatically

### Development Commands
- `task build` - Build the application
- `task build-all` - Build server and CLI binaries to bin/ directory
- `task run` - Run the application
- `task run-server` - Run the server with all handlers
- `task run-race` - Run server with race detection
- `task fmt` - Format Go code
- `task lint` - Run linter (requires golangci-lint)
- `task deps` - Download and tidy dependencies
- `task clean` - Clean build artifacts and test files

## Continuous Integration

The test suite is designed to run in CI environments:

```bash
# CI test command with Task
task test-coverage

# Or using Go directly
go test -v -race -coverprofile=coverage.out ./...
go tool cover -func=coverage.out
```

## Test Utilities

### Mock HTTP Server
The CLI tests include a mock HTTP server that simulates the API responses for testing CLI functionality without requiring a running server.

### Test Helpers
- `setupTestManager()`: Creates isolated database manager for testing
- `setupTestServer()`: Creates test server instance
- `makeAuthenticatedRequest()`: Helper for integration test HTTP requests
- `waitForServer()`: Waits for server availability in integration tests

## Troubleshooting Tests

### Common Issues

1. **Port conflicts**: Ensure ports 8080, 8081, 9090 are available for integration tests
2. **File permissions**: Test directories need write permissions
3. **Race conditions**: Use `-race` flag to detect concurrency issues
4. **Cleanup**: Tests clean up automatically, but manual cleanup may be needed if tests are interrupted

### Debug Mode
```bash
# Run with verbose output and race detection
go test -v -race -count=1 ./...
```

### Test Data Inspection
```bash
# Keep test data for inspection (modify test to skip cleanup)
ls -la test_data/
```