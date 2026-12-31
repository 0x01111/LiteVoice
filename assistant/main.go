package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"xiaoya/internal/app"
)

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer cancel()
	go func() { <-ctx.Done(); time.Sleep(8 * time.Second); os.Exit(0) }()
	if e := app.Run(ctx); e != nil {
		fmt.Println(e)
		os.Exit(1)
	}
}
