# Ken-Fix: revisión preventiva de habitaciones

Módulo de SIGEMA para planificar y registrar la revisión preventiva de las habitaciones del hotel. Los contratos HTTP están en [`api.md`](api.md#ken-fix). Acá van las reglas del plan, el formato del importador y la tarea programada del aviso diario.

Lo usan ADMIN y TECHNICIAN (y SUPERADMIN sobre el hotel que eligió). La configuración, el catálogo, el importador y el aviso manual son solo de ADMIN. APPLICANT no ve el módulo.

---

## Reglas del plan

El plan se calcula en `domain/kenfix.go` (`ComputeKenfixPlan`) a partir de las habitaciones, sus revisiones y los bloqueos abiertos; no se guardan estados derivados. Las listas del día y los avisos los arma el front (`src/lib/kenfix.ts`) con ese plan.

### Ciclo, frecuencia y vigencia

- **Ciclo**: `cycleMonths` (6 por defecto). Un mes son 30 días, así que el ciclo dura 180 días.
- **Frecuencia** de cada habitación: 1×, 2× o 3× por ciclo. Las nuevas quedan en 1×.
- **Intervalo**: ciclo / frecuencia. Con 6 meses: 3× cada 60 días, 2× cada 90 y 1× cada 180.
- **Ventana de aviso**: `alertDays` / frecuencia. Con 30: 3× → 10 días, 2× → 15 y 1× → 30.
- **Estado de la habitación**:

  | Estado | Cuándo |
  | :--- | :--- |
  | `UP_TO_DATE` (al día) | La última revisión que cuenta + el intervalo queda fuera de la ventana. |
  | `DUE_SOON` (le toca pronto) | Le toca dentro de la ventana de aviso. |
  | `OVERDUE` (vencida) | Ya pasó la fecha. |
  | `NEVER` (sin revisar) | No tiene ninguna revisión que cuente. |
  | `OUT_OF_SERVICE` (fuera de servicio) | Marcada a mano. Sale de listas, metas y conteos. |

### Revisiones

| Resultado | Cuenta para el plan | Efecto |
| :--- | :---: | :--- |
| `OK` | sí | Puede cerrar el bloqueo abierto si se marca «se arregló». |
| `OCCUPIED` | no | La habitación estaba ocupada; no se revisó. |
| `BLOCK_PENDING` | sí | Abre o actualiza el bloqueo, con prioridad (Alta/Media/Baja, Media por defecto) y fecha opcional («Sin fecha»). |
| `BLOCK_IMMEDIATE` | sí | Abre o actualiza un bloqueo inmediato (sin fecha). |
| `PENDING_REVIEW` | no | Quedó a medias. |

- **Regla de los 14 días** (`minDaysBetweenReviews`): dos revisiones de la misma habitación a menos de ese plazo se juntan. Cuenta solo la última; la anterior queda en el historial con `countsForPlan: false`.
- **Checklist**: lista configurable (14 ítems por defecto, de 1 a 30 de hasta 80 caracteres). Cada ítem queda sin marcar, `OK` o `PROBLEM`. Los ítems con problema se copian al bloqueo.
- El `id` lo genera el cliente: un reintento devuelve 200 con la misma revisión, y un `id` de otro hotel devuelve 409 `ID_TAKEN`.

### Bloqueos

- Son una entidad propia con estado `OPEN`, `DONE` o `CANCELLED`. Hay como máximo uno abierto por habitación (índice único parcial `kenfix_blocks_open_room_idx`).
- Acciones: `done` (hecho), `cancel` (anular) y `reopen` (reabrir). Se editan la prioridad, la fecha de bloqueo, la de devolución y el detalle.
- **Días de espera**: desde `detectedOn` hasta hoy, o hasta el cierre.
- **PDF para recepción**: lista los abiertos y marca «Nuevo» lo que cambió desde el PDF anterior (`lastBlockExportAt`).
- **Importar fechas**: del PDF o texto del reporte de recepción se toman, por renglón, el número de habitación y una o dos fechas (bloqueo y devolución). Solo se aplican a habitaciones con bloqueo abierto.
- **TODO**: crear una orden de servicio automática al abrir un bloqueo (fuera de alcance de la primera versión).

### Lista de vacantes (Opera)

- Se pega el texto o se sube el PDF del reporte de habitaciones libres de Opera. El front extrae `número + estado`. Si el estado dice «Arrival», ese día llega un huésped.
- Se guarda **por día local del hotel** (`PUT /kenfix/vacancy/today`); al día siguiente hay que cargarla de nuevo.
- «Para revisar hoy» = habitaciones que tocan ∩ libres hoy. Primero van las que tienen llegada, porque después del **corte de llegadas** (`arrivalCutoff`, 12:00) salen de la lista.

### Orden de prioridad y meta semanal

1. Grupo de frecuencia (3× antes que 2×, y 2× antes que 1×).
2. Uso del año (`usage_nights`, de mayor a menor; sin dato va después). Es un dato interno: no se muestra.
3. Atraso relativo: días desde la última revisión que cuenta / intervalo, de mayor a menor. Las «sin revisar» van primero.
4. Número de habitación.

- **Meta semanal** = ⌈Σ frecuencias de las habitaciones en servicio / semanas del ciclo⌉.
- **Lista de la semana** = 3 × la meta, para tener de dónde elegir según las libres de cada día. No incluye las revisadas esta semana ni las que tienen bloqueo abierto.
- Una revisión «antes de tiempo» (hecha antes de que la habitación entrara en su ventana de aviso) cuenta para la vigencia, pero no suma a la meta de la semana.

### Avisos

| Aviso | Cuándo |
| :--- | :--- |
| Se bloquean hoy / ya se liberaron | Hay bloqueos con fecha de hoy. A partir de `blockReleaseTime` dice «ya se liberaron». |
| Inmediatos | Hay bloqueos inmediatos abiertos. |
| Se bloquean mañana | Hay bloqueos con fecha de mañana. |
| Fecha pasada | Un bloqueo abierto tiene la fecha vencida. |
| Sin fecha hace mucho | Un bloqueo abierto sin fecha tiene más de `staleUnscheduledDays` días de espera. |
| Vencidas | Hay habitaciones vencidas. |

Inicio (`GET /v1/home/today`) trae el resumen `kenfix` para ADMIN y TECHNICIAN. Con él, el front muestra la insignia ámbar del acceso, la fila en «Rutinas de hoy» y la franja oscura de bloqueos de hoy.

---

## Aviso diario «se bloquean hoy»

`go run ./cmd/jobs kenfix-daily` recorre todos los hoteles activos y, en cada uno, manda **una vez por día** el aviso con las habitaciones que se bloquean hoy:

- push FCM a ADMIN y TECHNICIAN con `data: {type: "KENFIX_BLOCKS_TODAY", url: "/kenfix/bloqueos"}`;
- aviso en la campanita (`KENFIX_BLOCKS_TODAY`, `orderId: null`).

Solo sale entre las **7:00** (hora local del hotel) y la hora de liberación (`blockReleaseTime`). `kenfix_settings.last_daily_push_on` evita repetirlo. Por eso la tarea se puede correr cada 15 minutos: la primera corrida dentro de la ventana lo manda y las demás no hacen nada. El ADMIN también lo puede mandar a mano desde Resumen, en Ajustes (`POST /kenfix/notify-today`), con la misma marca.

Variables: `DATABASE_URL` y las de Firebase de la API (`FIREBASE_CREDENTIALS_JSON` o `FIREBASE_CREDENTIALS_FILE`). Sin Firebase, el aviso igual queda en la campanita. La salida es un JSON por hotel (`hotelId`, `sent`, `rooms`, `reason`).

### Timer de systemd (EC2)

Compilar el binario junto con la API:

```bash
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags='-s -w' -o sigema-jobs ./cmd/jobs
```

Copiarlo a `/opt/sigema/jobs` e instalar las dos unidades de [`deploy/aws/`](../deploy/aws/): `sigema-kenfix-daily.service` y `sigema-kenfix-daily.timer`. Usan el mismo `EnvironmentFile` y la misma credencial de Firebase que `sigema.service`.

```bash
cp deploy/aws/sigema-kenfix-daily.{service,timer} /etc/systemd/system/
systemctl daemon-reload
systemctl enable --now sigema-kenfix-daily.timer
systemctl list-timers sigema-kenfix-daily.timer   # próxima corrida
journalctl -u sigema-kenfix-daily.service -n 50   # resultado de las últimas
```

---

## Importador del respaldo

`POST /v1/kenfix/import?dryRun=true` devuelve qué se va a cargar sin tocar nada. Sin `dryRun`, carga. Solo ADMIN.

```json
{
  "rooms": [
    { "number": 101, "frequency": 3 },
    { "number": "0102", "frequency": 1, "outOfService": true }
  ],
  "reviews": [
    {
      "id": "opcional-uuid",
      "room": 101,
      "date": "2026-06-12",
      "status": "BLOCK_PENDING",
      "blockPriority": "ALTA",
      "blockDate": "20/06/2026",
      "details": "Gotea la canilla del baño",
      "checklist": [{ "item": "Baño", "result": "PROBLEM" }]
    }
  ],
  "usage": { "101": 220, "102": 180 }
}
```

- **Números**: número o texto (`"0205"` → 205).
- **Fechas**: `2026-06-12`, `2026-06-12T10:00:00Z` o `12/06/2026`. Las futuras se ignoran.
- **status**: `OK`, `OCCUPIED`, `BLOCK_PENDING`, `BLOCK_IMMEDIATE` o `PENDING_REVIEW`. Vacío cuenta como `OK`.
- **Habitaciones**: se agregan las que no están; `frequency` y `outOfService` actualizan las que ya estaban.
- **Revisiones**: se cargan de la más vieja a la más nueva, con las mismas reglas que desde la app (regla de los 14 días y bloqueos). Sin `id` válido se genera uno determinístico (hotel + habitación + fecha + estado + detalle), así que **importar dos veces el mismo respaldo no duplica**.
- **Uso del año**: noches ocupadas (0–366) por habitación del catálogo.
- Lo inválido no corta la importación: va a `warnings` (hasta 200).
- Límites: 2000 habitaciones en el catálogo y 20.000 revisiones por respaldo; cuerpo de hasta 16 MB.

---

## Datos y migración

- Migración `00017_kenfix.sql` (expansión, `RequiredSchemaVersion = 17`), con las tablas `kenfix_settings`, `kenfix_rooms`, `kenfix_reviews`, `kenfix_blocks`, `kenfix_vacancy_lists` y `kenfix_audit_log`. También extiende `sigema_provision_hotel` con la configuración por defecto.
- **No se cargan habitaciones de ningún hotel** en la migración, el seed ni los tests: el repo es público. El catálogo real se arma desde la app o con el importador.
- El seed de desarrollo (`devseed_kenfix.go`) usa números genéricos e ids determinísticos.
