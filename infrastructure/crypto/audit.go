package crypto

import (
	"context"
	"log"

	"gorm.io/gorm"

	"go-service/entities"
)

// LogAccess records a crypto operation (decrypt/search/shred). Only row
// count and actor are stored -- never plaintext. Audit write failures must
// not fail the calling operation, so errors here are just logged.
func LogAccess(ctx context.Context, db *gorm.DB, actor, action, table string, rowCount int) {
	if rowCount == 0 {
		return
	}
	err := db.WithContext(ctx).Create(&entities.CryptoAccessLogEntity{
		Actor:    actor,
		Action:   action,
		Table:    table,
		RowCount: rowCount,
	}).Error
	if err != nil {
		log.Println("Error write crypto_access_log:", err)
	}
}

type ctxKey string

const actorKey ctxKey = "crypto_actor"

// WithActor binds who is performing the operation to the context so
// repositories can fill LogAccess without threading actor through every
// service->repository call.
func WithActor(ctx context.Context, actor string) context.Context {
	return context.WithValue(ctx, actorKey, actor)
}

func ActorFromContext(ctx context.Context) string {
	if v, ok := ctx.Value(actorKey).(string); ok && v != "" {
		return v
	}
	return "unknown"
}
