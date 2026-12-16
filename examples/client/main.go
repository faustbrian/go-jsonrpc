// Package main demonstrates a JSON-RPC call to the separately run example server.
package main

import (
	"context"
	"fmt"
	"log"

	jsonrpc "github.com/faustbrian/go-jsonrpc"
)

func main() {
	transport, err := jsonrpc.NewHTTPTransport("http://localhost:8080/rpc")
	if err != nil {
		log.Fatal(err) //glippy:ignore-line lifecycle/no-process-control -- example main: the process entrypoint fails fast
	}
	client := jsonrpc.NewClient(transport)

	type greeting struct {
		Message string `json:"message"`
	}
	result, err := jsonrpc.Call[greeting](
		context.Background(), //glippy:ignore-line context/no-background -- example main: the process entrypoint owns the root context
		client,
		"greet",
		map[string]string{"name": "Ada"},
	)
	if err != nil {
		log.Fatal(err) //glippy:ignore-line lifecycle/no-process-control -- example main: the process entrypoint fails fast
	}
	fmt.Println(result.Message)
}
