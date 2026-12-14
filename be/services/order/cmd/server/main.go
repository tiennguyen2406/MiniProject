package main

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"syscall"

	orderv1 "github.com/tiennguyen2406/MiniProject/gen/go/mini/order/v1"
	stockv1 "github.com/tiennguyen2406/MiniProject/gen/go/mini/stock/v1"
	"github.com/tiennguyen2406/MiniProject/pkg/db"
	"github.com/tiennguyen2406/MiniProject/pkg/tenant"
	ordergrpc "github.com/tiennguyen2406/MiniProject/services/order/internal/adapter/grpc"
	"github.com/tiennguyen2406/MiniProject/services/order/internal/adapter/repo"
	"github.com/tiennguyen2406/MiniProject/services/order/internal/usecase"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	dsn, err := appDSNFromEnv()
	if err != nil {
		logger.Error("invalid database configuration", "error", err)
		os.Exit(1)
	}
	pool, err := db.NewPool(ctx, dsn)
	if err != nil {
		logger.Error("failed to connect postgres", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	stockAddr := envOrDefault("STOCK_GRPC_ADDR", "127.0.0.1:19051")
	stockConn, err := grpc.NewClient(stockAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		logger.Error("failed to create stock gRPC client", "addr", stockAddr, "error", err)
		os.Exit(1)
	}
	defer func() { _ = stockConn.Close() }()

	orderAddr := envOrDefault("ORDER_GRPC_ADDR", "127.0.0.1:19052")
	lis, err := net.Listen("tcp", orderAddr)
	if err != nil {
		logger.Error("failed to listen gRPC", "addr", orderAddr, "error", err)
		os.Exit(1)
	}

	txm := repo.NewPgTxManager(pool)
	stockClient := ordergrpc.NewGRPCStockClient(stockv1.NewStockServiceClient(stockConn))
	uc := usecase.NewOrderUsecase(txm, stockClient)

	srv := grpc.NewServer(grpc.UnaryInterceptor(tenant.UnaryServerInterceptor()))
	orderv1.RegisterOrderServiceServer(srv, ordergrpc.NewServer(uc))

	go func() {
		<-ctx.Done()
		logger.Info("shutting down order gRPC server")
		srv.GracefulStop()
	}()

	logger.Info("order gRPC server listening", "addr", orderAddr, "stock", stockAddr)
	if err := srv.Serve(lis); err != nil {
		logger.Error("order gRPC server exited with error", "error", err)
		os.Exit(1)
	}
}

func appDSNFromEnv() (string, error) {
	if dsn := os.Getenv("MINI_APP_DSN"); dsn != "" {
		return dsn, nil
	}
	pass := os.Getenv("MINI_APP_PASSWORD")
	if pass == "" {
		return "", fmt.Errorf("MINI_APP_DSN or MINI_APP_PASSWORD must be set")
	}
	user := envOrDefault("MINI_APP_USER", "mini_app")
	host := envOrDefault("POSTGRES_HOST", "127.0.0.1")
	port := envOrDefault("POSTGRES_PORT", "5432")
	name := envOrDefault("POSTGRES_DB", "neo_mini")
	return fmt.Sprintf("postgres://%s:%s@%s:%s/%s?sslmode=disable", user, pass, host, port, name), nil
}

func envOrDefault(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
