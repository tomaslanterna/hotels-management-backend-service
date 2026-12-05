# SIGEMA API v1: contratos

Base: `https://<host>/v1`. Todo es JSON (`Content-Type: application/json`), salvo la subida de fotos (multipart) y la exportación CSV.

## Para el front: qué cambia

1. **Login con contraseña real y token JWT.** Mandá el token en `Authorization: Bearer <token>` en todos los pedidos. Ya no hay usuario por defecto: sin token, la respuesta es `401`.
2. **Cambio de contraseña obligatorio.** Si `mustChangePassword` es `true` (en el login o en `/auth/me`), el token solo sirve para `GET /auth/me` y `POST /auth/change-password`. Cualquier otro pedido responde `403` con `code: "PASSWORD_CHANGE_REQUIRED"`. Mostrá la pantalla de cambio de contraseña y guardá el token nuevo que devuelve.
3. **Token vencido.** Un `401` con `code: "TOKEN_EXPIRED"` significa volver al login.
4. **Número de orden.** Mostrá `#{order.number}`, no `#{order.id}`. Las órdenes nuevas tienen un UUID como `id`; el número es correlativo por hotel.
5. **Fotos.** `photos[]` (URLs firmadas que vencen en 1 hora) reemplaza a `photoBase64`. Para subir una foto, usá `POST /orders/{id}/attachments` (multipart). `photoBase64` sigue llegando en las órdenes viejas, y se acepta al crear o editar mientras Storage no esté configurado.
6. **Selector de técnicos.** Usá `GET /technicians`. `GET /users` es solo para ADMIN.
7. **Listados nuevos.** Devuelven `{ "items": [...], "nextCursor": "..." }`. Para la página siguiente, mandá `?before=<nextCursor>`. `GET /orders` y `GET /users` siguen devolviendo un array, y el cursor viene en el header `X-Next-Cursor`.
8. **POST desde el celular (offline).** En controles, consumos y novedades, generá el `id` (UUID v4) en el cliente y reusalo si reintentás. La primera vez la respuesta es `201`; si el pedido ya se había guardado, `200` con el mismo recurso.
9. **El hotel no se elige en el front.** Sale del token. Solo un SUPERADMIN manda `X-Hotel-Id: <uuid>` para trabajar sobre un hotel.

## Errores

Todos los errores tienen esta forma:

```json
{ "status": "error", "code": "VALIDATION", "field": "occupiedRooms", "message": "las habitaciones ocupadas tienen que estar entre 0 y el total del hotel" }
```

| HTTP | `code` | Cuándo |
| --- | --- | --- |
| 400 | `VALIDATION` (o uno específico: `HOTEL_REQUIRED`, `READING_DECREASED`) | Datos inválidos. `field` dice qué campo. |
| 401 | `TOKEN_MISSING`, `TOKEN_EXPIRED`, `TOKEN_INVALID`, `USER_INACTIVE`, `HOTEL_INACTIVE`, `INVALID_CREDENTIALS` | Falta el token, es inválido o venció, el usuario o el hotel están desactivados, o el usuario o la contraseña son incorrectos. |
| 403 | `FORBIDDEN` | El rol no tiene permiso. |
| 403 | `PASSWORD_CHANGE_REQUIRED` | Primero hay que cambiar la contraseña. |
| 404 | `NOT_FOUND` | No existe, **o es de otro hotel**. |
| 409 | `DUPLICATE`, `ID_TAKEN`, `NOT_PENDING`, `CONFLICT` | Ya existe, el id es de otro hotel, la novedad ya está resuelta, etc. |
| 413 | `TOO_LARGE` | El cuerpo o la foto superan el límite. |
| 503 | `UNAVAILABLE` | Storage no está configurado (fotos). |
| 500 | `INTERNAL` | Error interno. El mensaje es genérico; el detalle queda en el log con el `X-Request-Id`. |

Cada respuesta trae `X-Request-Id`. Si el cliente manda uno, se reutiliza.

## Roles

