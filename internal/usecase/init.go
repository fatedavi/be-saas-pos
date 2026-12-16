package usecase

import "github.com/fatedavi/be-saas-pos/init/config"

type usecase struct {
	config config.Main
	// Add repository / adapter dependencies here (interfaces from common.go).
}

// NewUsecase builds the usecase used by the HTTP handler.
// Add each repository as an explicit parameter; no DI framework.
func NewUsecase(config config.Main) usecase {
	return usecase{
		config: config,
	}
}
