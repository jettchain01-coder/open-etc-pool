package upstream

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"
)

func testClientConfig(address string) Config {
	return Config{
		Address:        address,
		DialTimeout:    2 * time.Second,
		ReadTimeout:    2 * time.Second,
		WriteTimeout:   2 * time.Second,
		MaxMessageSize: 64 * 1024,
	}
}

func TestClientSendAndRead(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()

	serverErr := make(chan error, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			serverErr <- err
			return
		}
		defer conn.Close()

		buf := make([]byte, 4096)
		n, err := conn.Read(buf)
		if err != nil {
			serverErr <- err
			return
		}
		if !strings.Contains(string(buf[:n]), `"method":"test"`) {
			serverErr <- fmt.Errorf("unexpected request: %s", buf[:n])
			return
		}

		_, err = conn.Write([]byte("{\"id\":1,\"result\":\"ok\"}\n"))
		serverErr <- err
	}()

	client, err := NewClient(testClientConfig(listener.Addr().String()))
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()

	ctx := context.Background()
	if err := client.Connect(ctx); err != nil {
		t.Fatal(err)
	}

	if err := client.Send(ctx, map[string]any{
		"id": 1, "method": "test", "params": []any{},
	}); err != nil {
		t.Fatal(err)
	}

	message, err := client.Read(ctx)
	if err != nil {
		t.Fatal(err)
	}

	var response map[string]any
	if err := json.Unmarshal(message, &response); err != nil {
		t.Fatal(err)
	}
	if response["result"] != "ok" {
		t.Fatalf("unexpected response: %s", message)
	}

	if err := <-serverErr; err != nil {
		t.Fatal(err)
	}
}

func TestClientRejectsOversizedOutgoingMessage(t *testing.T) {
	cfg := testClientConfig("127.0.0.1:1")
	cfg.MaxMessageSize = 32

	client, err := NewClient(cfg)
	if err != nil {
		t.Fatal(err)
	}

	err = client.Send(context.Background(), map[string]string{
		"data": strings.Repeat("x", 100),
	})
	if err == nil {
		t.Fatal("expected oversized message to be rejected")
	}
}

func TestClientRejectsInvalidJSON(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()

	go func() {
		conn, err := listener.Accept()
		if err == nil {
			defer conn.Close()
			_, _ = conn.Write([]byte("not-json\n"))
		}
	}()

	client, err := NewClient(testClientConfig(listener.Addr().String()))
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()

	if err := client.Connect(context.Background()); err != nil {
		t.Fatal(err)
	}

	if _, err := client.Read(context.Background()); err == nil {
		t.Fatal("expected invalid JSON to be rejected")
	}
}

func TestClientReadsLargeMessage(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()

	payload := `{"result":"` + strings.Repeat("x", 8192) + `"}` + "\n"

	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		_, _ = conn.Write([]byte(payload))
	}()

	cfg := testClientConfig(listener.Addr().String())
	cfg.MaxMessageSize = 16 * 1024

	client, err := NewClient(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()

	if err := client.Connect(context.Background()); err != nil {
		t.Fatal(err)
	}

	message, err := client.Read(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(message) < 8192 {
		t.Fatalf("message was truncated: received %d bytes", len(message))
	}
	if !json.Valid(message) {
		t.Fatal("received message is not valid JSON")
	}
}
