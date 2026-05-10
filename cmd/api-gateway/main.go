package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/cv70/knowkeep/internal/config"
	"github.com/cv70/knowkeep/internal/repository"
	"github.com/cv70/knowkeep/internal/service"
	"github.com/cv70/knowkeep/internal/transport"
)

func main() {
	cfg := config.Load()

	// --- PostgreSQL ---
	pool, err := pgxpool.New(context.Background(), cfg.Postgres.DSN())
	if err != nil {
		log.Fatalf("connect to postgres: %v", err)
	}
	defer pool.Close()

	// --- Repositories ---
	atomRepo := repository.NewPostgresAtomRepository(pool)

	// --- Services ---
	eventBus, err := repository.NewNATSEventBus(cfg.NATS.URL)
	if err != nil {
		log.Printf("warn: NATS unavailable, using noop: %v", err)
	}

	fpChecker, err := repository.NewRedisFingerprintChecker(cfg.Redis.Address, cfg.Redis.Password, cfg.Redis.DB)
	if err != nil {
		log.Printf("warn: Redis unavailable, using noop: %v", err)
	}

	atomSvc := service.NewAtomService(atomRepo, eventBus)
	ingestSvc := service.NewIngestionService(atomRepo, eventBus, fpChecker)

	searchRepo := service.NewPostgresSearchService(atomRepo)
	searchSvc := service.NewSearchService(atomRepo, searchRepo)

	// --- HTTP Server ---
	handler := transport.NewHTTPHandler(atomSvc, ingestSvc, searchSvc)
	mux := http.NewServeMux()
	handler.RegisterRoutes(mux)

	var h http.Handler = mux
	h = transport.CORSMiddleware(h)
	h = transport.TenantMiddleware(h)

	httpServer := &http.Server{
		Addr:         fmt.Sprintf(":%d", cfg.ServicePort),
		Handler:      h,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	// --- gRPC Server (goroutine) ---
	grpcPort := cfg.ServicePort + 1
	grpcServer := transport.NewGRPCServer(atomSvc, ingestSvc)
	go func() {
		if err := grpcServer.Run(grpcPort); err != nil {
			log.Printf("gRPC server stopped: %v", err)
		}
	}()

	// --- Graceful shutdown ---
	go func() {
		log.Printf("KnowKeep API server starting — HTTP :%d, gRPC :%d", cfg.ServicePort, grpcPort)
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("HTTP server error: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Println("shutting down...")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	httpServer.Shutdown(ctx)
	log.Println("server stopped")
}