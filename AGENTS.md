# ⚙️ AGENTS.md - SIGEMA Backend (Hotel Maintenance Management System)

Este documento sirve como guía arquitectónica, técnica y operativa para desarrolladores y agentes de IA que interactúan, extienden o mantienen la codebase de **SIGEMA Backend**.

---

## 📌 Visión General del Proyecto

**SIGEMA Backend** es el servicio REST encargado de la gestión centralizada de incidencias de mantenimiento hotelero, autenticación, perfiles, analíticas ejecutivas y suscripciones Push.

El proyecto está construido en **Go (Golang)** sobre el enrutador **Chi** (`github.com/go-chi/chi/v5`) y estructurado bajo **Arquitectura Hexagonal (Ports & Adapters)** para desacoplar el núcleo de negocio de los mecanismos de persistencia e infraestructura HTTP.

---

## 📐 Arquitectura Hexagonal (Ports & Adapters)

El código se organiza estrictamente en las siguientes capas dentro de `internal/`:

```text
hotels-management-backend-service/
├── cmd/
│   └── api/
│       └── main.go                 # Punto de entrada: Inyección de dependencias, conexión DB y servidor HTTP
├── internal/
│   ├── core/                       # Núcleo de la Aplicación (Lógica pura, independiente de frameworks)
│   │   ├── domain/                 # Entidades y modelos de dominio (User, Order, Filter, Report, Notification)
│   │   ├── ports/                  # Interfaces y Contratos Go (repositories.go, services.go)
│   │   └── services/               # Implementación de Casos de Uso (Auth, Order, Filter, Report, Notification)
│   └── adapters/                   # Adaptadores de Infraestructura y Transporte
│       ├── handlers/               # Adaptadores HTTP / Handlers REST (Chi) y suite de tests (handlers_test.go)
│       └── repository/             # Adaptadores de Persistencia
│           ├── postgres/           # Repositorio PostgreSQL (Neon DB) con InitSchemaAndSeed
│           └── mock/               # Repositorio Mock en memoria (Thread-safe, para unit tests)
├── render.yaml                     # Configuración de despliegue en Render Cloud
├── AGENTS.md                       # Guía técnica para Agentes de IA y desarrolladores
├── go.mod                          # Definición del módulo de Go
└── go.sum                          # Checksums de dependencias
```

### 🔍 Reglas de Dependencia:
1. **`domain`**: Modelos puros sin dependencias externas ni internas.
2. **`ports`**: Contratos Go que dependen exclusivamente del paquete `domain`.
3. **`services`**: Lógica de negocio que implementa `ports/services.go` y consume abstracciones de `ports/repositories.go`.
4. **`adapters`**: 
   - **`postgres/`**: Implementación de producción para PostgreSQL (Neon DB).
   - **`mock/`**: Implementación ligera thread-safe en memoria para pruebas.
   - **`handlers/`**: Adaptador primario HTTP REST usando Chi.
5. **`cmd/api/main.go`**: Punto de ensamble donde se leen variables de entorno, se conecta la DB de producción y se inyectan las dependencias en cascada.

---

## 🛠️ Especificación Completa de Endpoints (`/v1/...`)

El servicio expone 13 endpoints principales bajo el prefijo `/v1/` más un probe de salud `/health`:

### 1. Autenticación y Usuarios
- `POST /v1/auth/login`: Autentica credenciales (`username`, `password`) y retorna token JWT con datos del usuario.
- `GET /v1/auth/me`: Retorna los datos del usuario actualmente autenticado según su Bearer token.
- `POST /v1/auth/users`: Registra un nuevo usuario en la base de datos (`201 Created`).

### 2. Perfil
- `PUT /v1/profile`: Actualiza los datos de perfil del usuario autenticado (`name`, `avatarUrl`).

### 3. Filtros Dinámicos
- `GET /v1/filters`: Retorna opciones disponibles para selectores del frontend (`statusOptions`, `priorityOptions`, `locationOptions`, `failureTypeOptions`).

### 4. Órdenes de Servicio e Incidencias
- `GET /v1/orders`: Lista órdenes filtradas opcionalmente vía query params (`status`, `priority`, `location`, `failureType`).
- `GET /v1/orders/{id}`: Detalle de una orden específica por su ID.
- `POST /v1/orders`: Registra una nueva orden de servicio (`201 Created`).
- `PATCH /v1/orders/{id}/status`: Actualiza estado (`PENDING`, `IN_PROGRESS`, `RESOLVED`) y asigna operador.

### 5. Reportes y Analíticas
- `GET /v1/reports/summary`: Resumen de KPIs ejecutivos (total incidencias, tiempo promedio de resolución, sector crítico, % éxito).
- `GET /v1/reports/recurring`: Ranking de incidencias más frecuentes.
- `POST /v1/reports/export`: Genera y exporta el conjunto de datos de órdenes filtradas para reporte.

### 6. Notificaciones Push
- `POST /v1/notifications/subscribe`: Registra suscripción Web Push / FCM del cliente.

### 7. Infraestructura
- `GET /health`: Liveness probe para monitoreo de estado del servicio (`200 OK`).

---

## ⚙️ Variables de Entorno y Configuración

| Variable | Descripción | Valor por Defecto / Ejemplo |
| :--- | :--- | :--- |
| `DATABASE_URL` | Cadena de conexión PostgreSQL (Requerida en producción) | `postgres://user:pass@ep-xyz.neon.tech/neondb?sslmode=require` |
| `PORT` | Puerto de escucha HTTP | `8080` |

---

## 🧪 Pruebas Unitarias e Integrales

El proyecto cuenta con 13 suites de pruebas automatizadas en `internal/adapters/handlers/handlers_test.go` que validan cada endpoint REST utilizando el adaptador `mock`.

### Comandos de Desarrollo:

```bash
# Ejecutar todas las pruebas unitarias e integrales
go test -v ./...

# Ejecutar el servidor en modo desarrollo
go run ./cmd/api

# Compilar el binario del proyecto
go build -o sigema-api ./cmd/api
```

---

## 🤖 Instrucciones para Agentes de IA

Cuando trabajes en este proyecto:
1. **Preserva la Arquitectura Hexagonal**: NUNCA importes adaptadores (`internal/adapters/...`) dentro del dominio o servicios core (`internal/core/...`).
2. **Flujo de Modificación**:
   - 1º Definir/modificar entidad en `domain/`
   - 2º Actualizar contrato en `ports/`
   - 3º Implementar en `services/`
   - 4º Implementar persistencia en `postgres/` y en `mock/`
   - 5º Crear/actualizar handler HTTP en `handlers/`
   - 6º Registrar endpoint en `router.go`
3. **Manejo de Errores & Respuestas HTTP**: Retorna JSON estructurado con códigos apropiados (`400 Bad Request`, `401 Unauthorized`, `404 Not Found`, `500 Internal Error`).
4. **Verificación Obligatoria**: Tras realizar cualquier cambio, ejecuta `go test -v ./...` y confirma que los 13 test suites sigan pasando en verde.
