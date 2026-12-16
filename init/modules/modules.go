package modules

import (
	"database/sql"
	"io"
	"log"
)

// ModuleItf is an infrastructure module (database, cache, broker, ...).
// Init fills its field in Modules, Close releases it on shutdown.
type ModuleItf interface {
	Init(*Modules) error
	io.Closer
}

// Modules holds every initialized infrastructure dependency.
// Add a new field here when you add a new module.
type Modules struct {
	DB   *sql.DB
	itfs []ModuleItf
}

func LoadModules(itf ...ModuleItf) *Modules {
	var modules Modules
	for _, module := range itf {
		if err := module.Init(&modules); err != nil {
			log.Fatalf("failed to init module: %v", err)
		}
	}
	modules.itfs = itf
	return &modules
}

func (m *Modules) Close() error {
	for _, module := range m.itfs {
		if err := module.Close(); err != nil {
			return err
		}
	}
	return nil
}
