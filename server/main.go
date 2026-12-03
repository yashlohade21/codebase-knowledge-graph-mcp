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
	"syscall"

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

	// Determine HTTP port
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

	go func() {
		log.Printf("HTTP server listening on :%s", port)
		if err := http.ListenAndServe(":"+port, mux); err != nil {
			log.Printf("HTTP server error: %v", err)
		}
	}()

	log.Printf("Codebase Knowledge Graph MCP server started (stdio + HTTP)")
	log.Printf("Database: %s", dbFile)

	// Read MCP requests from stdin
	stdinDone := make(chan struct{})
	go func() {
		defer close(stdinDone)
		scanner := bufio.NewScanner(os.Stdin)
		scanner.Buffer(make([]byte, 0, 1024*1024), 1024*1024)

		for scanner.Scan() {
			line := scanner.Bytes()
			if len(line) == 0 {
				continue
			}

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
		log.Println("stdin closed, HTTP server still running")
	}()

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
					"version": "0.2.0",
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

		resultJSON, _ := json.Marshal(result)
		return jsonRPCResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]interface{}{
				"content": []map[string]interface{}{
					{
						"type": "text",
						"text": string(resultJSON),
					},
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

func writeResponse(resp jsonRPCResponse) {
	data, err := json.Marshal(resp)
	if err != nil {
		log.Printf("Failed to marshal response: %v", err)
		return
	}
	fmt.Println(string(data))
}
