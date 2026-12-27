# reybet

[![CI](https://github.com/kingperseocs/reybet/actions/workflows/ci.yml/badge.svg)](https://github.com/kingperseocs/reybet/actions/workflows/ci.yml)
![Go](https://img.shields.io/badge/Go-1.26%2B-00ADD8?logo=go&logoColor=white)
![NestJS](https://img.shields.io/badge/NestJS-11-E0234E?logo=nestjs&logoColor=white)
![PostgreSQL](https://img.shields.io/badge/PostgreSQL-17-4169E1?logo=postgresql&logoColor=white)
![AWS SQS](https://img.shields.io/badge/AWS%20SQS-LocalStack-FF9900?logo=amazonsqs&logoColor=white)
![gRPC](https://img.shields.io/badge/gRPC-Protobuf-244c5a?logo=google&logoColor=white)
![OpenAPI](https://img.shields.io/badge/OpenAPI-3.1-6BA539?logo=openapiinitiative&logoColor=white)

Backend de una **casa de apuestas deportivas** escrito en **Go** y **Node.js (NestJS)**, inspirado en las casas de apuestas peruanas.
Es un proyecto de portafolio que evoluciona por fases: de un **monolito modular** a **microservicios** que se comunican por gRPC y mensajería. Está organizado como **monorepo**: cada servicio vive en `services/` con sus propias dependencias y su propia base de datos.

> Todos los datos de ejemplo (usuarios, DNI, teléfonos) son ficticios.

**Estado actual:** Fases 1–3 completas. En la Fase 4 ya hay tres servicios, cada uno con su base de datos:
- **`betting`** (Go): partidos, apuestas y liquidación asíncrona. Dirige la **saga** que cobra las apuestas y paga los premios.
- **`wallet`** (Go, gRPC): billetera con ledger. Es la única que mueve dinero.
- **`identity`** (NestJS): registro y login. Firma los JWT que `betting` valida y avisa a `wallet` de cada usuario nuevo con un **Outbox**.

<!-- 🎥 Demo: agrega aquí el link a tu video cuando lo grabes -->
<!-- **Demo (3 min):** https://... -->

---

## Qué hace

- **Usuarios y autenticación:** registro con validaciones peruanas (DNI de 8 dígitos, celular que empieza con 9, mayoría de edad) y login con **JWT RS256**. La clave pública se publica en `/.well-known/jwks.json` para que otros servicios verifiquen los tokens sin compartir secretos.
- **Billetera con ledger:** depósitos, retiros y movimientos. Cada operación queda registrada en un libro contable *append-only*: el saldo nunca se edita "a mano".
- **Partidos y cuotas:** mercados `match_result` (1X2) y `total_goals_2_5` (más/menos de 2.5 goles).
- **Apuestas simples y combinadas:** con *snapshot* de la cuota; si cambió entre que el usuario la vio y apostó, responde `409 odds_changed`.
- **Liquidación asíncrona:** al registrar el resultado de un partido, la API encola las apuestas en **SQS** y un **worker** con un pool de goroutines las paga.
- **Pagos entre servicios:** si la billetera se cae a la mitad, la apuesta no se pierde ni se cobra dos veces: queda en espera y se resuelve sola cuando el servicio vuelve.

---

## Arquitectura

```mermaid
flowchart LR
    C[Cliente] -->|registro y login| ID[identity<br/>NestJS]
    C -->|HTTP + JWT| API[betting API<br/>Go]
    ADM[Admin] -->|resultado del partido| API
    API -->|una apuesta por mensaje| Q[[SQS<br/>settlements]]
    Q --> W[betting worker<br/>Go]
    Q -.->|5 intentos fallidos| DLQ[[DLQ]]
    API -->|gRPC: cobrar| WS[wallet<br/>Go]
    W -->|gRPC: pagar y devolver| WS
    ID -->|Outbox: usuario registrado| UQ[[SQS<br/>user-registered]]
    UQ --> WW[wallet worker<br/>Go]
    ID --> IDB[(identity)]
    API --> BDB[(betting)]
    W --> BDB
    WS --> WDB[(wallet)]
    WW --> WDB
```

> Cada servicio tiene **su propia base de datos** (`betting`, `wallet`, `identity`): ninguno lee la base del otro. Se comunican por **gRPC** (síncrono) y **SQS** (asíncrono).

### Capas (servicios en Go)

```
handler  →  service  →  repository  →  PostgreSQL
   │           │             │
   └───────────┴─────────────┴──▶ domain (entidades, reglas y errores; no depende de nadie)
```

- **domain:** reglas de negocio puras (`NewBet`, `ResolveSelection`, `SettleBet`…), sin base de datos ni HTTP. Se prueban con tests de tabla.
- **service:** casos de uso. Depende de **interfaces** que define él mismo, así que se prueba con *fakes*.
- **repository:** SQL con `pgx`. Traduce los errores de la base de datos a errores del dominio (`pgx.ErrNoRows` → `domain.ErrBetNotFound`).
- **handler:** HTTP con `net/http` de la biblioteca estándar (ruteo de Go 1.22). Traduce los errores del dominio a códigos HTTP.

**identity** usa arquitectura hexagonal: `domain` (reglas puras) → `application` (casos de uso y puertos) → `infrastructure` (TypeORM, bcrypt, JWT) y `presentation` (HTTP).

---

## Flujo de liquidación

1. El admin registra el resultado: `POST /events/{id}/result` con `{"home_score": 2, "away_score": 0}`.
2. **Etapa 1, en la API, en una sola transacción:** bloquea el partido (`SELECT … FOR UPDATE`), lo marca `finished` y resuelve cada selección (`won` / `lost` / `void`).
3. La API busca las apuestas `pending` del partido y publica **un mensaje por apuesta** en SQS. El mensaje lleva solo el `bet_id`: el worker relee el estado desde la base de datos, que es la fuente de verdad.
4. Responde **`202 Accepted`** con `{"queued": N, "failed_to_send": []}`. Todavía no pagó nada, pero respondió al instante, haya 1 apuesta o 50 000.
5. **Etapa 2, en el worker:** lee la cola con *long polling* y reparte los mensajes entre N goroutines. Por cada apuesta calcula el premio, le pide a `wallet` que lo **pague** y recién después la **anota** como `won`.
6. Si sale bien, el worker borra el mensaje (`DeleteMessage`). Si falla, no lo borra y SQS lo vuelve a entregar.

---

## Saga: apostar cuando el dinero vive en otro servicio

`betting` y `wallet` tienen bases distintas, así que ninguna transacción cubre a las dos. `betting` orquesta una **saga**: pasos pequeños, cada uno repetible, con una compensación si hace falta.

```mermaid
stateDiagram-v2
    [*] --> awaiting_payment: se guarda la apuesta
    awaiting_payment --> pending: wallet cobró
    awaiting_payment --> rejected: sin saldo, o ya empezó el partido
    awaiting_payment --> awaiting_payment: wallet no respondió, se reintenta
    pending --> won: wallet pagó el premio
    pending --> lost
    pending --> void: wallet devolvió el monto
```

- **La apuesta se guarda antes de cobrar.** Si algo se cae en medio, queda un registro que alguien puede terminar.
- **El premio se paga antes de anotar `won`.** Al revés, una caída dejaría una apuesta "ganada" que nunca se pagó.
- **Todo se puede repetir.** Cada movimiento lleva una clave fija por apuesta (`bet_stake:<id>`, `bet_refund:<id>`, `bet_payout:<id>`): si `wallet` ya la vio, no mueve el dinero otra vez.
- **Si `wallet` no responde, la API contesta `202`**, no un error: todavía no se sabe si cobró. El worker lo vuelve a preguntar hasta tener una respuesta.
- **Compensación:** si se cobró, pero el partido ya empezó, se devuelve el dinero y la apuesta queda `rejected`.
- **Varios workers a la vez:** cada uno reserva una apuesta distinta con `FOR UPDATE SKIP LOCKED`.

**Límite conocido:** si `wallet` está caído más de unos 2 minutos al pagar un premio, el mensaje pasa a la DLQ. No se pierde (la apuesta sigue `pending`), pero hay que devolverlo a la cola.

---

## Decisiones técnicas

| Problema | Solución |
|---|---|
| Errores de redondeo con dinero | Montos en **céntimos** (`int64`) y cuotas en **milésimas** (`2.100` → `2100`). Nunca `float`. El redondeo siempre es hacia abajo |
| Doble cobro si el cliente reintenta | Header **`Idempotency-Key`** en depósitos, retiros y apuestas |
| Saldo inconsistente | **Ledger append-only**: cada movimiento guarda `balance_after_cents`. Las correcciones son movimientos nuevos, nunca se editan los viejos |
| Dos operaciones sobre el mismo saldo | Transacciones con `SELECT … FOR UPDATE` |
| SQS entrega *al menos una vez* (puede repetir) | **Consumidor idempotente**, con 3 capas: el estado del partido, el estado `pending` de la apuesta y una clave **UNIQUE** `bet_payout:<id>` en el ledger. Aunque llegue el mismo mensaje dos veces, se paga una sola |
| Picos de carga al terminar un partido | La cola absorbe el pico. El worker procesa a su ritmo, con **backpressure**: un canal sin buffer hace que el lector solo tome un mensaje cuando hay una goroutine libre |
| Un worker se cuelga procesando | Timeout de procesamiento de **25 s**, menor que el *visibility timeout* de **30 s**. Así el worker se rinde antes de que SQS entregue el mismo mensaje a otro |
| Mensajes que fallan para siempre (*poison messages*) | **Dead Letter Queue**: tras 5 intentos, SQS mueve el mensaje a una cola aparte para revisarlo, sin perderlo |
| Reintentos inútiles | Errores **permanentes vs. transitorios**: si la apuesta no existe, el worker la marca con `queue.Permanent(err)` y se descarta al primer intento. Los errores de red o de base de datos sí se reintentan |
| Apagar el worker sin dejar pagos a medias | **Graceful shutdown**: con Ctrl+C deja de leer, cierra el canal y espera (`sync.WaitGroup`) a que las goroutines terminen |
| Fuerza bruta sobre la clave de admin | Comparación en tiempo constante (`subtle.ConstantTimeCompare`) |
| Compartir un secreto entre servicios para validar tokens | **JWT RS256**: la clave privada firma y la pública verifica. Cada token lleva un `kid` (permite rotar claves) y la pública se publica como **JWKS** |
| Ataque de confusión de algoritmo (token HS256 firmado con la clave pública) | El servidor solo acepta `RS256` (`WithValidMethods`); hay un test que lo comprueba |
| Contrato estricto entre servicios | **gRPC + Protobuf** con `buf`: el código del cliente y del servidor se **genera** del `.proto`, y `buf breaking` detecta cambios que romperían a los clientes |
| Documentar la API REST | Contrato **OpenAPI 3.1** *spec-first*, servido con **Swagger UI** en `/docs` y validado en el CI con Redocly |
| Reintentos entre servicios (la red puede fallar) | Cada `Debit`/`Credit` de wallet lleva una `idempotency_key`: un reintento devuelve el movimiento original (`replayed: true`); si la clave se reusa con otros datos, responde `ALREADY_EXISTS` |
| Migrar a microservicios sin apagar el sistema | **Strangler pattern**: la misma interfaz `WalletRepository` tiene una versión Postgres y otra gRPC, y una variable de entorno elige cuál se usa |
| Crear la billetera de un usuario nuevo sin perder el aviso | **Transactional Outbox**: `identity` guarda el usuario y el aviso en la misma transacción, y un proceso lo publica en SQS. `wallet` lo consume de forma idempotente |
| Saldos distintos al migrar entre servicios | Se comparan los **movimientos**, no los saldos: un script copia solo los que faltan y aborta si el saldo no coincide con su suma |
| Avisar que un servicio está caído | `503 wallet_unavailable` si `wallet` no responde (se puede reintentar); `500` solo para errores propios |
| Servicios en lenguajes distintos | Solo comparten estándares: `identity` (Node) firma JWT RS256 y `betting` (Go) los valida, sin llamarse entre ellos |
| Mover usuarios de `betting` a `identity` | Mismos ids y hashes bcrypt: nadie cambia su contraseña. El script corre en una transacción y aborta si hay conflictos |
| Averiguar qué emails tienen cuenta midiendo el tiempo del login | Si el email no existe, se compara contra un hash falso: responde el mismo error y con un tiempo similar |
| Bloquear el event loop de Node al hashear | `bcrypt` nativo, que trabaja fuera del hilo principal |
| Filtrar datos sensibles | El `password_hash` nunca sale en respuestas ni en el JWT. Los secretos viven en `.env` (ignorado por git) y en GitHub Secrets |

---

## Stack

- **Go 1.26+**, con `net/http` y `log/slog` de la biblioteca estándar
- **NestJS 11** (TypeScript), con TypeORM, `jose`, `class-validator` y Jest
- **PostgreSQL 17** con `pgx/v5` (pool y transacciones) y **golang-migrate**
- **AWS SDK for Go v2** (SQS) + **LocalStack** para emularlo en local y en el CI
- **gRPC + Protocol Buffers** (generados con **buf**) entre servicios
- **OpenAPI 3.1** + **Swagger UI** para la API REST
- **Docker Compose**, **Taskfile** y **GitHub Actions**

---

## Estructura

```
services/
  betting/                 servicio de apuestas (módulo Go propio)
    cmd/
      server/              API HTTP
      worker/              liquida apuestas (SQS) y resuelve los cobros sin confirmar
      keygen/              genera el par de claves RSA para los JWT
    internal/
      domain/              entidades, reglas de negocio y errores
      service/             casos de uso
      repository/          acceso a PostgreSQL
      handler/             HTTP: rutas, middlewares (JWT, admin key), JWKS y JSON
      platform/
        postgres/          pool de conexiones
        queue/             cliente SQS: publisher, consumer y errores permanentes
        walletgrpc/        cliente gRPC de wallet: cobrar, devolver y pagar
        token/             JWT RS256 y JWKS
        password/          hash de contraseñas (bcrypt)
    api/                   contrato OpenAPI 3.1 (incrustado en el binario con go:embed)
    migrations/            migraciones SQL
  wallet/                  servicio de billetera (gRPC, base de datos propia)
    cmd/
      server/              servidor gRPC (health check + reflection)
      worker/              crea la billetera de cada usuario nuevo (consume SQS)
    internal/
      domain/              movimientos, dirección (débito/crédito) e idempotencia
      repository/          ledger en PostgreSQL con FOR UPDATE
      grpcserver/          implementa el contrato y traduce errores a códigos gRPC
      events/              consumidor de usuarios registrados
    migrations/
  identity/                registro y login (NestJS, base de datos propia)
    src/
      users/               domain, application, infrastructure, presentation
      auth/                login, firma JWT y JWKS
      outbox/              avisos de usuarios nuevos hacia SQS
      database/            opciones de TypeORM y migraciones
    test/                  tests de integración y e2e
proto/                     contratos gRPC (.proto) + código Go generado con buf
deploy/
  docker-compose.yml       PostgreSQL + LocalStack
  postgres/init/           crea una base por servicio en el primer arranque
  postgres/scripts/        migraciones de datos entre servicios y partidos de prueba
  localstack/init/         scripts que crean las colas (y sus DLQ) al arrancar LocalStack
docs/postman/              colección de Postman con el flujo completo
go.work                    une los módulos Go del monorepo
Taskfile.yml               tareas para levantar, migrar y probar todo
```

---

## Cómo levantarlo

**Requisitos:** Go 1.26+, Node.js 24.9+, [pnpm](https://pnpm.io), Docker, [Task](https://taskfile.dev), [golang-migrate](https://github.com/golang-migrate/migrate) y una cuenta gratuita de [LocalStack](https://app.localstack.cloud) (plan Hobby) para obtener tu auth token.

```bash
# 1. Variables de entorno: copia los ejemplos y completa tus valores
cp deploy/.env.example deploy/.env                     # LOCALSTACK_AUTH_TOKEN y POSTGRES_PASSWORD
cp services/betting/.env.example services/betting/.env # DATABASE_URL, ADMIN_API_KEY (mín. 32 caracteres)...
cp services/wallet/.env.example services/wallet/.env   # DATABASE_URL de la base wallet
cp services/identity/.env.example services/identity/.env # DATABASE_URL de la base identity
#    Ninguno de los .env se sube al repo.

# 2. Claves RSA para firmar los JWT (quedan en services/betting/keys/, ignorada por git)
task keygen

# 3. PostgreSQL + LocalStack (los scripts crean las colas y sus DLQ)
task infra:up

# 4. Migraciones (una base por servicio)
task migrate:up
task wallet:migrate:up

# 5. Cada uno en su terminal
task wallet:run      # wallet (gRPC, puerto 9090)
task wallet:worker   # crea la billetera de cada usuario nuevo
task run             # betting: API (puerto 8080)
task worker          # betting: premios y cobros sin confirmar

# 6. identity (puerto 3000, documentación en http://localhost:3000/docs)
cd services/identity
pnpm install
pnpm run build
pnpm run migration:run
pnpm run start:dev
```

Los partidos vencen, así que hay un script que crea tres nuevos cada vez que se ejecuta:

```bash
docker cp deploy/postgres/scripts/partidos-de-prueba.sql reybet-postgres:/tmp/partidos.sql
docker exec reybet-postgres psql -U postgres -d betting -f /tmp/partidos.sql
```

Para explorar wallet por gRPC (tiene *reflection* activada):

```bash
grpcurl -plaintext localhost:9090 list
grpcurl -plaintext localhost:9090 grpc.health.v1.Health/Check
```

### Tests

```bash
task check             # formato, go vet y tests unitarios
task test:integration  # tests de integración contra PostgreSQL (base betting_test)
task test:queue        # tests de integración de SQS (necesita LocalStack encendido)
task wallet:test:integration  # tests de integración de wallet (base wallet_test)
task proto:lint        # estilo de los contratos gRPC

# identity, desde services/identity
pnpm run test             # unitarios
pnpm run test:integration # repositorio contra PostgreSQL (base identity_test)
pnpm run test:e2e         # HTTP de punta a punta
```

El **CI** corre seis jobs en paralelo: `test` (betting: unitarios e integración con PostgreSQL), `queue` (SQS real sobre LocalStack, con `-race`), `openapi` (contrato REST), `wallet`, `proto` (`buf lint` y, en los PR, `buf breaking`) e `identity` (lint, unitarios, integración y e2e).

---

## Endpoints

### identity (puerto 3000)

| Método | Ruta | Descripción |
|---|---|---|
| `POST` | `/users` | Registro |
| `POST` | `/auth/login` | Login, devuelve `access_token` |
| `GET` | `/.well-known/jwks.json` | Clave pública (JWKS) |
| `GET` | `/docs` | Swagger UI |
| `GET` | `/health` | Estado del servicio |

### betting (puerto 8080)

| Método | Ruta | Auth | Descripción |
|---|---|---|---|
| `GET` | `/health` | — | Estado del servicio |
| `GET` | `/.well-known/jwks.json` | — | Clave pública para verificar los JWT (JWKS) |
| `GET` | `/docs` | — | Documentación interactiva (Swagger UI) |
| `GET` | `/openapi.yaml` | — | Contrato OpenAPI 3.1 |
| `POST` | `/users` | — | Registro antiguo: no crea la billetera en `wallet`. Usar el de identity |
| `POST` | `/auth/login` | — | Login antiguo. Usar el de identity |
| `GET` | `/wallets/me` | JWT | Mi billetera y saldo |
| `POST` | `/wallets/{id}/deposits` | JWT + `Idempotency-Key` | Depósito |
| `POST` | `/wallets/{id}/withdrawals` | JWT + `Idempotency-Key` | Retiro |
| `GET` | `/wallets/me/transactions` | JWT | Movimientos (paginación por cursor) |
| `GET` | `/events` | — | Partidos abiertos con mercados y cuotas |
| `POST` | `/bets` | JWT + `Idempotency-Key` | Apostar (simple o combinada). `202` si el cobro está sin confirmar |
| `GET` | `/bets/me` | JWT | Mis apuestas (`?status=`, paginación por cursor) |
| `POST` | `/events/{id}/result` | `X-Admin-Key` | Registrar resultado y encolar la liquidación (`202`) |

Los errores siguen un formato único:

```json
{ "error": { "code": "odds_changed", "message": "..." } }
```

### Probarlo con Postman

Importa `docs/postman/reybet.postman_collection.json`. Las peticiones están ordenadas (registro → login → billetera → depósito → partidos → apuesta → resultado → verificación) y **guardan solas** el token y los ids en variables. Antes de correrla, pon tu `ADMIN_API_KEY` en la variable `adminKey`.

---

## Roadmap

- [x] **Fase 1:** usuarios, JWT, billetera con ledger, migraciones, CI
- [x] **Fase 2:** partidos, cuotas, apuestas simples y combinadas, liquidación
- [x] **Fase 3:** liquidación asíncrona con SQS, worker pool, DLQ, errores permanentes, CI con LocalStack
- [ ] **Fase 4:** microservicios
  - [x] JWT RS256 con `kid` y endpoint JWKS
  - [x] Monorepo (`services/`, `go.work`, `deploy/`)
  - [x] Contrato OpenAPI + Swagger UI
  - [x] wallet como servicio: gRPC, base de datos propia y ledger con `FOR UPDATE`
  - [x] Migración de billeteras y usuarios a sus servicios (*strangler pattern*)
  - [x] identity en NestJS: registro, login JWT RS256 y JWKS
  - [x] Outbox entre identity y wallet
  - [x] Saga entre betting y wallet: apuestas, devoluciones y premios
  - [ ] Simulador de partidos
  - [ ] catalog con MongoDB
  - [ ] API gateway, métricas y todo el sistema con un solo `docker compose up`
- [ ] **Fase 5:** despliegue en la nube

---

Hecho por **Rey Perseo Cárdenas Sánchez** · Lima, Perú