| Rol | Puede |
| --- | --- |
| `SUPERADMIN` | Gestionar hoteles. Tiene los permisos de ADMIN sobre el hotel que elige con `X-Hotel-Id`. |
| `ADMIN` | Todo lo de su hotel: usuarios, catálogos, equipos, estándares y reportes. |
| `TECHNICIAN` | Órdenes (ver todas, cambiar estado), controles, consumos, novedades, Inicio. |
| `APPLICANT` | Crear órdenes y ver solo las suyas. Puede editarlas o cancelarlas mientras estén pendientes. Lee el libro de novedades (sin anotar ni resolver). En Inicio ve solo sus contadores. |

Fechas: los instantes van en RFC 3339 (`2026-06-10T12:30:00Z`). Las fechas de día (`date`, `localDate`, `from`, `to`) van como `AAAA-MM-DD`, en la zona horaria del hotel (`hotel.timezone`, por defecto `America/Montevideo`).

---

## Autenticación y perfil

### `POST /auth/login` (público)

```json
{ "username": "tecnico", "password": "••••••••" }
```

`200`:

```json
{
  "token": "eyJhbGciOiJIUzI1NiIs...",
  "expiresAt": "2026-06-11T00:30:00Z",
  "mustChangePassword": false,
  "user": { "id": "usr-tecnico", "hotelId": "1111…", "name": "Carlos Gómez", "username": "tecnico", "role": "TECHNICIAN",
            "roleTitle": "Técnico de Mantenimiento", "cargo": "…", "avatarUrl": "…", "area": "…", "active": true,
            "mustChangePassword": false, "createdAt": "…" }
}
```

Errores: `401 INVALID_CREDENTIALS`, que es el mismo si el usuario no existe, la contraseña es incorrecta o el usuario está inactivo; `401 HOTEL_INACTIVE` si el hotel está desactivado.

El token es un JWT HS256 con `sub`, `hotel_id`, `role` y `exp`, y dura `JWT_TTL` (12 h). El rol y el hotel se vuelven a leer de la base en cada pedido: un usuario desactivado pierde el acceso enseguida.

### `GET /auth/me`

Devuelve el usuario y su hotel: `{ ...user, "hotel": { "id", "name", "slug", "totalRooms", "timezone" } }`.

### `POST /auth/change-password`

Body: `{ "currentPassword": "…", "newPassword": "…" }`. La contraseña nueva tiene que tener entre 8 y 72 caracteres y ser distinta de la actual. `200` devuelve una sesión nueva (misma forma que el login) con `mustChangePassword: false`.

### `PUT /profile`

Body: `{ "name": "…", "avatarUrl": "https://…" }`. Devuelve el usuario.

## Hoteles (SUPERADMIN)

| Método | Ruta | Body / respuesta |
| --- | --- | --- |
| GET | `/hotels?limit=&before=` | `{items, nextCursor}` de `Hotel` |
| POST | `/hotels` | `{ "name", "slug", "city"?, "totalRooms", "timezone"? }` responde `201 Hotel`. Crea el hotel con sus sectores, tipos de falla, equipos, plantillas de control y medidores por defecto. |
| PATCH | `/hotels/{id}` | `{ "name"?, "city"?, "totalRooms"?, "timezone"?, "active"? }` |

`Hotel`: `{ id, name, slug, city, totalRooms, timezone, active, createdAt }`. Un hotel inactivo no puede iniciar sesión.

## Usuarios del hotel (ADMIN)

| Método | Ruta | Notas |
| --- | --- | --- |
| GET | `/users?limit=&before=` | Array de `User`; cursor en `X-Next-Cursor`. |
| POST | `/users` (alias `/auth/users`) | `{ username, password, name, role: ADMIN\|TECHNICIAN\|APPLICANT, roleTitle?, cargo?, avatarUrl?, area? }` responde `201`. El usuario nuevo tiene que cambiar la contraseña al entrar. |
| PUT | `/users/{id}` (alias `/auth/users/{id}`) | Campos opcionales. `password` resetea la contraseña y obliga a cambiarla. `active: false` desactiva. Un ADMIN no puede cambiar su propio rol ni desactivarse. |
| DELETE | `/users/{id}` (alias) | Desactiva al usuario; no lo borra, porque sigue en el historial. |
| GET | `/technicians` | ADMIN o TECHNICIAN. `[ { id, name, role, avatarUrl } ]`: técnicos activos (rol TECHNICIAN), para asignar órdenes. Los admins no aparecen. |

