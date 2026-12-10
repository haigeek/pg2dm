package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"pg2dm/internal/datasource"
	"pg2dm/internal/httpapi"
	"pg2dm/internal/migrate"
	"pg2dm/internal/task"
)

func main() {
	addr := os.Getenv("PG2DM_ADDR")
	if addr == "" {
		addr = "127.0.0.1:8080"
	}

	dataSourcePath := datasource.DefaultPath()
	dataSourceStore, err := datasource.Open(dataSourcePath)
	if err != nil {
		log.Fatalf("加载数据源配置失败（%s）: %v", dataSourcePath, err)
	}

	manager := task.NewManager(migrate.Execute)
	server := &http.Server{
		Addr:              addr,
		Handler:           httpapi.NewWithDataSources(manager, dataSourceStore),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	stopCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go func() {
		<-stopCtx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdownCtx)
	}()

	log.Printf("pg2dm listening on http://%s", addr)
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}
