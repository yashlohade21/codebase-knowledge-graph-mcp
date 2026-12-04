package main

import (
	"bufio"
	"context"
	"database/sql"
	"embed"
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/fsnotify/fsnotify"
	_ "modernc.org/sqlite"

	"github.com/yashlohade21/codebase-knowledge-graph-mcp/server/graph"
	"github.com/yashlohade21/codebase-knowledge-graph-mcp/server/handlers"
	"github.com/yashlohade21/codebase-knowledge-graph-mcp/server/indexer"
)

//go:embed all:web/out
var webFS embed.FS

// JSON-RPC types
type jsonRPCRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      interface{}     `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type jsonRPCResponse struct {
	JSONRPC string      `json:"jsonrpc"`
	ID      interface{} `json:"id"`
	Result  interface{} `json:"result,omitempty"`
	Error   *rpcError   `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func main() {
	dbPath := flag.String("db", "", "Path to SQLite database (default: .codegraph/graph.db)")
	httpPort := flag.String("port", "", "HTTP port (default: 8080)")
	watchMode := flag.Bool("watch", false, "Watch indexed directory for changes and re-index automatically")
	watchDir := flag.String("dir", "", "Directory to watch (required when --watch is set)")
	flag.Parse()

	// Determine DB path
	dbFile := *dbPath
	if dbFile == "" {
		dbFile = os.Getenv("CODEGRAPH_DB")
	}
	if dbFile == "" {
		dir := ".codegraph"
		if err := os.MkdirAll(dir, 0755); err != nil {
			log.Fatalf("Failed to create .codegraph directory: %v", err)
		}
		dbFile = filepath.Join(dir, "graph.db")
	}

	// Determine HTTP host and port
	host := os.Getenv("HTTP_HOST")
	if host == "" {
		host = "127.0.0.1"
	}
	port := *httpPort
	if port == "" {
		port = os.Getenv("HTTP_PORT")
	}
	if port == "" {
		port = "8080"
	}

	// Open SQLite with WAL mode
	db, err := sql.Open("sqlite", dbFile+"?_pragma=journal_mode(WAL)&_pragma=foreign_keys(ON)")
	if err != nil {
		log.Fatalf("Failed to open database: %v", err)
	}
	defer db.Close()

	// Verify connection
	if err := db.Ping(); err != nil {
		log.Fatalf("Failed to ping database: %v", err)
	}

	ctx := context.Background()

	// Run migrations
	if err := graph.RunMigrations(ctx, db); err != nil {
		log.Fatalf("Failed to run migrations: %v", err)
	}

	store := graph.NewSQLiteStore(db)
	handler := handlers.NewHandler(store)
	idxManager := indexer.NewManager(db)

	log.SetOutput(os.Stderr)

	// Set up HTTP server with API routes and embedded static files
	httpHandler := handlers.NewHTTPHandler(store, handler, idxManager)
	mux := http.NewServeMux()
	httpHandler.RegisterRoutes(mux)

	// Serve embedded web UI for non-API routes
	webSubFS, err := fs.Sub(webFS, "web/out")
	if err != nil {
		log.Printf("Warning: embedded web UI not available: %v", err)
	} else {
		fileServer := http.FileServer(http.FS(webSubFS))
		mux.Handle("/", fileServer)
	}

	listenAddr := host + ":" + port
	go func() {
		log.Printf("HTTP server listening on %s", listenAddr)
		if err := http.ListenAndServe(listenAddr, mux); err != nil {
			log.Printf("HTTP server error: %v", err)
		}
	}()

	log.Printf("Codebase Knowledge Graph MCP server started (stdio + HTTP)")
	log.Printf("Database: %s", dbFile)

	// Read MCP requests from stdin
	stdinDone := make(chan struct{})
	var gotMCPRequest bool
	go func() {
		defer close(stdinDone)
		scanner := bufio.NewScanner(os.Stdin)
		scanner.Buffer(make([]byte, 0, 1024*1024), 1024*1024)

		for scanner.Scan() {
			line := scanner.Bytes()
			if len(line) == 0 {
				continue
			}

			gotMCPRequest = true

			var req jsonRPCRequest
			if err := json.Unmarshal(line, &req); err != nil {
				writeResponse(jsonRPCResponse{
					JSONRPC: "2.0",
					ID:      nil,
					Error:   &rpcError{Code: -32700, Message: "Parse error"},
				})
				continue
			}

			resp := handleRequest(ctx, handler, req)
			writeResponse(resp)
		}

		if err := scanner.Err(); err != nil {
			log.Printf("stdin read error: %v", err)
		}
		if gotMCPRequest {
			log.Println("MCP client disconnected (stdin closed), shutting down")
			os.Exit(0)
		}
		log.Println("stdin closed, HTTP server still running")
	}()

	// Start file watcher if enabled
	if *watchMode {
		dir := *watchDir
		if dir == "" {
			log.Fatal("--dir is required when --watch is set")
		}
		absDir, err := filepath.Abs(dir)
		if err != nil {
			log.Fatalf("Failed to resolve watch directory: %v", err)
		}
		go watchAndReindex(ctx, db, absDir)
	}

	// Wait for SIGINT/SIGTERM
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	<-sigCh
	log.Println("Shutting down")
}