## Catálogos

| Método | Ruta | Quién |
| --- | --- | --- |
| GET | `/filters` | Todos. `{ statusOptions, priorityOptions, locationOptions, failureTypeOptions }`; cada opción es `{ value, label, id? }`. |
| GET | `/sectors?includeInactive=` | Todos (`includeInactive` solo para ADMIN). `[ { id, name, position, active } ]` |
| POST / PATCH | `/sectors`, `/sectors/{id}` | ADMIN. `{ name?, position?, active? }` (`409 DUPLICATE` si el nombre ya existe) |
| GET / POST / PATCH | `/failure-types`, `/failure-types/{id}` | Igual que sectores. |

## Órdenes de servicio

`Order`:

```json
{ "id": "…", "number": 2590, "createdAt": "…", "updatedAt": "…", "resolvedAt": null,
  "status": "PENDING", "priority": "ALTA",
  "sectorId": "…", "sector": "Habitación", "placeDetail": "204", "location": "Habitación - 204",
  "failureTypeId": "…", "failureType": "Baño y Fontanería", "description": "…", "observations": "",
  "applicantId": "usr-colaborador", "applicantName": "Ana López", "assignedToId": null, "operatorName": null,
  "photoBase64": null, "photos": [ { "id", "contentType", "sizeBytes", "url", "createdAt" } ],
  "roomOutOfService": false }
```

`roomOutOfService`: la habitación queda bloqueada (no se puede vender) desde que se crea la orden hasta que se resuelve. Solo el staff lo puede marcar, al crear (`POST`) o al editar (`PUT`, cambiarlo genera un evento `EDITED`); un APPLICANT que lo manda recibe 403. Se usa en el indicador de horas-habitación fuera de servicio.

Estados: `PENDING`, `IN_PROGRESS`, `RESOLVED`, `REJECTED`. Prioridades: `ALTA`, `MEDIA`, `BAJA` (también se aceptan `HIGH`, `MEDIUM` y `LOW`).

| Método | Ruta | Notas |
| --- | --- | --- |
| GET | `/orders?status=&priority=&location=&sectorId=&failureType=&failureTypeId=&assignedTo=me&limit=&before=` | Array; cursor en `X-Next-Cursor`. Un APPLICANT recibe solo las suyas. `limit` es como máximo 500. |
| GET | `/orders/{id}` | `404` si es de otro hotel o, para un APPLICANT, si no es suya. |
| POST | `/orders` | `{ priority?, location \| sectorId + placeDetail?, failureType \| failureTypeId?, description, observations?, assignedToId? \| operatorName?, status?, photoBase64? }` responde `201 { status, id, number, message, order }`. El solicitante es el usuario del token. Solo el staff puede asignar o elegir el estado inicial. Avisa por push a mantenimiento. |
| PUT | `/orders/{id}` | Edición. El APPLICANT solo puede editar sus órdenes pendientes y solo cancelarlas (`status: REJECTED`). Genera eventos `EDITED`. |
| PATCH | `/orders/{id}/status` | Staff. `{ status, assignedToId? \| operatorName?, comment? }` responde `{ status, message, order }`. Genera eventos `STATUS_CHANGED` y `ASSIGNED` y avisa (campanita y push): asignada al técnico, resuelta al solicitante. Nadie recibe aviso de lo que hizo él mismo. |
| GET | `/orders/{id}/events` | Historial, del más nuevo al más viejo: `[ { id, kind: CREATED\|STATUS_CHANGED\|ASSIGNED\|EDITED\|COMMENT, fromStatus, toStatus, assignedToId, assignedToName, actorId, actorName, comment, createdAt } ]` |
| POST | `/orders/{id}/attachments` | Multipart, campo `file`: JPEG, PNG o WEBP, de hasta 5 MB y como máximo 10 por orden. Responde `201 Attachment`. |

