package main

import (
	"context"
	"log"
	"net/http"

	"github.com/bulutaysarac/bloom-filter-benchmark/internal/config"
	"github.com/bulutaysarac/bloom-filter-benchmark/internal/plain"
	rdb "github.com/bulutaysarac/bloom-filter-benchmark/internal/redis"
	"github.com/bulutaysarac/bloom-filter-benchmark/internal/server"
)

func main() {
	cfg := config.LoadService("8082")

	client, err := rdb.NewClient(context.Background(), rdb.DefaultConfig(cfg.RedisAddr))
	if err != nil {
		log.Fatal(err)
	}
	defer client.Close()

	checker := plain.New(client)

	mux := http.NewServeMux()
	server.NewHandler(checker).RegisterRoutes(mux)

	if err := server.ListenAndServe(server.DefaultConfig(cfg.Port), mux, "plain-service"); err != nil {
		log.Fatal(err)
	}
}
