# AGENTS.md - SIGEMA Backend (Hotel Maintenance Management System)

Este documento sirve como guía arquitectónica y operativa para desarrolladores y agentes de IA que interactúan, amplían o mantienen la codebase del sistema **SIGEMA Backend**.

---

## 📌 Visión General del Proyecto

**SIGEMA** (Sistema de Gestión de Mantenimiento Hotelero) es el servicio backend encargado de gestionar las incidencias, solicitudes de mantenimiento, analíticas y perfilamiento de usuarios dentro de una infraestructura hotelera.

El servicio está construido en **Go (Golang)** utilizando el enrutador **Chi** (`github.com/go-chi/chi/v5`) y estructurado siguiendo **Arquitectura Hexagonal (Ports & Adapters)** para garantizar un desacoplamiento total entre la lógica de negocio y las tecnologías de infraestructura/transporte.

---

## 📐 Arquitectura Hexagonal (Ports & Adapters)

El proyecto organiza sus componentes dentro del directorio `internal/` respetando estrictamente la separación de responsabilidades:

```text
hotels-management-backend-service/
├── cmd/
│   └── api/
│       └── main.go                 # Punto de entrada: Inyección de dependencias y servidor HTTP
├── internal/
│   ├── core/                       # Núcleo de la Aplicación (Lógica pura, independiente del framework)
│   │   ├── domain/                 # Entidades y structs puras (User, Order, Filter, Report, Notification)
│   │   ├── ports/                  # Contratos e Interfaces Go (Repositories y Services)
│   │   └── services/               # Implementación de Casos de Uso / Lógica de Negocio
│   └── adapters/                   # Adaptadores de Infraestructura y Transporte
│       ├── handlers/               # Adaptadores HTTP / REST Handlers (Chi)
│       └── repository/
│           └── mock/               # Adaptadores de Persistencia Mock en memoria (Thread-safe)
├── AGENTS.md                       # Documentación y guía para agentes de IA
├── go.mod                          # Módulo de Go
└── go.sum                          # Checksums de dependencias
```

### Reglas de Dependencia:
1. **`domain`**: No depende de ningún paquete interno ni externo.
2. **`ports`**: Depende únicamente del paquete `domain`.
3. **`services`**: Implementa los puertos definidos en `ports/services.go` y consume interfaces de `ports/repositories.go`.
4. **`adapters`**: Implementa los adaptadores primarios (HTTP Handlers) y secundarios (Repositorios Mock).
5. **`cmd/api`**: Une todas las capas inyectando las dependencias en cascada (Repository -> Service -> Handler -> Router).

---

## 🛠️ Especificación de Endpoints (`/v1/...`)

El servicio expone 12 endpoints principales bajo el prefijo `/v1/` más un endpoint de control de salud `/health`:

### 1. Autenticación y Perfil
- `POST /v1/auth/login`: Autentica un usuario (`username`, `password`) y retorna un token JWT mock junto con los datos del usuario.
- `GET /v1/auth/me`: Retorna los datos del usuario actualmente autenticado.
- `PUT /v1/profile`: Actualiza los datos de perfil del usuario (`name`, `avatarUrl`).

### 2. Filtros Dinámicos
- `GET /v1/filters`: Retorna las opciones disponibles para los selectores dinámicos del frontend (`statusOptions`, `priorityOptions`, `locationOptions`, `failureTypeOptions`).

### 3. Órdenes de Servicio e Incidencias
- `GET /v1/orders`: Lista órdenes de servicio con filtrado opcional vía query params (`status`, `priority`, `location`, `failureType`).
- `GET /v1/orders/{id}`: Obtiene el detalle de una orden específica por su ID.
- `POST /v1/orders`: Registra una nueva orden de servicio (`201 Created`).
- `PATCH /v1/orders/{id}/status`: Actualiza el estado de la orden (`PENDING`, `IN_PROGRESS`, `RESOLVED`) y asigna opcionalmente a un operador/técnico.

### 4. Reportes y Analíticas
- `GET /v1/reports/summary`: Resumen de KPIs y métricas del mes actual (total de incidencias, tiempo promedio de resolución, sector más afectado y porcentaje de éxito).
- `GET /v1/reports/recurring`: Incidencias recurrentes ordenadas por ranking de frecuencia.
- `POST /v1/reports/export`: Genera y exporta el listado de órdenes filtradas listas para reporte.

### 5. Notificaciones Push
- `POST /v1/notifications/subscribe`: Registra una suscripción Web Push FCM del cliente.

### 6. Sistema / Infraestructura
- `GET /health`: Endpoint de liveness probe para verificar que el servicio está activo (`200 OK`).

---

## ⚙️ Configuración y CORS

- **Origen Permitido (CORS)**: Habilitado explícitamente para el frontend en Next.js (`http://localhost:3000` y `http://127.0.0.1:3000`).
- **Puerto del Servidor**: Escucha en el puerto definido por la variable de entorno `PORT` (por defecto `:8080`).
- **Graceful Shutdown**: Manejo de interrupciones de SO (`SIGINT`, `SIGTERM`) con timeout de 5 segundos para liberar recursos adecuadamente.

---

## 🧪 Pruebas y Verificación

Todas las rutas cuentan con pruebas unitarias e integrales en [handlers_test.go](file:///Users/tomaslanterna/Documents/Proyectos/hotels-management-backend-service/internal/adapters/handlers/handlers_test.go).

### Comandos de Desarrollo:

- **Ejecutar el servidor en desarrollo**:
  ```bash
  go run ./cmd/api
  ```

- **Ejecutar la suite de pruebas unitarias/integrales**:
  ```bash
  go test -v ./...
  ```

- **Compilar el binario del proyecto**:
  ```bash
  go build -o sigema-api ./cmd/api
  ```

---

## 🤖 Instrucciones para Agentes de IA

Cuando trabajes en este proyecto:
1. **Preserva la Arquitectura Hexagonal**: Nunca importes adaptadores (`internal/adapters/...`) dentro de la capa del core (`internal/core/...`).
2. **Definición de Contratos Primero**: Si agregas una nueva funcionalidad, primero define los modelos en `domain/`, luego las interfaces en `ports/`, después implementa la lógica en `services/`, la persistencia en `adapters/repository/`, y finalmente los handlers en `adapters/handlers/`.
3. **Manejo de Errores y Validaciones**: Garantiza responder con códigos HTTP coherentes (400 para JSON inválido o campos requeridos faltantes, 404 para entidades no encontradas, 500 para errores internos).
4. **Mantener Pruebas Actualizadas**: Tras modificar un handler o servicio, ejecuta `go test -v ./...` para validar que ningún contrato existente se haya roto.
