# ⚙️ AGENTS.md - SIGEMA Backend (Hotel Maintenance Management System)

Guía de arquitectura y de trabajo para desarrolladores y agentes de IA que mantienen o amplían **SIGEMA Backend**.

Los contratos de la API (requests, responses, errores y ejemplos) están en **[`docs/api.md`](docs/api.md)**. Las reglas de Ken-Fix (plan de revisión de habitaciones, importador y aviso diario) están en **[`docs/kenfix.md`](docs/kenfix.md)**.

---

## 📌 Visión general

SIGEMA Backend es el servicio REST de mantenimiento hotelero **multi-hotel**. Cada usuario pertenece a un hotel y solo ve los datos de ese hotel. Módulos:

- autenticación (bcrypt + JWT), usuarios y hoteles;
- órdenes de servicio con número por hotel, historial y fotos;
- check list diario, rutina de agua caliente (SAC), rutina piscina y estándares;
- equipos;
- consumos de gas y agua;
- libro de novedades;
- Ken-Fix: plan de revisión preventiva de habitaciones, bloqueos y aviso diario «se bloquean hoy»;
- pantalla de Inicio;
- reportes;
- avisos push (FCM) y avisos dentro de la app (campanita).

Stack: **Go** + **Chi** (`github.com/go-chi/chi/v5`) + **PostgreSQL (Neon)** con `lib/pq`, migraciones con **goose**, **Firebase** (FCM) y fotos en **Amazon S3** (o Firebase Storage), en **Arquitectura Hexagonal (Ports & Adapters)**.

---

## 📐 Arquitectura

```text
cmd/
  api/main.go            # Arma todo: config, DB, verificación de esquema, repos → services → handlers, servidor
  migrate/main.go        # CLI de migraciones (status, up, up-to N, down, down-to N, seed, create-superadmin)
  jobs/main.go           # Tareas programadas: `jobs kenfix-daily` (aviso diario de Ken-Fix, timer cada 15 min)
internal/
  core/                  # Núcleo: no importa nada de adapters
    domain/              # Entidades, validaciones puras, errores tipados (errors.go), cuentas (consumo, rangos)
    ports/               # Interfaces: repositories.go, services.go, infra.go (hasher, tokens, storage, push, clock)
    services/            # Casos de uso: auth, users, hotels, catalogs, orders, controls, consumption, logbook, kenfix, home, reports, notifications
  adapters/
    handlers/            # HTTP (Chi): router.go, middleware.go (auth, request id, logs), handlers y tests
    repository/
      postgres/          # Repos de producción, migraciones (migrations/*.sql + migrations.go), seed de desarrollo
      mock/              # Repos en memoria thread-safe (un Store con mutex) para los tests
    security/            # bcrypt y JWT HS256
    firebase/            # FCM y Storage (URLs firmadas)
    s3storage/           # Fotos en un bucket privado de S3 (URLs prefirmadas de 1 hora)
docs/api.md              # Contratos de la API para el front
docs/kenfix.md           # Reglas de Ken-Fix, formato del importador, timer del aviso diario
deploy/aws/              # Deploy en la EC2 (servicios y timer de systemd, script de deploy, sitio de Caddy)
render.yaml              # Deploy en Render (respaldo)
```

### Reglas de dependencia

1. `domain` no depende de nada interno (solo la biblioteca estándar).
2. `ports` depende solo de `domain`.
3. `services` implementa `ports/services.go` y usa las interfaces de `ports`. **Nunca importa `adapters`.**
4. `adapters` implementa los puertos: `postgres` en producción, `mock` en tests, `handlers` del lado HTTP.
5. `cmd/api/main.go` es el único lugar donde se arman las dependencias.

---

## 🏨 Multi-hotel y seguridad (no negociable)

