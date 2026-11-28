package services

import (
	"context"
	"io"

	"github.com/jkaninda/goma-admin/internal/repository"
	"github.com/jkaninda/logger"
	"github.com/jkaninda/okapi"
	"gorm.io/gorm"
)

const (
	fieldName = "name"
	fieldType = "type"
)

type ImportService struct {
	routeRepo      *repository.RouteRepository
	middlewareRepo *repository.MiddlewareRepository
	writer         *ProviderWriter
}

func NewImportService(db *gorm.DB, writer *ProviderWriter) *ImportService {
	return &ImportService{
		routeRepo:      repository.NewRouteRepository(db),
		middlewareRepo: repository.NewMiddlewareRepository(db),
		writer:         writer,
	}
}

// ImportRoutes reads a YAML document with a "routes" list and upserts the
// routes into the selected instance.
func (s *ImportService) ImportRoutes(c *okapi.Context) error {
	return s.importKind(c, "routes")
}

// ImportMiddlewares reads a YAML document with a "middlewares" list and
// upserts the middlewares into the selected instance.
func (s *ImportService) ImportMiddlewares(c *okapi.Context) error {
	return s.importKind(c, "middlewares")
}

func (s *ImportService) importKind(c *okapi.Context, kind string) error {
	instanceID, err := RequireInstanceID(c)
	if err != nil {
		return c.AbortBadRequest("Instance selection required", err)
	}

	body, err := io.ReadAll(c.Request().Body)
	if err != nil {
		return c.AbortBadRequest("Failed to read request body", err)
	}
	defer func() { _ = c.Request().Body.Close() }()

	file, err := parseConfigFiles(body)
	if err != nil {
		return c.AbortBadRequest("Invalid YAML", err)
	}
	// Each endpoint imports only its own kind, as before.
	if kind == "routes" {
		file.Middlewares = nil
		if len(file.Routes) == 0 {
			return c.AbortBadRequest("No routes found in YAML. Expected a 'routes' list.", nil)
		}
	} else {
		file.Routes = nil
		if len(file.Middlewares) == 0 {
			return c.AbortBadRequest("No middlewares found in YAML. Expected a 'middlewares' list.", nil)
		}
	}

	result := newConfigImporter(s.routeRepo, s.middlewareRepo).Apply(c.Context(), instanceID, file)
	s.writeInstanceConfig(instanceID)
	return c.OK(result)
}

func (s *ImportService) writeInstanceConfig(instanceID uint) {
	if s.writer == nil {
		return
	}
	go func() {
		if err := s.writer.WriteInstance(context.Background(), instanceID); err != nil {
			logger.Error("Failed to write provider config after import", "instanceID", instanceID, "error", err)
		}
	}()
}
