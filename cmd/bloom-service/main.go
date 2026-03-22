package main

import (
	"context"
	"log"
	"net/http"

	"github.com/bulutaysarac/bloom-filter-benchmark/internal/bloom"
	"github.com/bulutaysarac/bloom-filter-benchmark/internal/config"
	rdb "github.com/bulutaysarac/bloom-filter-benchmark/internal/redis"
	"github.com/bulutaysarac/bloom-filter-benchmark/internal/server"
)

func main() {
	cfg := config.LoadService("8081")
	bloomCfg := config.DefaultBloom()

	client, err := rdb.NewClient(context.Background(), rdb.DefaultConfig(cfg.RedisAddr))
	if err != nil {
		log.Fatal(err)
	}
	defer client.Close()

	checker := bloom.New(client, bloomCfg.ExpectedItems, bloomCfg.FPRate)

	mux := http.NewServeMux()
	server.NewHandler(checker).RegisterRoutes(mux)

	if err := server.ListenAndServe(server.DefaultConfig(cfg.Port), mux, "bloom-service"); err != nil {
		log.Fatal(err)
	}
}
