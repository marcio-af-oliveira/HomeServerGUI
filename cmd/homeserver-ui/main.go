package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/marcio-af-oliveira/HomeServerGUI/internal/config"
	"github.com/marcio-af-oliveira/HomeServerGUI/internal/files"
	"github.com/marcio-af-oliveira/HomeServerGUI/internal/server"
)

// version and buildDate are injected via ldflags at build time.
var (
	version   = "dev"
	buildDate = "unknown"
)

func main() {
	// The server re-runs this binary, as the signed-in Linux user, to perform
	// file operations with that user's permissions.
	if len(os.Args) > 1 && os.Args[1] == files.HelperArg {
		os.Exit(files.RunHelper(os.Args[2:], os.Stdin, os.Stdout, os.Stderr))
	}

	configPath := flag.String("config", "/etc/homeserver-ui/config.json", "Path to configuration file")
	printVersion := flag.Bool("version", false, "Print version and exit")
	flag.Parse()

	if *printVersion {
		fmt.Printf("HomeServerUI version %s (built %s)\n", version, buildDate)
		os.Exit(0)
	}

	cfg, err := config.Load(*configPath)
	if err != nil {
		log.Fatalf("Failed to load configuration: %v", err)
	}

	// Override port from environment if set
	if portEnv := os.Getenv("HOMESERVER_UI_PORT"); portEnv != "" {
		cfg.Server.Port = portEnv
	}

	srv, err := server.New(cfg)
	if err != nil {
		log.Fatalf("Failed to create server: %v", err)
	}

	addr := fmt.Sprintf("%s:%s", cfg.Server.Host, cfg.Server.Port)
	log.Printf("HomeServerUI v%s starting on %s", version, addr)
	log.Printf("Configuration loaded from %s", *configPath)

	// Start HTTP server in a goroutine
	go func() {
		if err := srv.Start(addr); err != nil && err != http.ErrServerClosed {
			log.Fatalf("HTTP server error: %v", err)
		}
	}()

	// Wait for interrupt signal to gracefully shut down
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Println("Shutting down HomeServerUI...")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Fatalf("Server forced to shutdown: %v", err)
	}

	log.Println("HomeServerUI stopped")
}