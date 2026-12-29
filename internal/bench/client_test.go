package bench

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestProviderResponseHandling(t *testing.T) {
	const key = "synthetic-credential"
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch strings.Split(r.URL.Path, "/")[1] {
		case "rate":
			if calls.Add(1) == 1 {
				w.WriteHeader(429)
				return
			}
			fmt.Fprint(w, `{"choices":[{"message":{"content":"ok"}}]}`)
		case "auth":
			http.Error(w, key, 401)
		case "redirect":
			http.Redirect(w, r, "/leak", 307)
		case "leak":
			t.Error("followed a redirect with credentials")
		case "reflection":
			fmt.Fprintf(w, `{"id":%q,"choices":[{"message":{"content":"ok"}}]}`, key)
		case "invalid":
			fmt.Fprint(w, "{")
		case "slow":
			time.Sleep(100 * time.Millisecond)
		}
	}))
	defer srv.Close()
	client := func(route string, timeout float64) *client {
		return newClient(endpoint{Name: "mock", URL: srv.URL + "/" + route, key: key}, Config{Retries: 1, Timeout: timeout})
	}
	ctx := context.Background()
	g, err := client("rate", 4).generate(ctx, "request")
	if err != nil || g.Text != "ok" || calls.Load() != 2 {
		t.Fatalf("rate limit: %v %+v", err, g)
	}
	for _, route := range []string{"auth", "redirect", "reflection", "invalid", "slow"} {
		timeout := 2.0
		if route == "slow" {
			timeout = 0.02
		}
		result, e := client(route, timeout).generate(ctx, "request")
		if result.Ok || e == nil && result.Error == "" || strings.Contains(fmt.Sprint(e, result.Error), key) {
			t.Errorf("%s not handled safely", route)
		}
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := client("rate", 1).generate(cancelled, "request"); !errors.Is(err, context.Canceled) || calls.Load() != 2 {
		t.Fatal("cancelled operation issued a request")
	}
}

func TestAuthenticatedRequestsNeverProxied(t *testing.T) {
	for _, address := range []string{"http://LOCALHOST:1234/v1", "HTTP://LOCALHOST:1234/v1", "http://127.0.0.1/v1", "https://api.example.org/v1"} {
		client := newClient(endpoint{URL: address, key: "synthetic"}, Config{})
		if tr, ok := client.http.Transport.(*http.Transport); !ok || tr.Proxy != nil {
			t.Errorf("%s may expose credentials to a proxy", address)
		}
	}
}