func handleRequest(ctx context.Context, handler *handlers.Handler, req jsonRPCRequest) jsonRPCResponse {
	switch req.Method {
	case "initialize":
		return jsonRPCResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]interface{}{
				"protocolVersion": "2024-11-05",
				"capabilities": map[string]interface{}{
					"tools": map[string]interface{}{},
				},
				"serverInfo": map[string]interface{}{
					"name":    "codebase-knowledge-graph",
					"version": "0.3.0",
				},
			},
		}

	case "notifications/initialized":
		return jsonRPCResponse{JSONRPC: "2.0", ID: req.ID, Result: map[string]interface{}{}}

	case "tools/list":
		tools := handler.Tools()
		return jsonRPCResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]interface{}{
				"tools": tools,
			},
		}

	case "tools/call":
		var params struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &params); err != nil {
			return jsonRPCResponse{
				JSONRPC: "2.0",
				ID:      req.ID,
				Error:   &rpcError{Code: -32602, Message: fmt.Sprintf("Invalid params: %v", err)},
			}
		}

		result, err := handler.CallTool(ctx, params.Name, params.Arguments)
		if err != nil {
			return jsonRPCResponse{
				JSONRPC: "2.0",
				ID:      req.ID,
				Result: map[string]interface{}{
					"content": []map[string]interface{}{
						{
							"type": "text",
							"text": fmt.Sprintf("Error: %v", err),
						},
					},
					"isError": true,
				},
			}
		}

		toolResult, ok := result.(handlers.ToolResult)
		if !ok {
			// Fallback for non-ToolResult responses
			resultJSON, _ := json.Marshal(result)
			return jsonRPCResponse{
				JSONRPC: "2.0",
				ID:      req.ID,
				Result: map[string]interface{}{
					"content": []map[string]interface{}{
						{"type": "text", "text": string(resultJSON)},
					},
				},
			}
		}
		dataJSON, _ := json.Marshal(toolResult.Data)
		return jsonRPCResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]interface{}{
				"content": []map[string]interface{}{
					{"type": "text", "text": toolResult.Summary},
					{"type": "text", "text": string(dataJSON)},
				},
			},
		}

	default:
		return jsonRPCResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Error:   &rpcError{Code: -32601, Message: fmt.Sprintf("Method not found: %s", req.Method)},
		}
	}
}

// watchAndReindex watches a directory for file changes and re-indexes changed files.
func watchAndReindex(ctx context.Context, db *sql.DB, rootDir string) {
	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		log.Printf("Failed to create file watcher: %v", err)
		return
	}
	defer watcher.Close()

	ignoreDirs := map[string]bool{
		"node_modules": true, "__pycache__": true, "target": true,
		"dist": true, "build": true, ".git": true, "venv": true,
		".venv": true, ".next": true, ".tox": true, "vendor": true,
		"out": true, ".codegraph": true,
	}

	// Walk and add all directories
	filepath.Walk(rootDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		if info.IsDir() {
			name := info.Name()
			if strings.HasPrefix(name, ".") && name != "." && path != rootDir {
				return filepath.SkipDir
			}
			if ignoreDirs[name] {
				return filepath.SkipDir
			}
			if watchErr := watcher.Add(path); watchErr != nil {
				log.Printf("Watch add error: %s: %v", path, watchErr)
			}
			return nil
		}
		return nil
	})

	log.Printf("File watcher started on %s", rootDir)

	var mu sync.Mutex
	pending := make(map[string]bool)
	var timer *time.Timer

	for {
		select {
		case event, ok := <-watcher.Events:
			if !ok {
				return
			}
			if event.Op&(fsnotify.Create|fsnotify.Write|fsnotify.Remove) == 0 {
				continue
			}

			// Add new directories to watcher
			if event.Op&fsnotify.Create != 0 {
				if info, err := os.Stat(event.Name); err == nil && info.IsDir() {
					name := info.Name()
					if !strings.HasPrefix(name, ".") && !ignoreDirs[name] {
						watcher.Add(event.Name)
					}
					continue
				}
			}

			mu.Lock()
			pending[event.Name] = true
			if timer != nil {
				timer.Stop()
			}
			timer = time.AfterFunc(500*time.Millisecond, func() {
				mu.Lock()
				files := make([]string, 0, len(pending))
				for f := range pending {
					files = append(files, f)
				}
				pending = make(map[string]bool)
				mu.Unlock()

				for _, f := range files {
					if err := indexer.IndexFile(ctx, db, rootDir, f); err != nil {
						log.Printf("Re-index error: %s: %v", f, err)
					} else {
						log.Printf("Re-indexed: %s", f)
					}
				}
			})
			mu.Unlock()

		case err, ok := <-watcher.Errors:
			if !ok {
				return
			}
			log.Printf("Watcher error: %v", err)
		}
	}
}

func writeResponse(resp jsonRPCResponse) {
	data, err := json.Marshal(resp)
	if err != nil {
		log.Printf("Failed to marshal response: %v", err)
		return
	}
	fmt.Println(string(data))
}
