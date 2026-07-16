package swagger

import (
	di "github.com/fluffy-bunny/fluffy-dozm-di"
	contracts_handler "github.com/fluffy-bunny/fluffycore/echo/contracts/handler"
	wellknown "github.com/fluffy-bunny/oidc-orchestrator/internal/wellknown"
	echo "github.com/labstack/echo/v5"
	echoSwagger "github.com/swaggo/echo-swagger/v2"
)

type (
	service struct {
		swaggerFunc echo.HandlerFunc
	}
)

var swaggerService = (*service)(nil)
var _ contracts_handler.IHandler = swaggerService

// AddScopedIHandler registers the *service as a singleton.
func AddScopedIHandler(builder di.ContainerBuilder) {
	contracts_handler.AddScopedIHandleWithMetadata[*service](builder,
		swaggerService.Ctor,
		[]contracts_handler.HTTPVERB{
			contracts_handler.GET,
		},
		wellknown.SwaggerPath,
	)

}
func (s *service) Ctor() (*service, error) {
	return &service{
		swaggerFunc: echoSwagger.WrapHandler,
	}, nil
}
func (s *service) GetMiddleware() []echo.MiddlewareFunc {
	return []echo.MiddlewareFunc{}
}

func (s *service) Do(c *echo.Context) error {
	return s.swaggerFunc(c)
}
