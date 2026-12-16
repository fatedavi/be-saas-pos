package usecase

// Interfaces for every repository / adapter the usecase layer depends on.
// Implementations live in internal/repository/...; mocks are generated
// into internal/_mock/ with `make generate-mock`.
//
// Example:
//
//	type somethingRepository interface {
//		GetSomethingByID(ctx context.Context, id int64) (entity.Something, error)
//	}