- **Principal por pedido.** El middleware `Authenticate` valida el JWT y vuelve a leer el usuario en la base. Pone en el contexto un `domain.Principal{UserID, HotelID, Role}`. Los services lo reciben como primer argumento después de `ctx`.
- **El hotel sale del token.** Nunca se lee `hotel_id` del body ni de la query. La única excepción es un SUPERADMIN que elige hotel con el header `X-Hotel-Id`.
- **Cada método de repositorio recibe `hotelID` y lo usa en el `WHERE`.** Un recurso de otro hotel responde **404**, nunca 403, así no se revela que existe. Las referencias que vienen del cliente (sector, técnico, plantilla, ítem) se validan contra el hotel en el service.
- **Roles.** Se controlan en cada service con `p.Require(...)`, `p.RequireHotel()` o `p.RequireInHotel(...)`. SUPERADMIN tiene los permisos de ADMIN sobre el hotel que eligió. APPLICANT solo ve sus órdenes.
- **Contraseña temporal.** Con `must_change_password`, el token solo sirve para `/auth/me` y `/auth/change-password`; cualquier otro pedido responde 403 `PASSWORD_CHANGE_REQUIRED`.
- **Errores.** Los services devuelven `domain.Error` (`Validation`, `FieldError`, `NotFound`, `Forbidden`, `Conflict`, …). `handlers/utils.go` los traduce a 400/401/403/404/409/413/503. Cualquier otro error es un 500 con mensaje genérico: **nunca** se devuelve el mensaje de la base. Si el cliente cortó el pedido (`context.Canceled`), se responde 499 y se loguea como INFO. `postgres/pgutil.go → mapErr` traduce los códigos de Postgres.
- **Logs.** slog en JSON, con `request_id`, `user_id` y `hotel_id`. **Nunca** se loguean contraseñas, tokens, cuerpos de pedidos ni fotos.
- **Listados.** Todo listado tiene `LIMIT`. Los paginados usan cursor (`?before=`): los nuevos responden `{items, nextCursor}`; `/orders` y `/users` mantienen el array y mandan el cursor en el header `X-Next-Cursor`.
- **POST idempotentes.** En controles, consumos y novedades el `id` es un UUID que genera el cliente. Se inserta con `ON CONFLICT (id) DO NOTHING`. La primera vez responde 201; si ya existía en el hotel, 200; si el `id` es de otro hotel, 409 `ID_TAKEN`.

---

## 🗄️ Base de datos y migraciones

- Las migraciones son versionadas y van embebidas en el binario: `internal/adapters/repository/postgres/migrations/NNNNN_nombre.sql`, con `-- +goose Up` y `-- +goose Down`. Las que necesitan variables de entorno son migraciones Go en `migrations.go` (versiones 3 y 5).
- **La API no migra sola.** Al arrancar verifica que el esquema esté al menos en `postgres.RequiredSchemaVersion`. Si una migración nueva es de expansión y la API la necesita, **subí ese número**.
- **Expansión y contracción.**
  - Tanda A (00001–00012) se aplica **antes** del deploy y es aditiva: columnas nullable, tablas nuevas, backfill.
  - Tanda B (00013, contracción) se aplica **después** del deploy: NOT NULL, UNIQUE, CHECK.
  - 00014 (rutina piscina) es de expansión: amplía CHECK y agrega datos. Se aplica **antes** del deploy.
  - 00015 (avisos de la campanita) es de expansión: tabla nueva. Se aplica **antes** del deploy.
  - 00016 (habitación fuera de servicio en las órdenes) es de expansión: columna `room_out_of_service BOOLEAN NOT NULL DEFAULT false`. Se aplica **antes** del deploy.
  - 00017 (Ken-Fix) es de expansión: tablas `kenfix_*`, CHECK ampliados de fotos (`KENFIX_REVIEW`) y campanita (`KENFIX_BLOCKS_TODAY`) y un paso más en `sigema_provision_hotel`. Se aplica **antes** del deploy y `RequiredSchemaVersion` es 17. No carga habitaciones de ningún hotel.
  - 00018 (cocinas del hotel) es de expansión: columna `hotels.kitchens INT NOT NULL DEFAULT 1` (de 1 a 50), para el gas por cocina y día. Se aplica **antes** del deploy y `RequiredSchemaVersion` es 18. La cantidad real de cada hotel se carga con `PATCH /v1/hotels/{id}`, nunca en la migración.
  - Nunca se borran columnas en la misma migración que las reemplaza.
