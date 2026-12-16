# Internal Packages

Not importable by other projects.

## Entity
Domain structs used as DTOs between layers (handler → usecase → repository). No methods, no logic.

## Handler
Transport logic only:
- Request/response conversion (JSON ↔ entity)
- Input / datatype validation
- Tracing init
- Map sentinel errors to transport codes

## Usecase
Business logic. Only called by handlers.
- Business validation (exists, unique, allowed status change, ...)
- Orchestrate repository calls / transactions
- Convert raw errors into sentinel errors (`util/error.go`) and log with context

Repository/adapter interfaces live in `usecase/common.go`.

## Repository
Data access and clients for other services. Only called by usecases.
- `db/`: database/sql repositories (no ORM, parameterized queries)
- `adapter/`: external HTTP/gRPC clients
- `cache/`: in-memory caches

## Dependency
Manual wiring of repository → usecase → handler. No DI framework.
