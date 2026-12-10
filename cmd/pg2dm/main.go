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
	"pg2dm/internal/webui"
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
	handler, err := webui.New(httpapi.NewWithDataSources(manager, dataSourceStore), os.Getenv("PG2DM_BASE_PATH"))
	if err != nil {
		log.Fatalf("前端路径配置无效: %v", err)
	}
	server := &http.Server{
		Addr:              addr,
		Handler:           handler,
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
