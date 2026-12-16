// Package db holds database repositories. Use vanilla database/sql with
// parameterized queries; no ORM. Return raw errors (or util.HandleError).
//
// Example:
//
//	type somethingRepository struct {
//		db *sql.DB
//	}
//
//	func NewSomethingRepository(db *sql.DB) somethingRepository {
//		return somethingRepository{db: db}
//	}
package db
