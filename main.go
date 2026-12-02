package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/adkham01/stay_fit/internal/app"
	"github.com/adkham01/stay_fit/internal/routes"
)

const (
	maxBodyBytes    = 1 << 20 // 1 MiB
	shutdownTimeout = 20 * time.Second
)

func main() {
	var port int
	flag.IntVar(&port, "port", 8080, "go backend server port")
	flag.Parse()

	application, err := app.NewApplication()
	if err != nil {
		fmt.Fprintln(os.Stderr, "startup:", err)
		os.Exit(1)
	}
	defer application.DB.Close()

	r := routes.SetUpRoutes(application)

	server := &http.Server{
		Addr:              fmt.Sprintf(":%d", port),
		Handler:           http.MaxBytesHandler(r, maxBodyBytes),
		IdleTimeout:       time.Minute,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      30 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	serverErr := make(chan error, 1)
	go func() {
		application.Logger.Printf("We are listening on port %d\n", port)
		serverErr <- server.ListenAndServe()
	}()

	select {
	case err := <-serverErr:
		if !errors.Is(err, http.ErrServerClosed) {
			application.Logger.Fatal(err)
		}
	case <-ctx.Done():
		application.Logger.Println("shutting down")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			application.Logger.Printf("shutdown: %v", err)
		}
		application.Logger.Println("stopped")
	}
}
