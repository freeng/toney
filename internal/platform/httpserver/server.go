package httpserver

import (
	"context"
	"errors"
	"net/http"
	"time"

	"log/slog"
)

func Serve(ctx context.Context, logger *slog.Logger, service, addr string, handler http.Handler, shutdownTimeout time.Duration) error {
	if shutdownTimeout <= 0 {
		shutdownTimeout = 5 * time.Second
	}

	server := &http.Server{
		Addr:    addr,
		Handler: handler,
	}

	errCh := make(chan error, 1)
	go func() {
		err := server.ListenAndServe()
		if errors.Is(err, http.ErrServerClosed) {
			err = nil
		}
		errCh <- err
	}()

	logger.Info("starting "+service, "addr", addr)

	select {
	case <-ctx.Done():
		logger.Info("shutting down " + service)
		shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()

		if err := server.Shutdown(shutdownCtx); err != nil {
			return err
		}
		err := <-errCh
		return err
	case err := <-errCh:
		return err
	}
}
