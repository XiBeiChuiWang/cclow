package mysql

import (
	"context"
	"database/sql"
)

func lockControl(ctx context.Context, tx *sql.Tx) error {
	if _, e := tx.ExecContext(ctx, "INSERT IGNORE INTO control_serialization(id) VALUES(1)"); e != nil {
		return e
	}
	var id int
	return tx.QueryRowContext(ctx, "SELECT id FROM control_serialization WHERE id=1 FOR UPDATE").Scan(&id)
}
