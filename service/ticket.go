package service

import (
	"context"
	"time"

	"ticket-assistant/dao"
	"ticket-assistant/llm"
	"ticket-assistant/vector"
)

type TicketService interface {
	Create(ctx context.Context, title, desc string) (int64, error)
	Get(ctx context.Context, id int64) (*dao.Ticket, *string, []vector.Similar, error)
	List(ctx context.Context, offset, limit int, q string) ([]dao.Ticket, int, error)
}

type ticketService struct {
	repo     dao.TicketRepo
	vecStore vector.Store
	llm      llm.Client
	embedder llm.Embedder
}

func NewTicketService(r dao.TicketRepo, vs vector.Store, l llm.Client, e llm.Embedder) TicketService {
	return &ticketService{repo: r, vecStore: vs, llm: l, embedder: e}
}

func (s *ticketService) Create(ctx context.Context, title, desc string) (int64, error) {
	id, err := s.repo.Create(ctx, title, desc)
	if err != nil {
		return 0, err
	}

	// asynchronous AI processing
	go func(ticketID int64, d string) {
		ctx2, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()

		cls, _ := s.llm.Classify(ctx2, d)
		if cls.Category != "" && cls.Priority != "" {
			_ = s.repo.UpdateMeta(ctx2, ticketID, cls.Category, cls.Priority)
		}
		if draft, _ := s.llm.DraftReply(ctx2, d, cls); draft != "" {
			_ = s.repo.InsertDraft(ctx2, ticketID, draft, "llama3.1")
		}
		if vec, _ := s.embedder.Embed(ctx2, d); len(vec) > 0 {
			_ = s.repo.UpsertEmbedding(ctx2, ticketID, d, vec)
		}
	}(id, desc)

	return id, nil
}

func (s *ticketService) Get(ctx context.Context, id int64) (*dao.Ticket, *string, []vector.Similar, error) {
	t, err := s.repo.Get(ctx, id)
	if err != nil {
		return nil, nil, nil, err
	}
	draft, _ := s.repo.LatestDraft(ctx, id)
	sim, _ := s.vecStore.SearchSimilar(ctx, t.Description, 5, t.ID, s.embedder.Embed)
	return t, draft, sim, nil
}

func (s *ticketService) List(ctx context.Context, offset, limit int, q string) ([]dao.Ticket, int, error) {
	return s.repo.List(ctx, offset, limit, q)
}
