package upstream

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"sync"
	"time"
)

var ErrNotConnected = errors.New("upstream client is not connected")

type Client struct {
	cfg  Config
	conn net.Conn
	read *bufio.Reader

	mu      sync.Mutex
	writeMu sync.Mutex
}

func NewClient(cfg Config) (*Client, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return &Client{cfg: cfg}, nil
}

func (c *Client) Connect(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.conn != nil {
		return errors.New("upstream client is already connected")
	}

	dialer := net.Dialer{Timeout: c.cfg.DialTimeout}
	conn, err := dialer.DialContext(ctx, "tcp", c.cfg.Address)
	if err != nil {
		return fmt.Errorf("connect upstream: %w", err)
	}

	c.conn = conn
	c.read = bufio.NewReaderSize(conn, 4096)
	return nil
}

func (c *Client) Connected() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.conn != nil
}

func (c *Client) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.conn == nil {
		return nil
	}

	err := c.conn.Close()
	c.conn = nil
	c.read = nil
	return err
}

func (c *Client) Send(ctx context.Context, message any) error {
	data, err := json.Marshal(message)
	if err != nil {
		return fmt.Errorf("encode upstream message: %w", err)
	}
	if len(data) > c.cfg.MaxMessageSize {
		return errors.New("upstream message exceeds configured size limit")
	}

	c.writeMu.Lock()
	defer c.writeMu.Unlock()

	c.mu.Lock()
	conn := c.conn
	c.mu.Unlock()

	if conn == nil {
		return ErrNotConnected
	}

	deadline := time.Now().Add(c.cfg.WriteTimeout)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	if err := conn.SetWriteDeadline(deadline); err != nil {
		return err
	}

	data = append(data, '\n')
	for len(data) > 0 {
		n, err := conn.Write(data)
		if err != nil {
			return fmt.Errorf("write upstream message: %w", err)
		}
		if n == 0 {
			return errors.New("upstream connection made no write progress")
		}
		data = data[n:]
	}
	return nil
}

func (c *Client) Read(ctx context.Context) (json.RawMessage, error) {
	c.mu.Lock()
	conn := c.conn
	reader := c.read
	c.mu.Unlock()

	if conn == nil || reader == nil {
		return nil, ErrNotConnected
	}

	deadline := time.Now().Add(c.cfg.ReadTimeout)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	if err := conn.SetReadDeadline(deadline); err != nil {
		return nil, err
	}

	var data []byte
	for {
		part, readErr := reader.ReadSlice('\n')

		if len(data)+len(part) > c.cfg.MaxMessageSize+1 {
			return nil, errors.New("upstream message exceeds configured size limit")
		}

		data = append(data, part...)

		if readErr == nil {
			break
		}
		if errors.Is(readErr, bufio.ErrBufferFull) {
			continue
		}
		return nil, fmt.Errorf("read upstream message: %w", readErr)
	}

	data = data[:len(data)-1]
	if len(data) == 0 {
		return nil, errors.New("upstream sent an empty message")
	}
	if !json.Valid(data) {
		return nil, errors.New("upstream sent invalid JSON")
	}

	return append(json.RawMessage(nil), data...), nil
}
