package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/gorilla/mux"
	log "github.com/sirupsen/logrus"
	"github.com/spf13/viper"

	"github.com/nimbolus/terraform-backend/pkg/auth"
	"github.com/nimbolus/terraform-backend/pkg/server"
	"github.com/nimbolus/terraform-backend/pkg/version"
)

func main() {
	viper.AutomaticEnv()
	viper.SetDefault("log_level", "info")

	level, err := log.ParseLevel(viper.GetString("log_level"))
	if err != nil {
		log.Fatalf("failed to set log level: %v", err)
	}
	log.Infof("set log level to %s", level.String())
	log.SetLevel(level)
	log.Infof("terraform-backend %s", version.Get())

	if len(os.Args) > 1 {
		os.Exit(runCommand(os.Args[1:]))
	}

	tlsKey := viper.GetString("tls_key")
	tlsCert := viper.GetString("tls_cert")
	useTLS, err := tlsEnabled(tlsKey, tlsCert)
	if err != nil {
		log.Fatal(err.Error())
	}

	store, err := server.GetStorage()
	if err != nil {
		log.Fatal(err.Error())
	}
	log.Infof("initialized %s storage backend", store.GetName())

	locker, err := server.GetLocker()
	if err != nil {
		log.Fatal(err.Error())
	}
	log.Infof("initialized %s lock backend", locker.GetName())

	kms, err := server.GetKMS()
	if err != nil {
		log.Fatal(err.Error())
	}
	log.Infof("initialized %s KMS backend", kms.GetName())

	if err := auth.CheckConfig(); err != nil {
		log.Fatalf("invalid auth config: %v", err)
	}

	viper.SetDefault("listen_addr", ":8080")
	addr := viper.GetString("listen_addr")

	viper.SetDefault("metrics_listen_addr", ":8081")
	metricsAddr := viper.GetString("metrics_listen_addr")

	r := mux.NewRouter().StrictSlash(true)
	r.HandleFunc("/state/{project}/{name}", server.StateHandler(store, locker, kms))
	r.HandleFunc("/health", server.HealthHandler)

	// viper.GetDuration would turn an invalid value into 0, which cuts off running requests
	viper.SetDefault("shutdown_timeout", "25s")
	shutdownTimeout, err := time.ParseDuration(viper.GetString("shutdown_timeout"))
	if err != nil {
		log.Fatalf("failed to parse SHUTDOWN_TIMEOUT: %v", err)
	}

	var servers []listener

	if viper.GetString("listen_addr") != viper.GetString("metrics_listen_addr") {
		metricsRouter := mux.NewRouter().StrictSlash(true)
		metricsRouter.HandleFunc("/metrics", server.MetricsHandler)

		log.Printf("listening on %s for metrics", metricsAddr)
		servers = append(servers, listener{
			name:   "metrics",
			srv:    newHTTPServer(metricsAddr, metricsRouter),
			listen: (*http.Server).ListenAndServe,
		})
	} else {
		log.Printf("exposing metrics on default endpoint on %s", addr)
		r.HandleFunc("/metrics", server.MetricsHandler)
	}

	server.RecordMetrics(store, locker, kms)

	mainServer := listener{name: "main", srv: newHTTPServer(addr, r), listen: (*http.Server).ListenAndServe}
	if useTLS {
		log.Printf("listening on %s with tls", addr)
		mainServer.listen = func(s *http.Server) error { return s.ListenAndServeTLS(tlsCert, tlsKey) }
	} else {
		log.Warnf("listening on %s without tls", addr)
	}
	servers = append(servers, mainServer)

	// stop on SIGINT (Ctrl+C) and SIGTERM (docker stop, Kubernetes)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	// a second signal stops the server immediately
	context.AfterFunc(ctx, stop)

	if err := runServers(ctx, shutdownTimeout, servers...); err != nil {
		log.Fatal(err.Error())
	}
	log.Info("server stopped")
}

type listener struct {
	name   string
	srv    *http.Server
	listen func(*http.Server) error
}

// runServers runs the servers until ctx is canceled or one of them fails. Then it shuts down all
// servers, which lets running requests finish for up to timeout. Interrupting a state write could
// otherwise leave a lock behind, or a client that doesn't know whether its state was saved.
func runServers(ctx context.Context, timeout time.Duration, servers ...listener) error {
	errCh := make(chan error, len(servers))
	for _, l := range servers {
		go func() {
			if err := l.listen(l.srv); err != nil && !errors.Is(err, http.ErrServerClosed) {
				errCh <- fmt.Errorf("failed to listen on %s for %s: %w", l.srv.Addr, l.name, err)
			}
		}()
	}

	var runErr error
	select {
	case <-ctx.Done():
		log.Infof("shutting down, waiting up to %s for running requests", timeout)
	case runErr = <-errCh:
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	// in parallel, so that all listeners stop accepting requests right away, even if a request on one of them hangs
	errs := make([]error, len(servers))
	var wg sync.WaitGroup
	for i, l := range servers {
		wg.Go(func() {
			if err := l.srv.Shutdown(shutdownCtx); err != nil {
				errs[i] = fmt.Errorf("failed to shut down %s server: %w", l.name, err)
			}
		})
	}
	wg.Wait()

	return errors.Join(append(errs, runErr)...)
}

// tlsEnabled reports whether the server listens with TLS. Setting only one of TLS_KEY and TLS_CERT
// is an error, so that a typo or a missing secret doesn't silently fall back to plain HTTP.
func tlsEnabled(key, cert string) (bool, error) {
	switch {
	case key != "" && cert != "":
		return true, nil
	case key != "":
		return false, fmt.Errorf("TLS_KEY is set, but TLS_CERT is not: set both to listen with TLS, or neither to listen without")
	case cert != "":
		return false, fmt.Errorf("TLS_CERT is set, but TLS_KEY is not: set both to listen with TLS, or neither to listen without")
	default:
		return false, nil
	}
}

// newHTTPServer returns a server with timeouts, so that slow or idle clients can't hold connections open indefinitely.
// The read and write timeouts are generous to allow transferring large state files.
func newHTTPServer(addr string, handler http.Handler) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       5 * time.Minute,
		WriteTimeout:      5 * time.Minute,
		IdleTimeout:       2 * time.Minute,
	}
}

// runCommand runs a command instead of the server and returns its exit code. Errors exit with 2.
func runCommand(args []string) int {
	switch args[0] {
	case "check-migration":
		return checkMigration()
	default:
		log.Errorf("unknown command %q, the only command is check-migration", args[0])
		return 2
	}
}

// checkMigration lists the states that are still stored with a legacy ID. It exits with 1 if there are any.
// TODO: remove in 1.0.0, together with the migration of legacy states.
func checkMigration() int {
	store, err := server.GetStorage()
	if err != nil {
		log.Error(err.Error())
		return 2
	}

	legacy, err := server.CheckMigration(store, os.Stdout)
	if err != nil {
		log.Error(err.Error())
		return 2
	}

	if legacy > 0 {
		return 1
	}

	return 0
}
