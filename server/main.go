package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/yashlohade21/codebase-knowledge-graph-mcp/server/graph"
	"github.com/yashlohade21/codebase-knowledge-graph-mcp/server/handlers"
	"github.com/yashlohade21/codebase-knowledge-graph-mcp/server/indexer"
)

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
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		dbURL = "postgresql://codegraph:codegraph@localhost:5432/codegraph"
	}

	ctx := context.Background()

	pool, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}
	defer pool.Close()

	if err := pool.Ping(ctx); err != nil {
		log.Fatalf("Failed to ping database: %v", err)
	}

	// Run migrations to ensure schema exists
	if err := graph.RunMigrations(ctx, pool); err != nil {
		log.Fatalf("Failed to run migrations: %v", err)
	}

	store := graph.NewPostgresStore(pool)
	handler := handlers.NewHandler(store)
	idxManager := indexer.NewManager(dbURL)

	log.SetOutput(os.Stderr)

	// Launch HTTP REST API server for web UI
	httpPort := os.Getenv("HTTP_PORT")
	if httpPort == "" {
		httpPort = "8080"
	}
	httpHandler := handlers.NewHTTPHandler(store, handler, idxManager)
	mux := http.NewServeMux()
	httpHandler.RegisterRoutes(mux)
	go func() {
		log.Printf("HTTP API server listening on :%s", httpPort)
		if err := http.ListenAndServe(":"+httpPort, mux); err != nil {
			log.Printf("HTTP server error: %v", err)
		}
	}()

	log.Println("Codebase Knowledge Graph MCP server started (stdio + HTTP)")

	// Read MCP requests from stdin in a goroutine.
	// When stdin closes (e.g. Docker without -i, or web-only mode),
	// the server stays alive serving HTTP.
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

	// Wait for SIGINT/SIGTERM to exit gracefully.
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
					"version": "0.1.0",
				},
			},
		}

	case "notifications/initialized":
		// No response needed for notifications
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
