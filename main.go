package main

import (
	"context"
	"embed"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"kcptun-panel/service/api"
	"kcptun-panel/service/node"
	"kcptun-panel/service/store"
)

//go:embed web
var webFS embed.FS

var version = "0.1.0"

func main() {
	addr := flag.String("addr", ":8080", "listen address, e.g. 127.0.0.1:8080 or :8080")
	showVersion := flag.Bool("version", false, "print version and exit")
	flag.Parse()

	if *showVersion {
		fmt.Println(version)
		return
	}

	sub, err := fs.Sub(webFS, "web")
	if err != nil {
		log.Fatal(err)
	}

	configPath, err := store.DefaultPath()
	if err != nil {
		log.Fatal(err)
	}
	st, err := store.Load(configPath)
	if err != nil {
		log.Fatalf("load config %s: %v", configPath, err)
	}

	mux := http.NewServeMux()
	mux.Handle("/", http.FileServerFS(sub))

	mgr := node.NewManager(st)
	api.Register(mux, api.Deps{Store: st, Manager: mgr, Version: version})
	mgr.StartAll()

	srv := &http.Server{Addr: *addr, Handler: mux}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGQUIT)
	defer stop()
	shutdownDone := make(chan struct{})
	go func() {
		defer close(shutdownDone)
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
		mgr.StopAll()
	}()

	log.Printf("config file: %s", configPath)
	log.Printf("listening on %s", *addr)
	err = srv.ListenAndServe()
	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
	<-shutdownDone
}