## Controles: check list diario, rutina de agua caliente (SAC) y rutina piscina

Son para ADMIN y TECHNICIAN. Cada hotel tiene tres plantillas:

- **Check list diario** (`DAILY_CHECKLIST`), en los turnos `MORNING` y `NIGHT`. Registra ON/OFF del tablero y el generador, las bombas (presurización, elevadoras, cloacal, desagote), el sistema de incendio (bomba jockey y principal) y HVAC (aire acondicionado, inyección y extracción).
- **Rutina agua caliente (SAC)** (`HOT_WATER_ROUTINE`), en el turno `MORNING`, con tres secciones:
  - **Principal**: C1 y C2 (estado y temperatura, 55–65 °C), T3, T4, bomba de calor (estado, BC1, BC2), ACS (50–60 °C), OSE, y las bombas BSC1–3 y BPC1–3.
  - **Solar**: PS, T1, T2, BR1–3 (temperatura y estado), BIS1, BST1, BPS1, BPR1 y BPR2.
  - **Piscina**: C3, IS e IC (el agua caliente de la piscina).
- **Rutina piscina** (`POOL_ROUTINE`), en los turnos `MORNING` y `NIGHT` (uno a la mañana y otro a la tarde/noche). Es la planilla «Rutina - PISCINA PRINCIPAL»:

  | Sección | key | Ítem | Tipo |
  | --- | --- | --- | --- |
  | Agua | `num:ph` | pH | `NUMBER`, sin unidad, normal 7,2–7,6 |
  | Agua | `num:cl` | Cloro | `NUMBER`, ppm |
  | Agua | `num:temp` | Temperatura | `NUMBER`, °C |
  | Agua | `num:salt` | Sal | `NUMBER`, ppm (opcional) |
  | Equipos | `state:FILTRO`, `state:BOMBA`, `state:TE`, `state:CLOR` | Filtro, Bomba, Tablero eléctrico, Clorador | `STATE` `OK_FAIL` |
  | Equipos | `state:C3` | Caldera (la C3) | `STATE` `IN_SERVICE` |
  | Válvulas | `state:V-SKIM`, `state:V-ASP`, `state:V-FONDO` | Skimmer, Aspiración, Fondo | `STATE` `OPEN_CLOSED` |
  | Ajustes | `num:salt_add` | Sal agregada | `NUMBER`, kg (opcional) |
  | Ajustes | `num:ph_add` | Corrector de pH | `NUMBER`, L (opcional) |

  Los rangos son provisorios y se editan desde Estándares. Ningún ítem es obligatorio en la API: lo que no se manda queda sin dato. El control de la tarde lo manda el front con `shift: "NIGHT"` (sin `shift`, entre las 14 y las 20 sería `AFTERNOON` y no llenaría el turno de Inicio).

`ControlTemplate`: `{ id, type, name, expectedShifts, version, active, items: [ControlTemplateItem] }`

`ControlTemplateItem`: `{ id, templateId, key, section, equipmentId, label, kind: STATE|NUMBER|TEXT, stateOptions: ON_OFF|IN_SERVICE|OK_FAIL|OPEN_CLOSED|null, unit, normalMin, normalMax, position, active }`

Las claves (`key`) son estables y sirven para armar el formulario, por ejemplo `state:GEN`, `status:C1`, `temp:C1`, `pump:BSC1`, `num:ph`. Valores de estado (en mayúsculas o minúsculas):

| `stateOptions` | Valores |
| --- | --- |
| `ON_OFF` | `ON`, `OFF` |
| `IN_SERVICE` | `IN_SERVICE`, `OUT_OF_SERVICE` |
| `OK_FAIL` | `OK` (Bien), `FAIL` (Falla) |
| `OPEN_CLOSED` | `OPEN` (Abierta), `CLOSED` (Cerrada) |

