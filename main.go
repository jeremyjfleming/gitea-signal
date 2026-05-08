package main

import (
	"context"
	"flag"
	"log"
	"os"
	ossignal "os/signal"
	"sync"
	"syscall"
)

func main() {
	configPath := flag.String("config", "config.yaml", "path to config file")
	flag.Parse()

	cfg, err := loadConfig(*configPath)
	if err != nil {
		log.Fatalf("config: %v", err)
	}

	sc := newSignalClient(cfg)
	gc, err := newGiteaClient(cfg)
	if err != nil {
		log.Fatalf("gitea client: %v", err)
	}
	bot := newBot(cfg, sc, gc)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var wg sync.WaitGroup

	wg.Add(1)
	go func() {
		defer wg.Done()
		if err := startWebhookServer(ctx, cfg, bot); err != nil {
			log.Printf("webhook server: %v", err)
		}
	}()

	wg.Add(1)
	go func() {
		defer wg.Done()
		bot.receiveMessages(ctx)
	}()

	quit := make(chan os.Signal, 1)
	ossignal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	log.Println("shutting down…")
	cancel()
	wg.Wait()
}
