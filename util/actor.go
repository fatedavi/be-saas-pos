package util

import "context"

type actorKey struct{}

// WithActor menaruh ID user yang sedang bertindak di context. Repository membacanya untuk
// mengisi kolom audit (created_by, updated_by) sehingga kode bisnis tidak mengisinya manual.
func WithActor(ctx context.Context, userID string) context.Context {
	return context.WithValue(ctx, actorKey{}, userID)
}

// ActorFrom mengembalikan ID user pelaku, atau "" untuk aksi sistem (mis. bootstrap).
func ActorFrom(ctx context.Context) string {
	id, _ := ctx.Value(actorKey{}).(string)
	return id
}
