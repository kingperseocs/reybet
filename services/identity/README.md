# identity

Servicio de registro y autenticación de [reybet](../../README.md), en **NestJS** con arquitectura hexagonal.

- `POST /users`: registro con validaciones peruanas.
- `POST /auth/login`: devuelve un JWT RS256 que dura 15 minutos.
- `GET /.well-known/jwks.json`: clave pública para verificar los tokens.
- `GET /docs`: documentación Swagger.

## Cómo levantarlo

Necesita PostgreSQL (`task infra:up`) y la clave RSA (`task keygen`), los dos desde la raíz del repo.

```bash
cp .env.example .env   # completa DATABASE_URL
pnpm install
pnpm run build
pnpm run migration:run
pnpm run start:dev     # http://localhost:3000/docs
```

## Estructura

```
src/users/   domain → application → infrastructure / presentation
src/auth/    login, firma JWT y JWKS
src/common/  formato único de errores
src/database/ opciones de TypeORM y migraciones
```

## Tests

```bash
pnpm run test              # dominio y casos de uso, con fakes
pnpm run test:integration  # repositorio contra PostgreSQL (base identity_test)
pnpm run test:e2e          # HTTP de punta a punta
```
