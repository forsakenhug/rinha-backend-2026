package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/forsakenhug/rinha-backend-2026/internal/api"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP listen address")
	data := flag.String("data", "data", "directory with challenge references and normalization files")
	flag.Parse()
	if err := run(*addr, *data); err != nil {
		log.Fatal(err)
	}
}

func run(addr, data string) error {
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}

	var apiServer api.Server
	server := &http.Server{
		Handler:           apiServer.Handler(),
		ReadHeaderTimeout: 3 * time.Second,
		ReadTimeout:       5 * time.Second,
		WriteTimeout:      5 * time.Second,
		IdleTimeout:       30 * time.Second,
		MaxHeaderBytes:    16 << 10,
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	done := make(chan error, 1)
	go func() { done <- server.Serve(listener) }()
	ready := make(chan error, 1)
	go func() {
		encoder, index, err := api.LoadModel(data)
		if err == nil {
			apiServer.SetModel(encoder, index)
			log.Printf("ready: indexed %d references", index.Len())
		}
		ready <- err
	}()

	select {
	case err := <-ready:
		if err != nil {
			_ = server.Close()
			return err
		}
	case err := <-done:
		return err
	case <-ctx.Done():
	}
	select {
	case err := <-done:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return server.Shutdown(shutdown)
	}
}
