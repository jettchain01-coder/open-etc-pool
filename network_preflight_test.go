package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/etclabscore/open-etc-pool/proxy"
)

func pfServer(chain string, good bool) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			Method string `json:"method"`
		}
		if json.NewDecoder(r.Body).Decode(&q) != nil {
			http.Error(w, "bad request", 400)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch q.Method {
		case "eth_chainId":
			fmt.Fprintf(w, `{"jsonrpc":"2.0","id":0,"result":%q}`, chain)
		case "eth_getWork":
			if good {
				fmt.Fprint(w, `{"jsonrpc":"2.0","id":0,"result":["0x1111111111111111111111111111111111111111111111111111111111111111","0x2222222222222222222222222222222222222222222222222222222222222222","0x3333333333333333333333333333333333333333333333333333333333333333"]}`)
			} else {
				fmt.Fprint(w, `{"jsonrpc":"2.0","id":0,"result":[]}`)
			}
		case "eth_getBlockByNumber":
			fmt.Fprint(w, `{"jsonrpc":"2.0","id":0,"result":{"number":"0x1","difficulty":"0x2"}}`)
		default:
			http.Error(w, "unexpected method", 500)
		}
	}))
}

func pfConfig(t *testing.T, c proxy.Config) {
	t.Helper()
	old := cfg
	cfg = c
	t.Cleanup(func() { cfg = old })
}

func TestNetworkPreflight(t *testing.T) {
	t.Run("backup healthy", func(t *testing.T) {
		dead := httptest.NewServer(http.NotFoundHandler())
		deadURL := dead.URL
		dead.Close()
		backup := pfServer("0x3d", true)
		defer backup.Close()
		pfConfig(t, proxy.Config{
			Network: "classic", Proxy: proxy.Proxy{Enabled: true},
			Upstream: []proxy.Upstream{
				{Name: "primary", Url: deadURL, Timeout: "2s"},
				{Name: "backup", Url: backup.URL, Timeout: "2s"},
			},
		})
		if err := verifyConfiguredNetworks(); err != nil {
			t.Fatalf("backup rejected: %v", err)
		}
	})

	t.Run("wrong chain rejected", func(t *testing.T) {
		s := pfServer("0x1", true)
		defer s.Close()
		pfConfig(t, proxy.Config{
			Network: "classic", Proxy: proxy.Proxy{Enabled: true},
			Upstream: []proxy.Upstream{{Name: "wrong", Url: s.URL, Timeout: "2s"}},
		})
		if verifyConfiguredNetworks() == nil {
			t.Fatal("wrong chain accepted")
		}
	})

	t.Run("no work rejected", func(t *testing.T) {
		s := pfServer("0x3d", false)
		defer s.Close()
		pfConfig(t, proxy.Config{
			Network: "classic", Proxy: proxy.Proxy{Enabled: true},
			Upstream: []proxy.Upstream{{Name: "no-work", Url: s.URL, Timeout: "2s"}},
		})
		if verifyConfiguredNetworks() == nil {
			t.Fatal("upstream without mining work accepted")
		}
	})

	t.Run("disabled proxy", func(t *testing.T) {
		pfConfig(t, proxy.Config{Network: "classic"})
		if err := verifyConfiguredNetworks(); err != nil {
			t.Fatalf("disabled proxy: %v", err)
		}
	})
}
