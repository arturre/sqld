# SQLite Database Manager

A Go REST API for managing SQLite databases with user authentication.

## Features

- REST API for SQLite database management
- User authentication with admin/read-only roles
- SQLite-based configuration storage
- CRUD operations for databases and users
- Basic Auth authentication

## Setup

### Local Development
1. Install dependencies:
```bash
go mod tidy
```

2. Run the server:
```bash
go run cmd/server/main.go
```

3. Server runs on localhost:8080 (configurable in config.yaml)

### Using Task (Recommended)
```bash
# Install Task: https://taskfile.dev/installation/
task build         # Build the application
task build-all     # Build server and CLI binaries
task run           # Run the application
task run-server    # Run the server with all handlers
task test          # Run all tests
task test-unit     # Run unit tests only
task test-coverage # Run tests with coverage report
task clean         # Clean build artifacts
task fmt           # Format code
task deps          # Download dependencies
```

### Using Docker
```bash
# Build and run with Task
task docker-build
task docker-run

# Or manually
docker build -f docker/Dockerfile -t sqld:latest .
docker run -p 8080:8080 -p 8081:8081 -p 9090:9090 -v $(pwd)/data:/root/data sqld:latest
```

### Using Docker Compose (Easiest)
```bash
task compose-up    # Start the service
task compose-logs  # View logs
task compose-down  # Stop the service

# Or manually
docker-compose -f docker/docker-compose.yml up -d
docker-compose -f docker/docker-compose.yml logs -f
docker-compose -f docker/docker-compose.yml down
```

### Using Kubernetes (Helm)
```bash
# Install with Helm
task helm-install

# Or manually
helm install sqld helm/sqld

# Upgrade
helm upgrade sqld helm/sqld

# Uninstall
helm uninstall sqld
```

## API Endpoints

### Management API (Port 8080)

#### Authentication
- `POST /api/auth` - Authenticate user

#### Databases
- `GET /api/databases` - List all databases
- `POST /api/databases` - Create database
- `DELETE /api/databases/{name}` - Delete database

#### Users
- `GET /api/users` - List all users
- `POST /api/users` - Create user
- `PUT /api/users/{username}` - Update user
- `DELETE /api/users/{username}` - Delete user

### Database API (Port 8081)

#### Database Operations
- `POST /db/{database}/query` - Execute SELECT queries
- `POST /db/{database}/exec` - Execute INSERT/UPDATE/DELETE statements
- `POST /api/databases/{name}/freeze` - Freeze database (blocks all operations)
- `POST /api/databases/{name}/unfreeze` - Unfreeze database
- `POST /api/databases/{name}/dump` - Dump database to file (auto freeze/unfreeze)
- `POST /api/databases/{name}/restore` - Restore database from uploaded SQLite file
- `GET /api/databases/{name}/stats` - Get database statistics (size, tables, users)

### Metrics API (Port 9090)

#### Prometheus Metrics
- `GET /metrics` - Prometheus metrics endpoint

## Authentication

Use Basic Auth with superadmin credentials (admin:admin123) or user credentials.

## Configuration

Edit `config.yaml` to change server host:port and superadmin credentials.

## CLI Tool

Build and use the CLI tool:

```bash
# Build CLI
go build -o sqld-cli cmd/cli/main.go

# Login as superadmin
./sqld-cli login admin admin123

# Create database with dbadmin
./sqld-cli db create mydb dbadmin1 admin123

# List databases
./sqld-cli db list

# Freeze database
./sqld-cli db freeze mydb

# Dump database
./sqld-cli db dump mydb ./mydb-backup.db

# Restore database
./sqld-cli db restore mydb ./mydb-backup.db

# Get database status
./sqld-cli db status mydb

# Unfreeze database
./sqld-cli db unfreeze mydb

# Login as dbadmin
./sqld-cli login dbadmin1 admin123

# Create user
./sqld-cli user create user1 pass123 readonly mydb

# List users
./sqld-cli user list

# Delete user
./sqld-cli user delete user1
```

## API Examples

```bash
# Create database with dbadmin
curl -u admin:admin123 -X POST http://localhost:8080/api/databases \
  -H "Content-Type: application/json" \
  -d '{"name":"mydb","username":"dbadmin1","password":"admin123"}'

# Create user (as dbadmin)
curl -u dbadmin1:admin123 -X POST http://localhost:8080/api/users \
  -H "Content-Type: application/json" \
  -d '{"username":"user1","password":"pass123","role":"readonly","database":"mydb"}'

# Execute query on database
curl -u user1:pass123 -X POST http://localhost:8081/db/mydb/query \
  -H "Content-Type: application/json" \
  -d '{"query":"SELECT * FROM users"}'

# Execute statement on database
curl -u user1:pass123 -X POST http://localhost:8081/db/mydb/exec \
  -H "Content-Type: application/json" \
  -d '{"statement":"CREATE TABLE users (id INTEGER PRIMARY KEY, name TEXT)"}'
```