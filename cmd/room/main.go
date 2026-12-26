package main

import (
	"context"
	"flag"
	"github.com/duanap/yisanguo/server/room"
	"log"
	"net/http"
	"os"
	"time"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8787", "HTTP listen address")
	dir := flag.String("web", "web/dist", "static client directory")
	flag.Parse()
	if os.Getenv("DATABASE_URL") == "" {
		log.Fatal("set DATABASE_URL")
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s, err := room.Open(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatal("database unavailable; check DATABASE_URL and permissions")
	}
	defer s.Close()
	go s.Run(ctx)
	srv := &http.Server{Addr: *addr, Handler: s.Handler(*dir), ReadHeaderTimeout: 5 * time.Second, IdleTimeout: time.Minute}
	log.Print("local room server ", *addr)
	log.Print(srv.ListenAndServe())
}
