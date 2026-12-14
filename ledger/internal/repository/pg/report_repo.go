package pg

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

type ReportRepo struct {
	pool *pgxpool.Pool
}

func NewReportRepo(pool *pgxpool.Pool) *ReportRepo {
	return &ReportRepo{pool: pool}
}

func (r *ReportRepo) Categories(ctx context.Context, userID int64) ([]string, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT DISTINCT category FROM expenses WHERE user_id=$1`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var c string
		if err := rows.Scan(&c); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (r *ReportRepo) SummaryByCategory(ctx context.Context, userID int64, from, to string, categories []string) (map[string]float64, error) {
	out := make(map[string]float64, len(categories))
	for _, cat := range categories {
		var sum float64
		err := r.pool.QueryRow(ctx,
			`SELECT COALESCE(SUM(amount),0) FROM expenses WHERE user_id=$1 AND category=$2 AND date BETWEEN $3::date AND $4::date`,
			userID, cat, from, to).Scan(&sum)
		if err != nil {
			return nil, err
		}
		out[cat] = sum
	}
	return out, nil
}