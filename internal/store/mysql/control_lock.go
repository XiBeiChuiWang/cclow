package mysql

import (
	"context"
	"database/sql"
)

func lockControl(ctx context.Context, tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx, "INSERT INTO control_serialization(id) VALUES(1) ON DUPLICATE KEY UPDATE id=VALUES(id)")
	return err
}
