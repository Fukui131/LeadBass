package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// WithUserTransaction requires a verified subject. The callback must only
// use tx and must not start a second user scope on the same transaction.
func WithUserTransaction(ctx context.Context, db *gorm.DB, userID uuid.UUID, fn func(*gorm.DB) error, opts ...*sql.TxOptions) error {
	if userID == uuid.Nil {
		return errors.New("missing user UUID")
	}
	if _, nested := db.Statement.ConnPool.(gorm.TxCommitter); nested {
		return errors.New("user transaction requires a pool")
	}
	return db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var subject string
		err := tx.Raw("SELECT set_config('leadbass.user_id', ?, true)", userID.String()).Row().Scan(&subject)
		if err != nil {
			return fmt.Errorf("could not set transaction user: %w", err)
		}
		if subject != userID.String() {
			return errors.New("could not set transaction user")
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := fn(tx); err != nil {
			return err
		}
		return ctx.Err()
	}, opts...)
}