- **Primero en una rama de Neon.** Toda migración se prueba en una rama creada desde producción, con `go run ./cmd/migrate up-to N` y los tests de integración. Recién después, y con OK explícito, se aplica en producción.
- **Convenciones.**
  - Tablas nuevas con `UUID` (`gen_random_uuid()`, o el id que genera el cliente). `users.id` y `orders.id` siguen siendo texto.
  - Toda tabla con datos de un hotel tiene `hotel_id NOT NULL` y un índice que empieza por `hotel_id`.
  - `TIMESTAMPTZ` para instantes, `DATE` (día local del hotel) para fechas de día, `NUMERIC` para lecturas y rangos.
- **Aprovisionamiento de hoteles.** `sigema_provision_hotel(hotel)` carga los catálogos, equipos, plantillas de control y medidores por defecto. Lo llama `POST /v1/hotels`. Un módulo nuevo con datos por defecto lo extiende con `CREATE OR REPLACE` en su migración, y lo mismo hace en `mock/store.go` (`provisioners`).
- **Datos derivados no se guardan.** El consumo se calcula con `LEAD()` (el gas por cocina y día con `hotels.kitchens`), y los reportes desde `orders`. Los indicadores (`GET /reports/kpis`) se calculan en `domain/kpi.go` a partir de las órdenes que devuelve `ReportRepository.OrderFacts`.
- **Seed de desarrollo.** `go run ./cmd/migrate seed` (se niega a correr con `APP_ENV=production`) carga dos hoteles y usuarios de cada rol (contraseña `sigema-dev-123`), más datos de ejemplo de cada módulo (`devseed_*.go`).
- **Repo público.** Ningún dato real de un hotel (números de habitación, nombres, uso) en migraciones, seeds, tests ni docs: se usan datos genéricos.

---

## ⚙️ Variables de entorno

| Variable | Dónde | Descripción |
| :--- | :--- | :--- |
| `DATABASE_URL` | API, migrate y jobs | Conexión a PostgreSQL (requerida). |
| `JWT_SECRET` | API | Al menos 32 caracteres aleatorios (requerida). En Render con `sync: false`. |
| `JWT_TTL` | API | Duración del token (por defecto `12h`). |
| `PORT` | API | Puerto HTTP (por defecto `8080`). |
| `CORS_ALLOWED_ORIGINS` | API | Orígenes del front separados por coma. Si está vacía: `localhost:3000`, el front en Vercel y la app Capacitor (`handlers.DefaultAllowedOrigins`). Sin comodines. |
| `APP_ENV` | API y migrate | `production` bloquea el seed de desarrollo y los tests de integración. |
| `FIREBASE_CREDENTIALS_JSON` / `FIREBASE_CREDENTIALS_FILE` | API y jobs | Cuenta de servicio de Firebase. Sin ella, los push quedan en el log. |
| `PHOTOS_S3_BUCKET` / `PHOTOS_S3_REGION` | API | Bucket privado de S3 para las fotos y su región (si falta la región, usa `AWS_REGION`). Si está, manda sobre Firebase Storage. Credenciales: las del SDK de AWS (en la EC2, el rol de la instancia). |
| `FIREBASE_STORAGE_BUCKET` | API | Bucket de Firebase Storage para las fotos, si no hay `PHOTOS_S3_BUCKET`. Sin ninguno de los dos, las fotos de órdenes van en `photo_base64` (compatibilidad) y las de novedades, controles y Ken-Fix no se pueden subir. |
| `INITIAL_HOTEL_NAME`, `INITIAL_HOTEL_ROOMS`, `INITIAL_HOTEL_SLUG`, `INITIAL_HOTEL_CITY` | migrate (solo la primera vez) | Hotel al que se asignan los datos que ya existían. |
| `MIGRATION_TEMP_PASSWORD` | migrate (solo la primera vez) | Contraseña temporal para los usuarios sin contraseña (mínimo 8 caracteres). **Nunca en el código ni en git.** |
| `SUPERADMIN_USERNAME`, `SUPERADMIN_NAME`, `SUPERADMIN_PASSWORD` | `migrate create-superadmin` | Primer SUPERADMIN (tiene que cambiar la contraseña al entrar). |
| `TEST_DATABASE_URL` | tests | Base descartable para los tests de integración de `postgres`. |

