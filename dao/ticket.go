package dao

import (
	"context"
	"log"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Ticket struct {
	ID          int64     `json:"id"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	Category    *string   `json:"category"`
	Priority    *string   `json:"priority"`
	Status      string    `json:"status"`
	CreatedAt   time.Time `json:"created_at"`
}

type TicketRepo interface {
	Create(ctx context.Context, title, desc string) (int64, error)
	UpdateMeta(ctx context.Context, id int64, category, priority string) error
	Get(ctx context.Context, id int64) (*Ticket, error)
	InsertDraft(ctx context.Context, id int64, draft, model string) error
	UpsertEmbedding(ctx context.Context, id int64, content string, vec []float32) error
	LatestDraft(ctx context.Context, id int64) (*string, error)
	List(ctx context.Context, offset, limit int, q string) ([]Ticket, int, error)
}

type ticketRepo struct{ db *pgxpool.Pool }

func NewTicketRepo(db *pgxpool.Pool) TicketRepo { return &ticketRepo{db} }

func (r *ticketRepo) Create(ctx context.Context, title, desc string) (int64, error) {
	var id int64
	err := r.db.QueryRow(ctx, `INSERT INTO tickets (title, description) VALUES ($1,$2) RETURNING id`, title, desc).Scan(&id)
	return id, err
}

func (r *ticketRepo) UpdateMeta(ctx context.Context, id int64, category, priority string) error {
	_, err := r.db.Exec(ctx, `UPDATE tickets SET category=$1, priority=$2, updated_at=now() WHERE id=$3`, category, priority, id)
	return err
}

func (r *ticketRepo) Get(ctx context.Context, id int64) (*Ticket, error) {
	var t Ticket
	err := r.db.QueryRow(ctx, `
		SELECT id,title,description,category,priority,status,created_at
		FROM tickets WHERE id=$1`, id).
		Scan(&t.ID, &t.Title, &t.Description, &t.Category, &t.Priority, &t.Status, &t.CreatedAt)
	if err != nil {
		return nil, err
	}
	return &t, nil
}

func (r *ticketRepo) InsertDraft(ctx context.Context, id int64, draft, model string) error {
	_, err := r.db.Exec(ctx, `INSERT INTO ticket_ai_suggestions (ticket_id, draft_reply, model) VALUES ($1,$2,$3)`, id, draft, model)
	return err
}

func (r *ticketRepo) UpsertEmbedding(ctx context.Context, id int64, content string, vec []float32) error {
	vecLit := toPgVectorLiteral(vec)
	sql := `
		INSERT INTO ticket_embeddings (ticket_id, content, embedding)
		VALUES ($1,$2,$3::vector)
		ON CONFLICT (ticket_id) DO UPDATE
		SET content=EXCLUDED.content, embedding=EXCLUDED.embedding, updated_at=now()
	`
	_, err := r.db.Exec(ctx, sql, id, content, vecLit)
	if err != nil {
		log.Printf("[DB] upsert embedding failed ticket=%d: %v", id, err)
	}
	return err
}

func (r *ticketRepo) LatestDraft(ctx context.Context, id int64) (*string, error) {
	var s *string
	_ = r.db.QueryRow(ctx, `SELECT draft_reply FROM ticket_ai_suggestions WHERE ticket_id=$1 ORDER BY created_at DESC LIMIT 1`, id).Scan(&s)
	return s, nil
}

func (r *ticketRepo) List(ctx context.Context, offset, limit int, q string) ([]Ticket, int, error) {
	// 简单分页兜底
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	if offset < 0 {
		offset = 0
	}

	var items []Ticket

	if strings.TrimSpace(q) == "" {
		rows, err := r.db.Query(ctx, `
			SELECT id,title,description,category,priority,status,created_at
			FROM tickets
			ORDER BY id DESC
			OFFSET $1 LIMIT $2
		`, offset, limit)
		if err != nil {
			return nil, 0, err
		}
		defer rows.Close()

		for rows.Next() {
			var t Ticket
			if err := rows.Scan(&t.ID, &t.Title, &t.Description, &t.Category, &t.Priority, &t.Status, &t.CreatedAt); err != nil {
				return nil, 0, err
			}
			items = append(items, t)
		}
	} else {
		kw := "%" + q + "%"
		rows, err := r.db.Query(ctx, `
			SELECT id,title,description,category,priority,status,created_at
			FROM tickets
			WHERE title ILIKE $1 OR description ILIKE $1
			ORDER BY id DESC
			OFFSET $2 LIMIT $3
		`, kw, offset, limit)
		if err != nil {
			return nil, 0, err
		}
		defer rows.Close()

		for rows.Next() {
			var t Ticket
			if err := rows.Scan(&t.ID, &t.Title, &t.Description, &t.Category, &t.Priority, &t.Status, &t.CreatedAt); err != nil {
				return nil, 0, err
			}
			items = append(items, t)
		}
	}

	next := -1
	if len(items) == limit {
		next = offset + limit
	}
	return items, next, nil
}

func toPgVectorLiteral(v []float32) string {
	b := make([]byte, 0, len(v)*10)
	b = append(b, '[')
	for i, x := range v {
		if i > 0 {
			b = append(b, ',')
		}
		b = append(b, []byte(fmtFloat(x))...)
	}
	b = append(b, ']')
	return string(b)
}

func fmtFloat(f float32) string {
	return strconv.FormatFloat(float64(f), 'f', 6, 64)
}