| Método | Ruta | Notas |
| --- | --- | --- |
| GET | `/control-templates?type=&includeInactive=` | Array de plantillas con sus ítems. |
| GET | `/standards` | Ítems numéricos con su rango: `[ { itemId, templateId, templateType, templateName, section, key, label, unit, normalMin, normalMax } ]` |
| PATCH | `/control-template-items/{id}` | ADMIN. `{ label?, unit?, normalMin?, normalMax?, position?, active? }`; mandá `null` para borrar el mínimo, el máximo o la unidad. Solo los ítems `NUMBER` tienen rango. Sube la `version` de la plantilla. Los controles ya cargados conservan el estándar con el que se guardaron. |
| GET | `/control-runs?type=&from=&to=&limit=&before=&withValues=` | `{items, nextCursor}`. Son resúmenes, sin `values`; con `withValues=true` cada control trae sus `values` (nunca las fotos), por ejemplo para el historial de la piscina. |
| GET | `/control-runs/latest?type=` | `{ "run": ControlRun \| null }`, con valores. |
| GET | `/control-runs/{id}` | `ControlRun` con `values` y `photos`. |
| POST | `/control-runs` | Ver abajo. |
| POST | `/control-runs/{id}/attachments` | Foto (multipart `file`). |
| GET | `/equipment?includeInactive=` | `[ { id, system, code, name, sectorId, sector, active, createdAt } ]` |
| POST / PATCH | `/equipment`, `/equipment/{id}` | ADMIN. `{ system: ELECTRICAL\|PUMPS\|FIRE\|HVAC\|HOT_WATER\|SOLAR\|POOL, name, code?, sectorId?, active? }`. `null` en `code` o `sectorId` lo borra. `409` si se repite el nombre o el código. |

### `POST /control-runs`

```json
{
  "id": "3f1c…-uuid-generado-en-el-cliente",
  "type": "HOT_WATER_ROUTINE",
  "shift": "MORNING",
  "performedAt": "2026-06-10T12:30:00Z",
  "notes": "Caldera 1 un poco alta",
  "values": [
    { "key": "status:C1", "state": "IN_SERVICE" },
    { "key": "temp:C1", "number": 70 },
    { "itemId": "…", "state": "OFF" }
  ]
}
```

- Se puede mandar `templateId` en lugar de `type`.
- Cada valor identifica el ítem por `key` o por `itemId`. Hay que cargar al menos un valor; los ítems que no vienen quedan sin dato.
- `shift` es opcional. Si no viene, se deduce de la hora local: 06–14 `MORNING`, 14–20 `AFTERNOON`, 20–06 `NIGHT`.
- `performedAt` es opcional y por defecto es ahora. No puede ser futuro ni tener más de 7 días. `localDate` es el día local de `performedAt`.
- Respuestas: `201 ControlRun` la primera vez, `200` si el `id` ya se había guardado en este hotel, `409 ID_TAKEN` si el `id` es de otro hotel, `400` si un ítem no existe, se repite, o el estado o el número no corresponden al tipo.

`ControlRun`:

```json
{ "id", "type", "templateId", "templateName", "templateVersion", "operatorId", "operatorName", "shift",
  "performedAt", "localDate", "notes", "createdAt", "outOfRangeCount": 1, "downCount": 0,
  "values": [ { "itemId", "key", "section", "label", "kind", "state", "number", "text", "unit",
                "normalMin": 55, "normalMax": 65, "outOfRange": true } ],
  "photos": [] }
```

`downCount` cuenta los equipos en `OFF`, `OUT_OF_SERVICE` o `FAIL`. Las válvulas (`OPEN`/`CLOSED`) no cuentan.

## Consumos (gas y agua)

Son para ADMIN y TECHNICIAN. Cada hotel tiene los medidores `Gas` (m³) y `Agua` (m³).

