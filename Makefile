.PHONY: build up down benchmark clean all logs test

ITEMS    ?= 100000
QUERIES  ?= 200000
BATCH    ?= 100
HIT_RATIO ?= 0.5

build:
	docker compose build

up: build
	docker compose up -d redis bloom-service plain-service
	@echo "Services starting..."
	@echo "  Bloom service: http://localhost:8081"
	@echo "  Plain service: http://localhost:8082"

benchmark: up
	@docker compose build benchmark
	@docker compose run --name bloom-bench benchmark /benchmark \
		-items $(ITEMS) \
		-queries $(QUERIES) \
		-batch $(BATCH) \
		-hit-ratio $(HIT_RATIO) \
		-report /results/benchmark.json || true
	@docker cp bloom-bench:/results/benchmark.json test-results/benchmark.json 2>/dev/null || true
	@docker rm bloom-bench >/dev/null 2>&1 || true

logs:
	docker compose logs -f bloom-service plain-service

down:
	docker compose down -v

clean: down
	docker compose down --rmi local -v

test:
	@docker compose build test
	@docker compose run --name bloom-test test || true
	@docker cp bloom-test:/results/. test-results/ 2>/dev/null || true
	@docker rm bloom-test >/dev/null 2>&1 || true

all: test benchmark down
