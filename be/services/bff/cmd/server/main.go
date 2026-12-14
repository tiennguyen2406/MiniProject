package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	orderv1 "github.com/tiennguyen2406/MiniProject/gen/go/mini/order/v1"
	stockv1 "github.com/tiennguyen2406/MiniProject/gen/go/mini/stock/v1"
	bff "github.com/tiennguyen2406/MiniProject/services/bff/internal"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	stockAddr := envOrDefault("STOCK_GRPC_ADDR", "127.0.0.1:19051")
	orderAddr := envOrDefault("ORDER_GRPC_ADDR", "127.0.0.1:19052")
	httpAddr := envOrDefault("BFF_HTTP_ADDR", "127.0.0.1:8080")
	corsOrigin := envOrDefault("BFF_CORS_ORIGIN", "http://127.0.0.1:3000")

	stockConn, err := grpc.NewClient(stockAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		logger.Error("failed to create stock gRPC client", "addr", stockAddr, "error", err)
		os.Exit(1)
	}
	defer func() { _ = stockConn.Close() }()

	orderConn, err := grpc.NewClient(orderAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		logger.Error("failed to create order gRPC client", "addr", orderAddr, "error", err)
		os.Exit(1)
	}
	defer func() { _ = orderConn.Close() }()

	srv := &http.Server{
		Addr: httpAddr,
		Handler: bff.NewServer(
			orderv1.NewOrderServiceClient(orderConn),
			stockv1.NewStockServiceClient(stockConn),
			corsOrigin,
		).Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		<-ctx.Done()
		logger.Info("shutting down BFF HTTP server")
		shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutCtx); err != nil {
			logger.Error("BFF shutdown failed", "error", err)
		}
	}()

	logger.Info("BFF HTTP server listening", "addr", httpAddr, "stock", stockAddr, "order", orderAddr)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		logger.Error("BFF HTTP server failed", "error", err)
		os.Exit(1)
	}
}

func envOrDefault(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
