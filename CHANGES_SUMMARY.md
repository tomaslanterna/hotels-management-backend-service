# 📝 Resumen de Cambios e Integración - SIGEMA Backend

> **Histórico.** Este resumen describe la versión anterior (un solo hotel, sin contraseñas). La API actual está en [`docs/api.md`](docs/api.md) y la arquitectura en [`AGENTS.md`](AGENTS.md).

Este documento contiene el registro completo de la arquitectura, cambios realizados e integración entre el backend **`hotels-management-backend-service`** (Go - Arquitectura Hexagonal - PostgreSQL Neon) y el frontend **`hotel-management-web-app`** (Next.js).

---

## 📌 Visión General del Estado Actual

- **Backend en Go**: Conectado a la base de datos **PostgreSQL en Neon (Cloud)**.
- **Base de Datos PostgreSQL (Neon)**: Esquemada y poblada automáticamente con usuarios, filtros, órdenes e incidencias recurrentes.
- **Repositorio de GitHub del Backend**: [`https://github.com/tomaslanterna/hotels-management-backend-service.git`](https://github.com/tomaslanterna/hotels-management-backend-service.git)

---

## 🔗 1. Endpoints Soportados

| Caso de Uso / Módulo | Endpoint Backend | Adaptador PostgreSQL |
| :--- | :--- | :--- |
| **Filtros Dinámicos** | `GET /v1/filters` | `internal/adapters/repository/postgres/postgres_filter_repository.go` |
| **Listar Órdenes** | `GET /v1/orders` | `internal/adapters/repository/postgres/postgres_order_repository.go` |
| **Detalle de Orden** | `GET /v1/orders/{id}` | `internal/adapters/repository/postgres/postgres_order_repository.go` |
| **Crear Orden** | `POST /v1/orders` | `internal/adapters/repository/postgres/postgres_order_repository.go` |
| **Cambiar Estado** | `PATCH /v1/orders/{id}/status` | `internal/adapters/repository/postgres/postgres_order_repository.go` |
| **KPIs de Reportes** | `GET /v1/reports/summary` | `internal/adapters/repository/postgres/postgres_report_repository.go` |
| **Incidencias Recurrentes** | `GET /v1/reports/recurring` | `internal/adapters/repository/postgres/postgres_report_repository.go` |
| **Exportar Reportes** | `POST /v1/reports/export` | `internal/adapters/repository/postgres/postgres_report_repository.go` |
| **Perfil de Usuario** | `PUT /v1/profile` | `internal/adapters/repository/postgres/postgres_user_repository.go` |
| **Obtener Perfil Actual** | `GET /v1/auth/me` | `internal/adapters/repository/postgres/postgres_user_repository.go` |
| **Notificaciones Push** | `POST /v1/notifications/subscribe` | `internal/adapters/repository/postgres/postgres_notification_repository.go` |

---

## 🗄️ 2. Base de Datos en la Nube (Neon PostgreSQL)

- **Región**: `us-east-1` (N. Virginia, EE. UU.)
- **Cadena de Conexión**:
  ```text
  postgresql://<user>:<password>@<host>/<dbname>?sslmode=require
  ```

---

## ⚡ Comandos Útiles

```bash
# Probar backend unitariamente
go test -v ./...

# Correr servidor backend Go
go run ./cmd/api
```
