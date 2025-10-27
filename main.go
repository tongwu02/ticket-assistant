package main

import (
	"context"
	"log"
	"os"

	"ticket-assistant/dao"
	"ticket-assistant/llm"
	"ticket-assistant/router"
	"ticket-assistant/service"
	"ticket-assistant/vector"
)

func main() {
	dbURL := getenv("DATABASE_URL", "postgres://postgres:postgres@localhost:5432/tickets?sslmode=disable")
	ollamaURL := getenv("OLLAMA_URL", "http://localhost:11434")

	ctx := context.Background()

	// DB
	pool, err := dao.NewPool(ctx, dbURL)
	if err != nil {
		log.Fatal(err)
	}
	defer pool.Close()

	// 依赖注入
	repo := dao.NewTicketRepo(pool)
	vecStore := vector.NewPgVector(pool)
	llmCli := llm.NewOllamaClient(ollamaURL, "llama3.1")
	embedder := llm.NewOllamaEmbedder(ollamaURL, "nomic-embed-text")

	svc := service.NewTicketService(repo, vecStore, llmCli, embedder)

	// HTTP
	r := router.New(svc)
	log.Println("listening on :8080")
	if err := r.Run(":8080"); err != nil {
		log.Fatal(err)
	}
}

func getenv(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
