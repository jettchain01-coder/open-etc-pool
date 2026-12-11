package upstream

import (
	"errors"
	"net"
	"strings"
	"time"
)

type Config struct {
	Address        string
	Username       string
	Password       string
	DialTimeout    time.Duration
	ReadTimeout    time.Duration
	WriteTimeout   time.Duration
	MaxMessageSize int
}

func (c Config) Validate() error {
	if strings.TrimSpace(c.Address) == "" {
		return errors.New("upstream address is required")
	}

	host, port, err := net.SplitHostPort(c.Address)
	if err != nil || strings.TrimSpace(host) == "" || strings.TrimSpace(port) == "" {
		return errors.New("upstream address must be host:port")
	}

	if c.DialTimeout <= 0 || c.ReadTimeout <= 0 || c.WriteTimeout <= 0 {
		return errors.New("upstream timeouts must be positive")
	}

	if c.MaxMessageSize < 1 || c.MaxMessageSize > 1024*1024 {
		return errors.New("maximum message size must be between 1 byte and 1 MiB")
	}

	if strings.ContainsAny(c.Username, "\r\n") || strings.ContainsAny(c.Password, "\r\n") {
		return errors.New("upstream credentials must not contain line breaks")
	}

	return nil
}
