// Package api contiene el contrato OpenAPI del servicio betting y lo incrusta en el binario.
package api

import _ "embed"

// OpenAPISpec es el contenido de openapi.yaml. Queda dentro del ejecutable al compilar:
// el servidor no necesita el archivo en disco cuando se despliega.
//
//go:embed openapi.yaml
var OpenAPISpec []byte
