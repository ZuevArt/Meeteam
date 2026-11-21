package main

import (
	"context"
	"log"
	"meeteam/internal/prototype"
	"meeteam/internal/sources"
	"os"
	"os/signal"
	"syscall"
)

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	a, e := prototype.Open(ctx)
	if e != nil {
		log.Fatal(e)
	}
	defer a.DB.Close()
	if e = a.Migrate(ctx); e != nil {
		log.Fatal(e)
	}
	if e = a.Worker(ctx, sources.All()); e != nil {
		log.Fatal(e)
	}
}
