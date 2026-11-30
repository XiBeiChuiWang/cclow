package mysql

import (
	"context"
)

func (s *Store) StatusCounts(ctx context.Context) (map[string]map[string]int64, error) {
	out := map[string]map[string]int64{}
	for _, table := range []string{"runs", "deliveries", "check_jobs"} {
		rows, e := s.db.QueryContext(ctx, "SELECT status,COUNT(*) FROM "+table+" GROUP BY status")
		if e != nil {
			return nil, e
		}
		counts := map[string]int64{}
		for rows.Next() {
			var status string
			var count int64
			if e = rows.Scan(&status, &count); e != nil {
				rows.Close()
				return nil, e
			}
			counts[status] = count
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return nil, e
		}
		out[table] = counts
	}
	return out, nil
}
