// Package main demonstrates a JSON-RPC HTTP server with caller-owned timeouts.
package main

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"time"

	jsonrpc "github.com/faustbrian/go-jsonrpc"
)

func main() {
	registry := jsonrpc.NewRegistry()
	if err := registry.Register("greet", greet); err != nil {
		log.Fatal(err) //glippy:ignore-line lifecycle/no-process-control -- example main: the process entrypoint fails fast
	}

	handler := jsonrpc.NewHTTPHandler(jsonrpc.NewDispatcher(registry))
	server := &http.Server{
		Addr:              ":8080",
		Handler:           http.StripPrefix("/rpc", handler),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	log.Println("JSON-RPC listening on http://localhost:8080/rpc")
	log.Fatal(server.ListenAndServe()) //glippy:ignore-line lifecycle/no-process-control -- example main: the process entrypoint fails fast
}

func greet(_ context.Context, raw json.RawMessage) (any, error) {
	params, rpcErr := jsonrpc.DecodeParams[struct {
		Name string `json:"name"`
	}](raw)
	if rpcErr != nil || params.Name == "" {
		return nil, jsonrpc.InvalidParams()
	}
	return map[string]string{"message": "Hello " + params.Name}, nil
}