| Método | Ruta | Notas |
| --- | --- | --- |
| GET | `/meters?includeInactive=` | `[ { id, kind: GAS\|WATER\|ELECTRICITY, name, unit, position, active } ]` |
| GET | `/consumption-readings?from=&to=` | `{ "items": [ConsumptionReading] }`, del día más nuevo al más viejo. Por defecto, los últimos 30 días; el rango puede ser de hasta 366 días. |
| GET | `/consumption-readings/latest` | `{ "reading": ConsumptionReading \| null }` |
| GET | `/consumption-readings/{id}` | `ConsumptionReading` |
| POST | `/consumption-readings` | Ver abajo. |

### `POST /consumption-readings`

```json
{
  "id": "uuid-del-cliente",
  "date": "2026-06-10",
  "occupiedRooms": 64,
  "readings": [
    { "meterId": "…gas…", "value": 12345.67 },
    { "meterId": "…agua…", "value": 4321.5, "meterReplaced": false }
  ],
  "notes": "opcional"
}
```

- Hay una lectura por día. `date` es opcional y por defecto es hoy en la hora del hotel; no puede ser futura.
- `occupiedRooms` es obligatorio, entre 0 y `totalRooms` del hotel.
- Todos los medidores activos son obligatorios. También se acepta `gasReading` y `waterReading` (versión anterior) en lugar de `readings`.
- Una lectura no puede ser menor que la anterior ni mayor que la siguiente de ese medidor: `400 READING_DECREASED`. La excepción es `meterReplaced: true` (se cambió el medidor).
- Respuestas: `201`, `200` si es un reintento con el mismo `id`, `409 DUPLICATE` si ya hay otra lectura ese día, y `409 ID_TAKEN` si el `id` es de otro hotel. Si no mandás `id`, el servidor genera uno, pero entonces un reintento responde `409`.

`ConsumptionReading`:

```json
{ "id", "date": "2026-06-08", "occupiedRooms": 40, "recordedById", "recordedByName", "recordedAt", "notes",
  "gasReading": 1000, "waterReading": 500,
  "readings": [ { "meterId", "kind": "GAS", "name": "Gas", "unit": "m³", "value": 1000, "meterReplaced": false,
                  "consumption": 50, "periodDays": 1, "perRoom": 1.25 } ] }
```

El consumo no se guarda: se calcula con `LEAD()`. `consumption` es la lectura siguiente menos la de este día, `periodDays` son los días hasta la lectura siguiente, y `perRoom` es `consumption / occupiedRooms`, con 3 decimales. Son `null` si todavía no hay lectura siguiente o si en la siguiente se cambió el medidor. `perRoom` también es `null` si la ocupación es 0.

## Libro de novedades

Leer (`GET /logbook` y `GET /logbook/{id}`) es para todos los roles del hotel; APPLICANT lo ve en solo lectura. Anotar, resolver y subir fotos es para ADMIN y TECHNICIAN (APPLICANT recibe `403`).

| Método | Ruta | Notas |
| --- | --- | --- |
| GET | `/logbook?sector=&sectorId=&pending=&from=&to=&limit=&before=` | `{items, nextCursor}`, del más nuevo al más viejo. `sector` es el nombre del sector (si no existe, la lista viene vacía). |
| GET | `/logbook/{id}` | `LogbookEntry` |
| POST | `/logbook` | Ver abajo. Idempotente por `id`: `201` o `200`. |
| PATCH | `/logbook/{id}/resolve` | `{ "note"?: "…" }` resuelve una novedad pendiente; `409 NOT_PENDING` si ya no lo estaba. |
| POST | `/logbook/{id}/attachments` | Foto (multipart `file`). |

`POST /logbook`:

```json
{ "id": "uuid-del-cliente", "sector": "Piscina", "place": "Sala de máquinas",
  "text": "Se cambió la bomba de recirculación", "occurredAt": "2026-06-10T12:00:00Z",
  "startTime": "09:15", "endTime": "10:40", "pending": true, "pendingNote": "Falta purgar" }
```

- Se puede mandar `sectorId` en lugar de `sector`.
- `text` es obligatorio, de hasta 4000 caracteres.
- `occurredAt` es opcional y por defecto es ahora; puede tener hasta 30 días.
- `startTime` y `endTime` se mandan como `HH:MM`, en hora local.

