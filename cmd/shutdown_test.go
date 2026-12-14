package main

import (
	"context"
	"io"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestRunServers_GracefulShutdown(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)

	started := make(chan struct{})
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		time.Sleep(300 * time.Millisecond)
		_, _ = io.WriteString(w, "done")
	})

	srv := newHTTPServer(ln.Addr().String(), handler)
	l := listener{name: "test", srv: srv, listen: func(s *http.Server) error { return s.Serve(ln) }}

	ctx, cancel := context.WithCancel(context.Background())
	runErr := make(chan error, 1)
	go func() { runErr <- runServers(ctx, 5*time.Second, l) }()

	type result struct {
		body string
		err  error
	}
	res := make(chan result, 1)
	go func() {
		resp, err := http.Get("http://" + ln.Addr().String())
		if err != nil {
			res <- result{err: err}
			return
		}
		defer func() { _ = resp.Body.Close() }()
		b, err := io.ReadAll(resp.Body)
		res <- result{body: string(b), err: err}
	}()

	<-started
	cancel()

	r := <-res
	require.NoError(t, r.err, "the running request must finish")
	require.Equal(t, "done", r.body)
	require.NoError(t, <-runErr)
}

func TestRunServers_ListenError(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer func() { _ = ln.Close() }()

	// the address is in use, so listening fails
	l := listener{name: "test", srv: newHTTPServer(ln.Addr().String(), http.NewServeMux()), listen: (*http.Server).ListenAndServe}

	err = runServers(context.Background(), time.Second, l)
	require.ErrorContains(t, err, "failed to listen on")
}

// TestRunServers_HangingRequest checks that a hanging request doesn't cut off other running requests,
// neither on the same listener nor on another one, and that no listener accepts new ones meanwhile.
func TestRunServers_HangingRequest(t *testing.T) {
	started := make(chan struct{}, 3)
	release := make(chan struct{})
	defer close(release)

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started <- struct{}{}
		if r.URL.Path == "/hang" {
			<-release
			return
		}
		time.Sleep(300 * time.Millisecond)
		_, _ = io.WriteString(w, "done")
	})

	newListener := func(name string) (listener, string) {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		require.NoError(t, err)

		return listener{
			name:   name,
			srv:    newHTTPServer(ln.Addr().String(), handler),
			listen: func(s *http.Server) error { return s.Serve(ln) },
		}, "http://" + ln.Addr().String()
	}
	first, firstURL := newListener("first")
	second, secondURL := newListener("second")

	ctx, cancel := context.WithCancel(context.Background())
	runErr := make(chan error, 1)
	go func() { runErr <- runServers(ctx, time.Second, first, second) }()

	get := func(url string) chan error {
		res := make(chan error, 1)
		go func() {
			resp, err := http.Get(url)
			if err == nil {
				_, err = io.ReadAll(resp.Body)
				_ = resp.Body.Close()
			}
			res <- err
		}()
		return res
	}
	get(firstURL + "/hang")
	sameListener := get(firstURL + "/work")
	otherListener := get(secondURL + "/work")

	for range 3 {
		<-started
	}
	cancel()

	for _, l := range []listener{first, second} {
		require.Eventually(t, func() bool {
			conn, err := net.Dial("tcp", l.srv.Addr)
			if err == nil {
				_ = conn.Close()
			}
			return err != nil
		}, 500*time.Millisecond, 10*time.Millisecond, "the %s listener must not accept new connections", l.name)
	}

	require.NoError(t, <-sameListener, "the request on the same listener must finish")
	require.NoError(t, <-otherListener, "the request on the other listener must finish")

	err := <-runErr
	require.ErrorContains(t, err, "failed to shut down first server")
	require.NotContains(t, err.Error(), "second server")
}
