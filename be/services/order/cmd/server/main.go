package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"sync"
	"syscall"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
	orderv1 "github.com/tiennguyen2406/MiniProject/gen/go/mini/order/v1"
	stockv1 "github.com/tiennguyen2406/MiniProject/gen/go/mini/stock/v1"
	"github.com/tiennguyen2406/MiniProject/pkg/db"
	"github.com/tiennguyen2406/MiniProject/pkg/inbox"
	"github.com/tiennguyen2406/MiniProject/pkg/outbox"
	"github.com/tiennguyen2406/MiniProject/pkg/tenant"
	orderconsumer "github.com/tiennguyen2406/MiniProject/services/order/internal/adapter/consumer"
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

	appPool, relayPool, js, nc := mustInitInfra(ctx, logger)
	defer appPool.Close()
	defer relayPool.Close()
	defer nc.Close()

	stockAddr := envOrDefault("STOCK_GRPC_ADDR", "127.0.0.1:19051")
	stockConn, err := grpc.NewClient(stockAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		logger.Error("failed to create stock gRPC client", "addr", stockAddr, "error", err)
		os.Exit(1)
	}
	defer func() { _ = stockConn.Close() }()

	uc := usecase.NewOrderUsecase(
		repo.NewPgTxManager(appPool),
		ordergrpc.NewGRPCStockClient(stockv1.NewStockServiceClient(stockConn)),
	)
	var wg sync.WaitGroup
	startBackgroundWorkers(ctx, &wg, mustBuildWorkerDeps(appPool, relayPool, js, uc, logger))

	orderAddr := envOrDefault("ORDER_GRPC_ADDR", "127.0.0.1:19052")
	lis, err := net.Listen("tcp", orderAddr)
	if err != nil {
		logger.Error("failed to listen gRPC", "addr", orderAddr, "error", err)
		os.Exit(1)
	}

	srv := grpc.NewServer(grpc.UnaryInterceptor(tenant.UnaryServerInterceptor()))
	orderv1.RegisterOrderServiceServer(srv, ordergrpc.NewServer(uc))

	go func() {
		<-ctx.Done()
		logger.Info("shutting down order gRPC server")
		srv.GracefulStop()
	}()

	logger.Info("order service listening", "addr", orderAddr, "stock", stockAddr)
	if err := srv.Serve(lis); err != nil {
		logger.Error("order gRPC server exited with error", "error", err)
		os.Exit(1)
	}
	stop()
	wg.Wait()
}

func mustInitInfra(
	ctx context.Context,
	logger *slog.Logger,
) (*pgxpool.Pool, *pgxpool.Pool, jetstream.JetStream, *nats.Conn) {
	appDSN, err := roleDSNFromEnv("MINI_APP_DSN", "MINI_APP_USER", "mini_app", "MINI_APP_PASSWORD")
	if err != nil {
		logger.Error("invalid app db config", "error", err)
		os.Exit(1)
	}
	appPool, err := db.NewPool(ctx, appDSN)
	if err != nil {
		logger.Error("failed to connect app postgres", "error", err)
		os.Exit(1)
	}

	relayDSN, err := roleDSNFromEnv("MINI_RELAY_DSN", "MINI_RELAY_USER", "mini_relay", "MINI_RELAY_PASSWORD")
	if err != nil {
		logger.Error("invalid relay db config", "error", err)
		os.Exit(1)
	}
	relayPool, err := db.NewPool(ctx, relayDSN)
	if err != nil {
		logger.Error("failed to connect relay postgres", "error", err)
		os.Exit(1)
	}

	natsURL := envOrDefault("NATS_URL", "nats://127.0.0.1:4222")
	nc, err := nats.Connect(natsURL)
	if err != nil {
		logger.Error("failed to connect nats", "url", natsURL, "error", err)
		os.Exit(1)
	}
	js, err := jetstream.New(nc)
	if err != nil {
		logger.Error("failed to create jetstream context", "error", err)
		os.Exit(1)
	}
	if _, err := outbox.EnsureStream(ctx, js); err != nil {
		logger.Error("failed to ensure MINI stream", "error", err)
		os.Exit(1)
	}
	return appPool, relayPool, js, nc
}

type workerDeps struct {
	relay *outbox.Relay
	js    jetstream.JetStream
	uc    *usecase.OrderUsecase
	dl    inbox.DeadLetterWriter
}

func mustBuildWorkerDeps(
	appPool *pgxpool.Pool,
	relayPool *pgxpool.Pool,
	js jetstream.JetStream,
	uc *usecase.OrderUsecase,
	logger *slog.Logger,
) workerDeps {
	relay, err := outbox.NewRelay(relayPool, js, outbox.SchemaOrder, outbox.DefaultPollInterval)
	if err != nil {
		logger.Error("failed to create order outbox relay", "error", err)
		os.Exit(1)
	}
	dl, err := inbox.NewPgDeadLetterWriter(appPool, outbox.SchemaOrder)
	if err != nil {
		logger.Error("failed to create order dead letter writer", "error", err)
		os.Exit(1)
	}
	return workerDeps{relay: relay, js: js, uc: uc, dl: dl}
}

func startBackgroundWorkers(ctx context.Context, wg *sync.WaitGroup, d workerDeps) {
	if envOrDefault("OUTBOX_RELAY_ENABLED", "true") == "false" {
		slog.Info("order outbox relay disabled by OUTBOX_RELAY_ENABLED=false")
	} else {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := d.relay.Run(ctx); err != nil && !errors.Is(err, context.Canceled) {
				slog.Error("order relay stopped with error", "error", err)
			}
		}()
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		if err := orderconsumer.Run(ctx, d.js, d.uc, d.dl); err != nil && !errors.Is(err, context.Canceled) {
			slog.Error("order consumer stopped with error", "error", err)
		}
	}()
}

func roleDSNFromEnv(dsnKey, userKey, defaultUser, passKey string) (string, error) {
	if dsn := os.Getenv(dsnKey); dsn != "" {
		return dsn, nil
	}
	pass := os.Getenv(passKey)
	if pass == "" {
		return "", fmt.Errorf("%s or %s must be set", dsnKey, passKey)
	}
	user := envOrDefault(userKey, defaultUser)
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
