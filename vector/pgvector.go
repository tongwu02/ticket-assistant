package vector

import (
	"context"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Similar struct {
	ID    int64   `json:"id"`
	Title string  `json:"title"`
	Score float64 `json:"score"` // 1/(1+L2)
}

type Store interface {
	SearchSimilar(ctx context.Context, query string, k int, excludeID int64,
		embed func(context.Context, string) ([]float32, error)) ([]Similar, error)
}

type pgVector struct{ db *pgxpool.Pool }

func NewPgVector(db *pgxpool.Pool) Store { return &pgVector{db} }

func (s *pgVector) SearchSimilar(ctx context.Context, query string, k int, excludeID int64,
	embed func(context.Context, string) ([]float32, error)) ([]Similar, error) {

	if k <= 0 {
		k = 5
	}
	qv, err := embed(ctx, query)
	if err != nil || len(qv) == 0 {
		return nil, err
	}
	vecLit := toPgVectorLiteral(qv)

	rows, err := s.db.Query(ctx, `
        SELECT t.id,
               t.title,
               1.0 / (1.0 + (e.embedding <-> $1::vector)) AS score
        FROM ticket_embeddings e
        JOIN tickets t ON t.id = e.ticket_id
        WHERE ($2 = 0 OR t.id <> $2)        -- 关键：excludeID=0 不排除；否则排除自己
        ORDER BY e.embedding <-> $1::vector -- L2 距离一致
        LIMIT $3
    `, vecLit, excludeID, k)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Similar
	for rows.Next() {
		var item Similar
		if scanErr := rows.Scan(&item.ID, &item.Title, &item.Score); scanErr != nil {
			return nil, scanErr
		}
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// pgvector 字面量必须是 [a,b,c]，不要用 {…}
func toPgVectorLiteral(v []float32) string {
	if len(v) == 0 {
		return "[]"
	}
	sb := strings.Builder{}
	// 预估每个数 ~10 字符，避免频繁扩容
	sb.Grow(len(v) * 10)
	sb.WriteByte('[')
	for i, x := range v {
		if i > 0 {
			sb.WriteByte(',')
		}
		// 固定小数位，避免科学计数法
		sb.WriteString(strconv.FormatFloat(float64(x), 'f', 6, 64))
	}
	sb.WriteByte(']')
	return sb.String()
}