`LogbookEntry`: `{ id, sectorId, sector, place, location, text, occurredAt, localDate, startTime, endTime, authorId, authorName, pending, pendingNote, resolvedAt, resolvedById, resolvedByName, resolutionNote, createdAt, photos }`

## Inicio

### `GET /home/today`

```json
{
  "date": "2026-06-10",
  "hotel": { "id", "name", "slug", "totalRooms", "timezone" },
  "routines": { "done": 2, "expected": 5, "items": [
      { "type": "DAILY_CHECKLIST", "templateId", "templateName", "shift": "MORNING", "done": true,
        "runId": "…", "doneAt": "…", "doneBy": "Carlos Gómez" } ] },
  "consumption": { "done": true, "readingId": "…", "doneAt": "…", "doneBy": "…" },
  "alerts": { "outOfRange": [HomeAlert], "down": [HomeAlert] },
  "orders": { "pending": 3, "inProgress": 1, "resolvedToday": 2, "assignedToMe": 1, "highPriorityOpen": 1 },
  "logbook": { "pending": 1, "latest": [LogbookEntry, …hasta 3] }
}
```

- **Rutinas:** se espera un control por cada turno de cada plantilla activa (check list mañana y noche, SAC mañana, piscina mañana y noche = 5). Cuenta como hecha si hay un control de ese turno con fecha de hoy.
- **Alertas:** salen del último control de cada tipo. `outOfRange` son los números fuera de su rango (en la piscina, el pH). `down` son los equipos en `OFF`, `OUT_OF_SERVICE` o `FAIL`; en la rutina piscina solo `FAIL`, porque la caldera de la piscina pasa meses fuera de servicio. `HomeAlert` es `{ runId, type, performedAt, itemId, key, section, label, state, number, unit, normalMin, normalMax }`.
- **APPLICANT:** recibe solo `date`, `hotel` y `orders` (contados sobre sus propias órdenes); el resto viene en `null`.

## Reportes (ADMIN)

Período: `?from=AAAA-MM-DD&to=AAAA-MM-DD` (días locales, inclusive) o `?timeframe=today|week|month|quarter|year|all` (1, 7, 30, 90 o 365 días hasta hoy, o todo). Por defecto, 30 días. Se cuentan las órdenes **creadas** en el período.

| Método | Ruta | Respuesta |
| --- | --- | --- |
| GET | `/reports/summary` | `{ from, to, totalIncidents, totalIncidentsThisMonth (= totalIncidents), resolvedCount, openCount, avgResolutionTimeMinutes, mostAffectedSector, resolutionSuccessRate: "66.7%" }`. El tiempo promedio es real (`resolvedAt − createdAt` de las resueltas) y vale 0 si no hay resueltas. |
| GET | `/reports/recurring` | Hasta 10: `[ { id, failureTypeId, rank, title, category, count, percentage, commonLocation, avgResolutionMinutes, highlightColor: RED\|YELLOW\|BLUE } ]`, agrupadas por tipo de falla. |
| GET | `/reports/sectors` | `[ { sectorId, sector, count, percentage } ]` |
| GET | `/reports/kpis` | Indicadores con comparación y serie (ver abajo). Necesita un período con inicio (`timeframe=week\|month\|quarter\|year` o `from`/`to`) de hasta 366 días; `timeframe=all` responde 400. |
| POST | `/reports/export` | Body `{ dateRange? \| from?, to?, status?, priority?, location?, failureType?, format?: "csv" }` (`"ALL"` no filtra). Devuelve hasta 5000 órdenes en JSON, o CSV si `format = "csv"`. El CSV trae número, fechas en hora local y celdas protegidas contra fórmulas. |

### `GET /reports/kpis`

```json
{ "from": "2026-06-01", "to": "2026-06-07", "prevFrom": "2026-05-25", "prevTo": "2026-05-31",
  "granularity": "day", "rooms": 92, "truncated": false,
  "current":  { KPIValues }, "previous": { KPIValues },
  "series": [ { "from": "2026-06-01", "to": "2026-06-01", …KPIValues } ],
  "byPriority": [ { "priority": "ALTA", "targetMinutes": 240, "created", "resolved", "onTime", "onTimeRate",
                    "responseMedianMinutes", "mttrMedianMinutes" } ],
  "recurring": [ { "sector": "Habitación", "place": "204", "failureType": "Baño y Fontanería", "count": 3, "open": 1, "lastAt": "…" } ] }
```

