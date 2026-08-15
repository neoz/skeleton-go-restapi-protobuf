package main

import (
	"context"
	"errors"
	"flag"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"golang.org/x/sync/errgroup"

	"go-restapi-protobuf/internal/grpcserver"
	"go-restapi-protobuf/internal/httpserver"
	"go-restapi-protobuf/internal/service"
	"go-restapi-protobuf/internal/store"
)

const shutdownTimeout = 10 * time.Second

func main() {
	httpAddr := flag.String("http", ":8080", "dia chi lang nghe cho REST/HTTP")
	grpcAddr := flag.String("grpc", ":9090", "dia chi lang nghe cho gRPC")
	flag.Parse()

	if err := run(*httpAddr, *grpcAddr); err != nil {
		slog.Error("server dung voi loi", "err", err)
		os.Exit(1)
	}
}

func run(httpAddr, grpcAddr string) error {
	// Mot instance service duy nhat phuc vu ca hai giao thuc.
	svc := service.NewUserService(store.NewMemory())

	engine, err := httpserver.New(svc)
	if err != nil {
		return err
	}
	httpSrv := &http.Server{Addr: httpAddr, Handler: engine}
	grpcSrv := grpcserver.New(svc)

	lis, err := net.Listen("tcp", grpcAddr)
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	group, groupCtx := errgroup.WithContext(ctx)

	group.Go(func() error {
		slog.Info("http dang lang nghe", "addr", httpAddr, "docs", "http://localhost"+httpAddr+"/docs")
		if err := httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	})

	group.Go(func() error {
		slog.Info("grpc dang lang nghe", "addr", grpcAddr)
		return grpcSrv.Serve(lis)
	})

	group.Go(func() error {
		<-groupCtx.Done()
		slog.Info("dang tat server")

		shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()

		if err := httpSrv.Shutdown(shutdownCtx); err != nil {
			slog.Error("http shutdown loi", "err", err)
		}
		grpcSrv.GracefulStop()

		return nil
	})

	return group.Wait()
}
