package main

import (
	"context"
	"embed"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"oc-lite/internal/api"
	"oc-lite/internal/demo"
	"oc-lite/internal/kube"
)

//go:embed web/*
var embeddedWeb embed.FS

func main() {
	addr := flag.String("addr", "127.0.0.1:8088", "HTTP listen address (default loopback only)")
	kubeconfigPath := flag.String("kubeconfig", "", "Optional path to kubeconfig file")
	demoFlag := flag.Bool("demo", false, "Start with a built-in mock OpenShift cluster for local preview")
	devMode := flag.Bool("dev", false, "Serve frontend assets directly from ./web on disk")
	flag.Parse()

	demoEnabled := *demoFlag || strings.EqualFold(os.Getenv("OC_LITE_DEMO"), "1") || strings.EqualFold(os.Getenv("OC_LITE_DEMO"), "true")

	if host, _, err := net.SplitHostPort(*addr); err == nil {
		if host != "127.0.0.1" && host != "localhost" && host != "::1" {
			log.Printf("WARNING: binding to non-loopback address %q; ensure network access is restricted!", *addr)
		}
	}

	mgr := kube.NewManager(*kubeconfigPath)

	var demoEnv *demo.Environment
	if demoEnabled {
		demoEnv = demo.Setup(mgr)
		defer demoEnv.Close()
	}

	var webFS fs.FS
	if *devMode {
		webFS = os.DirFS("web")
		log.Println("Serving frontend from ./web (--dev)")
	} else {
		sub, err := fs.Sub(embeddedWeb, "web")
		if err != nil {
			log.Fatalf("load embedded web assets: %v", err)
		}
		webFS = sub
	}

	srv := api.NewServer(mgr, webFS, demoEnabled)
	httpSrv := &http.Server{
		Addr:              *addr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 30 * time.Second,
		IdleTimeout:       120 * time.Second,
		WriteTimeout:      0,
	}

	snap := mgr.Snapshot()
	fmt.Println("====================================================")
	fmt.Printf("  OC-Lite — OpenShift & Kubernetes Operational UI\n")
	fmt.Printf("  URL        : http://%s\n", *addr)
	fmt.Printf("  Contexts   : %d loaded", len(snap.Contexts))
	if snap.CurrentContext != "" {
		fmt.Printf(" (active: %s)", snap.CurrentContext)
	}
	fmt.Println()
	if demoEnabled {
		fmt.Printf("  Mode       : DEMO (mock OpenShift 4.16 clusters active)\n")
	} else if len(snap.LoadedPaths) > 0 {
		fmt.Printf("  Kubeconfig : %s (read-only)\n", strings.Join(snap.LoadedPaths, ", "))
	} else {
		fmt.Printf("  Kubeconfig : none found (run `oc login` or use `+ OC Token` in UI)\n")
	}
	fmt.Println("====================================================")

	errCh := make(chan error, 1)
	go func() {
		if err := httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	select {
	case err := <-errCh:
		log.Fatalf("server error: %v", err)
	case sig := <-sigCh:
		log.Printf("Received %s, shutting down...", sig)
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = httpSrv.Shutdown(ctx)
	}
}