`KPIValues` (los valores con `null` no se pueden calcular, por ejemplo sin órdenes resueltas):

| Campo | Cómo se calcula |
| --- | --- |
| `created` | Órdenes creadas en el período. |
| `resolved` | Órdenes resueltas en el período (por fecha de resolución). |
| `backlog`, `backlogAvgAgeHours` | Abiertas al final del período (o ahora, si el período no terminó) y su antigüedad promedio. |
| `responseMedianMinutes` | Mediana de creación → primer paso a «En proceso» (o «Resuelta»), de las creadas en el período. |
| `mttrMedianMinutes`, `mttrP90Minutes` | Mediana y percentil 90 de creación → resolución, de las resueltas en el período. |
| `onTimeRate` | % de resueltas dentro del objetivo de su prioridad: ALTA 4 h, MEDIA 24 h, BAJA 72 h. |
| `repeatRate` | % de las creadas que repiten un problema (mismo tipo de falla en el mismo lugar) con otra orden de los 30 días anteriores. |
| `repeatsPerProblem` | Órdenes promedio por problema recurrente. |
| `firstTimeFixRate` | «Sin reincidencia»: % de resueltas sin una orden nueva del mismo problema en los 30 días siguientes (o hasta hoy). |
| `oooRoomHours`, `oooPercent` | Horas-habitación bloqueadas por órdenes con `roomOutOfService` (las superpuestas de la misma habitación cuentan una vez) y su % sobre habitaciones del hotel × horas del período. |
| `routineCompliance` | % de rutinas hechas sobre las esperadas (turnos de cada plantilla + la lectura de consumos de cada día), en los días que ya empezaron. |

- **Período anterior**: los mismos días inmediatamente antes, para mostrar la variación.
- **Serie**: por día hasta 14 días, por semana (contadas desde el final) hasta 92 días, y por mes después.
- **Recurrentes**: hasta 10 problemas con 2 o más órdenes en el período, de los cuales al menos una se repitió dentro de los 30 días; de más a menos órdenes.
- Las órdenes rechazadas o canceladas no cuentan. Se leen como máximo 20 000 órdenes (`truncated: true` si hay más).

## Asignación de órdenes

Las órdenes se asignan solo a **técnicos** (rol TECHNICIAN) activos del hotel. Asignar a otro rol responde 400 (`assignedToId` u `operatorName`). La única excepción es un ADMIN que se toma la orden él mismo (al pasarla a «En proceso» sin técnico asignado).

## Avisos (campanita)

Se crean al **resolver** una orden (para quien la cargó) y al **asignarla** (para el técnico), salvo que el cambio lo haya hecho la misma persona. Cualquier rol con hotel.

| Método | Ruta | Descripción |
| :--- | :--- | :--- |
| GET | `/notifications` | `{ items: [ { id, type: ORDER_RESOLVED\|ORDER_ASSIGNED, orderId, title, body, createdAt, readAt } ], unreadCount }`. Los 50 más nuevos, del más nuevo al más viejo. |
| POST | `/notifications/read` | `{ ids?: [uuid] }` marca esos avisos como leídos; sin `ids`, todos. Responde `{ unreadCount }`. Ids ajenos se ignoran; un id que no es UUID responde 400. |

## Notificaciones push

`POST /notifications/subscribe` con `{ "token": "<FCM token>", "deviceType"?: "web" }`. El usuario, su rol y su hotel salen del token de sesión (`userId`, `userRole` y demás del body se ignoran). Los avisos llegan solo a usuarios activos del mismo hotel. Hoy solo la app de Android registra su token; en la web los avisos llegan por la campanita.

## Infraestructura

`GET /health` responde `200 {"status":"OK"}` (sin autenticación).