En AWS las variables viven en `/etc/sigema/sigema.env` de la instancia (o en Parameter Store, `/sigema/prod/*`) y el JSON de Firebase en `/etc/secrets/`. Ver [`deploy/aws/README.md`](deploy/aws/README.md).

---

## 🧪 Pruebas

- `internal/adapters/handlers/*_test.go` prueban la API completa sobre los repos `mock`: camino feliz, validaciones, permisos por rol, aislamiento entre hotel A y B, contraseña incorrecta, token vencido o con firma inválida, números de orden concurrentes, POST idempotentes, fotos, Inicio y reportes. `kenfix_test.go` cubre el plan, la regla de los 14 días, bloqueos, vacantes, orden de prioridad, importador y la ventana del aviso diario (con reloj fijo).
- `internal/core/domain/*_test.go` prueban la cuenta del consumo (incluida ocupación 0 y cambio de medidor) y las validaciones de lecturas.
- `internal/adapters/repository/postgres/integration_test.go` corre contra Postgres real **solo si** hay `TEST_DATABASE_URL`. Cubre migraciones up/down/up, hotel nuevo aprovisionado, números concurrentes, idempotencia, `LEAD()` y reportes.

```bash
go test -race ./...                                    # unitarias y de API (sin base)
TEST_DATABASE_URL='postgres://…rama-neon…' go test ./internal/adapters/repository/postgres/ -run Integration -v
go run ./cmd/migrate status                            # estado de migraciones (DATABASE_URL)
go run ./cmd/migrate up-to 12                          # tanda A, antes del deploy
go run ./cmd/migrate up                                # tanda B, después del deploy
go run ./cmd/api                                       # servidor
go run ./cmd/jobs kenfix-daily                         # aviso diario de Ken-Fix (una corrida)
go build -o sigema-api ./cmd/api
```

---

## 🤖 Instrucciones para agentes de IA

1. **Preservá la arquitectura hexagonal.** Nunca importes `internal/adapters/...` desde `internal/core/...`.
2. **Flujo para un cambio:**
   1. Entidad y validaciones en `domain/`.
   2. Contrato en `ports/`.
   3. Caso de uso en `services/`, con el chequeo de rol y hotel.
   4. Migración nueva (nunca edites una ya aplicada), repo en `postgres/` y en `mock/`.
   5. Handler en `handlers/`.
   6. Ruta en `router.go` y armado en `cmd/api/main.go` y `handlers/helpers_test.go`.
   7. Tests, incluido el aislamiento entre hoteles.
   8. `docs/api.md`.
3. **Todo pasa por el hotel.** Repos con `hotelID` en el `WHERE`, 404 para lo ajeno, `hotel_id` nunca del body.
4. **Migraciones.** Expandir, desplegar, contraer. Nunca corras una migración contra producción sin probarla en una rama de Neon y sin OK explícito.
5. **Verificación obligatoria.** Después de cualquier cambio, corré `gofmt -l .`, `go vet ./...` y `go test -race ./...`, y confirmá que todo pase.
