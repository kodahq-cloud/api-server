//go:build wireinject
// +build wireinject

package main

import (
	grpcadapter "github.com/kodahq-cloud/api-server/internal/adapters/grpc"
	httpadapter "github.com/kodahq-cloud/api-server/internal/adapters/http"
	"github.com/kodahq-cloud/api-server/internal/infrastructure/config"

	"github.com/go-chi/chi/v5"
	"github.com/google/wire"
)

func InitializeServer(cfg *config.Config) (*chi.Mux, error) {
	wire.Build(
		InfrastructureSet,
		PlatformSet,
		KodaAPISet,
		httpadapter.NewRouter,
	)
	return nil, nil
}

func InitializeApplication(cfg *config.Config) (*Application, error) {
	wire.Build(
		InfrastructureSet,
		PlatformSet,
		PlatformGRPCSet,
		KodaAPISet,
		KodaAPIExtraSet,
		KodaDBSet,
		KodaTermSet,
		httpadapter.NewRouter,
		grpcadapter.NewServer,
		NewApplication,
	)
	return nil, nil
}
