package handler

import (
	"log/slog"
	"net/http"
)

// OpenAPISpec sirve el contrato OpenAPI en GET /openapi.yaml.
// Recibe los bytes ya cargados: el handler no sabe de dónde salen (hoy, de go:embed).
func OpenAPISpec(spec []byte, logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/yaml; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		if _, err := w.Write(spec); err != nil {
			logger.Error("escribir openapi.yaml", "error", err)
		}
	}
}

// swaggerUIPage carga Swagger UI desde jsDelivr con la versión fijada y con
// Subresource Integrity (integrity="sha384-..."): si el archivo del CDN cambiara
// aunque sea un byte, el navegador se niega a ejecutarlo.
const swaggerUIPage = `<!DOCTYPE html>
<html lang="es">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>reybet · betting API</title>
  <link rel="stylesheet"
        href="https://cdn.jsdelivr.net/npm/swagger-ui-dist@5.36.0/swagger-ui.css"
        integrity="sha384-z/AtSaOHGn5MJ5auAHXUypohywlIWLBZo1jeGmhdpVIbCnFhxAH92cwdV41oyINc"
        crossorigin="anonymous">
</head>
<body>
  <div id="swagger-ui"></div>
  <script src="https://cdn.jsdelivr.net/npm/swagger-ui-dist@5.36.0/swagger-ui-bundle.js"
          integrity="sha384-fUpRgC19yPykTqzdrUbdAg8NTiu16NEKf9U12J+IJWCg8/1mEI8f2+PEIz60Wyd+"
          crossorigin="anonymous"></script>
  <script>
    window.onload = function () {
      window.ui = SwaggerUIBundle({
        url: "/openapi.yaml",
        dom_id: "#swagger-ui",
        persistAuthorization: false
      });
    };
  </script>
</body>
</html>
`

// SwaggerUI sirve la documentación interactiva en GET /docs.
func SwaggerUI(logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		if _, err := w.Write([]byte(swaggerUIPage)); err != nil {
			logger.Error("escribir Swagger UI", "error", err)
		}
	}
}
