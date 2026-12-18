package postgres_test

// Tests contra un Postgres real. Se saltean si no hay TEST_DATABASE_URL.
// Usá SIEMPRE una base descartable (una rama de Neon o un Postgres local):
// el test aplica todas las migraciones, las revierte y las vuelve a aplicar.
//
//	TEST_DATABASE_URL='postgres://...' go test ./internal/adapters/repository/postgres/ -run Integration -v

import (
	"context"
	"database/sql"
	"os"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"

	"hotels-management-backend-service/internal/adapters/repository/postgres"
	"hotels-management-backend-service/internal/adapters/repository/postgres/migrations"
	"hotels-management-backend-service/internal/core/domain"
)

const (
	seedHotelA = "11111111-1111-4111-8111-111111111111"
	seedHotelB = "22222222-2222-4222-8222-222222222222"
)

func integrationDB(t *testing.T) *sql.DB {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL no está definida")
	}
	if strings.EqualFold(os.Getenv("APP_ENV"), "production") {
		t.Fatal("los tests de integración no corren con APP_ENV=production")
	}
	db, err := postgres.NewDBConnection(url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func hash(p string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(p), bcrypt.MinCost)
	return string(b), err
}

// TestIntegration corre todo en orden sobre la misma base: migraciones, seed y repositorios.
func TestIntegration(t *testing.T) {
	db := integrationDB(t)
	ctx := context.Background()
	cfg := migrations.Config{
		InitialHotelName: "Hotel de prueba", InitialHotelRooms: 50,
		TempPassword: "temporal-de-prueba", HashPassword: hash,
	}
	p, err := postgres.NewMigrator(db, cfg, false)
	if err != nil {
		t.Fatal(err)
	}

	t.Run("migraciones up, down y up", func(t *testing.T) {
		if _, err := p.Up(ctx); err != nil {
			t.Fatalf("up: %v", err)
		}
		if _, err := p.DownTo(ctx, 1); err != nil {
			t.Fatalf("down-to 1: %v", err)
		}
		if _, err := p.Up(ctx); err != nil {
			t.Fatalf("up de nuevo: %v", err)
		}
		if err := postgres.CheckSchema(ctx, db); err != nil {
			t.Fatal(err)
		}
	})

	if err := postgres.RunDevSeed(ctx, db, hash); err != nil {
		t.Fatalf("seed: %v", err)
	}
	if err := postgres.RunDevSeed(ctx, db, hash); err != nil {
		t.Fatalf("el seed tiene que ser idempotente: %v", err)
	}

	t.Run("hotel nuevo con catálogos, plantillas y medidores", func(t *testing.T) {
		slug := "it-" + strings.ToLower(uuid.NewString()[:8])
		h, err := postgres.NewHotelRepository(db).Create(ctx, domain.CreateHotelRequest{Name: "IT " + slug, Slug: slug, TotalRooms: 10, Timezone: "America/Montevideo"})
		if err != nil {
			t.Fatal(err)
		}
		tpls, err := postgres.NewControlRepository(db).ListTemplates(ctx, h.ID, "", false)
		if err != nil || len(tpls) != 3 {
			t.Fatalf("plantillas: %v %v", len(tpls), err)
		}
		for _, tpl := range tpls {
			if tpl.Type == domain.ControlDailyChecklist && len(tpl.Items) != 11 {
				t.Fatalf("check list con %d ítems", len(tpl.Items))
			}
			if tpl.Type == domain.ControlHotWaterRoutine && len(tpl.Items) < 30 {
				t.Fatalf("SAC con %d ítems", len(tpl.Items))
			}
			if tpl.Type == domain.ControlPoolRoutine && len(tpl.Items) != 14 {
				t.Fatalf("piscina con %d ítems", len(tpl.Items))
			}
		}
		meters, err := postgres.NewConsumptionRepository(db).Meters(ctx, h.ID, false)
		if err != nil || len(meters) != 2 {
			t.Fatalf("medidores: %v %v", meters, err)
		}
	})

	t.Run("números de orden concurrentes", func(t *testing.T) {
		repo := postgres.NewOrderRepository(db)
		const n = 20
		var wg sync.WaitGroup
		nums := make([]int, n)
		errs := make([]error, n)
		for i := 0; i < n; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				o, err := repo.Create(ctx, domain.NewOrder{
					ID: uuid.NewString(), HotelID: seedHotelA, CreatedAt: time.Now(), Status: domain.StatusPending,
					Priority: domain.PriorityMedium, Location: "Cocina", Description: "concurrente", ApplicantName: "IT",
					ActorID: "usr-tecnico", ActorName: "IT",
				})
				errs[i] = err
				if o != nil {
					nums[i] = o.Number
				}
			}(i)
		}
		wg.Wait()
		for _, err := range errs {
			if err != nil {
				t.Fatal(err)
			}
		}
		sort.Ints(nums)
		for i := 1; i < n; i++ {
			if nums[i] != nums[i-1]+1 {
				t.Fatalf("números no consecutivos o repetidos: %v", nums)
			}
		}
	})

	t.Run("control idempotente y aislado", func(t *testing.T) {
		repo := postgres.NewControlRepository(db)
		tpls, err := repo.ListTemplates(ctx, seedHotelA, domain.ControlHotWaterRoutine, false)
		if err != nil || len(tpls) != 1 {
			t.Fatalf("plantilla: %v", err)
		}
		tpl := tpls[0]
		values, err := domain.BuildValues(tpl.Items, []domain.ControlValueInput{{Key: "temp:C1", Number: ptr(70.5)}, {Key: "status:C1", State: ptr("IN_SERVICE")}})
		if err != nil {
			t.Fatal(err)
		}
		run := domain.NewControlRun{ID: uuid.NewString(), HotelID: seedHotelA, TemplateID: tpl.ID, TemplateVersion: tpl.Version,
			OperatorID: "usr-tecnico", Shift: domain.ShiftMorning, PerformedAt: time.Now(), LocalDate: domain.DateOf(time.Now()), Values: values}
		if created, err := repo.CreateRun(ctx, run); err != nil || !created {
			t.Fatalf("primera vez: %v %v", created, err)
		}
		if created, err := repo.CreateRun(ctx, run); err != nil || created {
			t.Fatalf("reintento: %v %v", created, err)
		}
		other := run
		other.HotelID = seedHotelB
		if _, err := repo.CreateRun(ctx, other); !domain.IsKind(err, domain.KindConflict) {
			t.Fatalf("id de otro hotel: %v", err)
		}
		got, err := repo.GetRun(ctx, seedHotelA, run.ID)
		if err != nil || got.OutOfRangeCount != 1 || len(got.Values) != 2 {
			t.Fatalf("control: %+v %v", got, err)
		}
		if _, err := repo.GetRun(ctx, seedHotelB, run.ID); !domain.IsKind(err, domain.KindNotFound) {
			t.Fatalf("desde otro hotel: %v", err)
		}
		if _, err := repo.GetRun(ctx, seedHotelA, "no-es-uuid"); !domain.IsKind(err, domain.KindNotFound) {
			t.Fatalf("id inválido: %v", err)
		}
		page, err := repo.ListRuns(ctx, seedHotelA, domain.ControlRunFilter{}, domain.PageQuery{Limit: 1})
		if err != nil || len(page.Items) != 1 {
			t.Fatalf("listado: %v", err)
		}
		if page.NextCursor != "" {
			if _, err := repo.ListRuns(ctx, seedHotelA, domain.ControlRunFilter{}, domain.PageQuery{Limit: 1, Cursor: page.NextCursor}); err != nil {
				t.Fatalf("página 2: %v", err)
			}
		}
		// editar un estándar sube la versión y no cambia el control guardado
		var c1 string
		for _, it := range tpl.Items {
			if it.Key == "temp:C1" {
				c1 = it.ID
			}
		}
		if _, err := repo.UpdateItem(ctx, seedHotelA, c1, domain.UpdateControlItemRequest{NormalMax: domain.Set(80.0)}.Apply); err != nil {
			t.Fatal(err)
		}
		if _, err := repo.UpdateItem(ctx, seedHotelB, c1, domain.UpdateControlItemRequest{NormalMax: domain.Set(80.0)}.Apply); !domain.IsKind(err, domain.KindNotFound) {
			t.Fatalf("ítem de otro hotel: %v", err)
		}
		again, _ := repo.GetRun(ctx, seedHotelA, run.ID)
		for _, v := range again.Values {
			if v.Key == "temp:C1" && (v.NormalMax == nil || *v.NormalMax != 65 || !v.OutOfRange) {
				t.Fatalf("el control cambió su estándar: %+v", v)
			}
		}
	})

	t.Run("rutina de piscina", func(t *testing.T) {
		repo := postgres.NewControlRepository(db)
		// el seed carga la planilla: el último es el del 1/12, sin temperatura
		last, err := repo.LatestRun(ctx, seedHotelA, domain.ControlPoolRoutine)
		if err != nil || last == nil || last.LocalDate != "2026-12-01" || last.OperatorName != "Emiliano Rodríguez" ||
			len(last.Values) != 10 || last.DownCount != 1 || last.OutOfRangeCount != 0 {
			t.Fatalf("último control de la planilla: %+v %v", last, err)
		}
		page, err := repo.ListRuns(ctx, seedHotelA, domain.ControlRunFilter{Type: domain.ControlPoolRoutine, WithValues: true}, domain.PageQuery{Limit: 50})
		if err != nil || len(page.Items) < 19 {
			t.Fatalf("historial: %d %v", len(page.Items), err)
		}
		for _, r := range page.Items {
			if len(r.Values) < 10 {
				t.Fatalf("historial con valores: %s tiene %d", r.LocalDate, len(r.Values))
			}
		}
		out := 0
		for _, r := range page.Items {
			out += r.OutOfRangeCount
		}
		if out != 6 { // pH 6,8 o 7,8 en 6 filas
			t.Fatalf("pH fuera de rango en %d controles", out)
		}

		tpls, err := repo.ListTemplates(ctx, seedHotelA, domain.ControlPoolRoutine, false)
		if err != nil || len(tpls) != 1 {
			t.Fatalf("plantilla: %v", err)
		}
		values, err := domain.BuildValues(tpls[0].Items, []domain.ControlValueInput{
			{Key: "num:ph", Number: ptr(7.4)}, {Key: "state:BOMBA", State: ptr("FAIL")},
			{Key: "state:C3", State: ptr("IN_SERVICE")}, {Key: "state:V-ASP", State: ptr("OPEN")},
		})
		if err != nil {
			t.Fatal(err)
		}
		run := domain.NewControlRun{ID: uuid.NewString(), HotelID: seedHotelA, TemplateID: tpls[0].ID, TemplateVersion: tpls[0].Version,
			OperatorID: "usr-tecnico", Shift: domain.ShiftNight, PerformedAt: time.Now(), LocalDate: domain.DateOf(time.Now()), Values: values}
		if _, err := repo.CreateRun(ctx, run); err != nil {
			t.Fatal(err)
		}
		got, err := repo.GetRun(ctx, seedHotelA, run.ID)
		if err != nil || got.DownCount != 1 || got.OutOfRangeCount != 0 || len(got.Values) != 4 {
			t.Fatalf("control con la bomba en falla: %+v %v", got, err)
		}
		if other, err := repo.LatestRun(ctx, seedHotelB, domain.ControlPoolRoutine); err != nil || other != nil {
			t.Fatalf("el hotel B ve controles del A: %+v %v", other, err)
		}
	})

	t.Run("consumos idempotentes con LEAD", func(t *testing.T) {
		repo := postgres.NewConsumptionRepository(db)
		meters, err := repo.Meters(ctx, seedHotelB, false)
		if err != nil {
			t.Fatal(err)
		}
		day := func(d string, base float64) domain.NewConsumptionReading {
			var vals []domain.NewMeterValue
			for i, m := range meters {
				vals = append(vals, domain.NewMeterValue{MeterID: m.ID, Value: base + float64(i)})
			}
			return domain.NewConsumptionReading{ID: uuid.NewString(), HotelID: seedHotelB, Date: domain.Date(d), OccupiedRooms: 0,
				RecordedBy: "usr-tecnico-playa", RecordedAt: time.Now(), Values: vals}
		}
		check := func(prev, next map[string]domain.MeterNeighbor) error {
			return domain.CheckMonotonic(meters, nil, prev, next)
		}
		// fechas al azar en el pasado, para poder correr el test más de una vez
		base := domain.Date("2001-01-01").AddDays(int(uuid.New().ID()%3000) * 3)
		d1, d2 := day(string(base), 100), day(string(base.AddDays(2)), 130.25)
		for _, r := range []domain.NewConsumptionReading{d1, d2} {
			if _, err := repo.Create(ctx, r, check); err != nil {
				t.Fatal(err)
			}
		}
		if created, err := repo.Create(ctx, d1, check); err != nil || created {
			t.Fatalf("reintento: %v %v", created, err)
		}
		dup := day(string(base), 100)
		if _, err := repo.Create(ctx, dup, check); !domain.IsKind(err, domain.KindConflict) {
			t.Fatalf("misma fecha: %v", err)
		}
		list, err := repo.List(ctx, seedHotelB, base, base)
		if err != nil || len(list) != 1 {
			t.Fatalf("listado: %v %v", list, err)
		}
		list[0].Compute(1)
		r := list[0].Readings[0]
		if r.Consumption == nil || *r.Consumption != 30.25 || *r.PeriodDays != 2 || r.PerRoom != nil {
			t.Fatalf("consumo: %+v", r)
		}
		if _, err := repo.Get(ctx, seedHotelA, d1.ID); !domain.IsKind(err, domain.KindNotFound) {
			t.Fatalf("desde otro hotel: %v", err)
		}
	})

	t.Run("novedades idempotentes", func(t *testing.T) {
		repo := postgres.NewLogbookRepository(db)
		e := domain.NewLogbookEntry{ID: uuid.NewString(), HotelID: seedHotelA, Text: "IT", OccurredAt: time.Now(),
			LocalDate: domain.DateOf(time.Now()), StartTime: ptr("08:30"), AuthorID: "usr-tecnico", Pending: true}
		if created, err := repo.Create(ctx, e); err != nil || !created {
			t.Fatalf("crear: %v %v", created, err)
		}
		if created, err := repo.Create(ctx, e); err != nil || created {
			t.Fatalf("reintento: %v %v", created, err)
		}
		if err := repo.Resolve(ctx, seedHotelB, e.ID, "usr-tecnico-playa", time.Now(), nil); !domain.IsKind(err, domain.KindNotFound) {
			t.Fatalf("resolver desde otro hotel: %v", err)
		}
		if err := repo.Resolve(ctx, seedHotelA, e.ID, "usr-tecnico", time.Now(), ptr("ok")); err != nil {
			t.Fatal(err)
		}
		if err := repo.Resolve(ctx, seedHotelA, e.ID, "usr-tecnico", time.Now(), nil); !domain.IsKind(err, domain.KindConflict) {
			t.Fatalf("resolver dos veces: %v", err)
		}
		got, err := repo.Get(ctx, seedHotelA, e.ID)
		if err != nil || *got.StartTime != "08:30" || got.Pending {
			t.Fatalf("novedad: %+v %v", got, err)
		}
	})

	t.Run("avisos de la campanita", func(t *testing.T) {
		repo := postgres.NewNotificationRepository(db)
		now := time.Now().UTC()
		// un usuario nuevo del hotel A (en una copia de producción los ids de
		// los usuarios del seed pueden existir de antes en otro hotel)
		suffix := strings.ToLower(uuid.NewString()[:8])
		u, err := postgres.NewUserRepository(db).Create(ctx, domain.NewUser{
			ID: "it-" + suffix, HotelID: seedHotelA, Username: "it-avisos-" + suffix, PasswordHash: "x",
			Name: "IT Avisos", Role: domain.RoleApplicant,
		})
		if err != nil {
			t.Fatal(err)
		}
		uid := u.ID
		err = repo.AddInbox(ctx, []domain.NewInboxNotification{
			{HotelID: seedHotelA, UserID: uid, Type: domain.InboxOrderResolved, Title: "IT resuelta", Body: "IT", CreatedAt: now},
			{HotelID: seedHotelA, UserID: uid, Type: domain.InboxOrderAssigned, Title: "IT asignada", Body: "IT", CreatedAt: now.Add(time.Second)},
			// usuario de otro hotel: no se guarda
			{HotelID: seedHotelB, UserID: uid, Type: domain.InboxOrderResolved, Title: "IT ajeno", Body: "IT", CreatedAt: now},
		})
		if err != nil {
			t.Fatal(err)
		}
		items, err := repo.ListInbox(ctx, seedHotelA, uid, 50)
		if err != nil || len(items) < 2 || items[0].Title != "IT asignada" {
			t.Fatalf("avisos: %+v %v", items, err)
		}
		if b, _ := repo.ListInbox(ctx, seedHotelB, uid, 50); len(b) != 0 {
			t.Fatalf("aviso en otro hotel: %+v", b)
		}
		before, _ := repo.UnreadCount(ctx, seedHotelA, uid)
		if err := repo.MarkRead(ctx, seedHotelA, uid, []string{items[0].ID}, now); err != nil {
			t.Fatal(err)
		}
		after, _ := repo.UnreadCount(ctx, seedHotelA, uid)
		if after != before-1 {
			t.Fatalf("sin leer: antes %d, después %d", before, after)
		}
		if err := repo.MarkRead(ctx, seedHotelA, uid, nil, now); err != nil {
			t.Fatal(err)
		}
		if n, _ := repo.UnreadCount(ctx, seedHotelA, uid); n != 0 {
			t.Fatalf("quedaron %d sin leer", n)
		}
	})

	t.Run("reportes", func(t *testing.T) {
		repo := postgres.NewReportRepository(db)
		st, err := repo.Stats(ctx, seedHotelA, domain.TimeRange{})
		if err != nil || st.Total < 20 {
			t.Fatalf("totales: %+v %v", st, err)
		}
		if _, err := repo.ByFailureType(ctx, seedHotelA, domain.TimeRange{}, 10); err != nil {
			t.Fatal(err)
		}
		if _, err := repo.BySector(ctx, seedHotelA, domain.TimeRange{}); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("indicadores: habitación fuera de servicio y respuesta", func(t *testing.T) {
		orders := postgres.NewOrderRepository(db)
		created := time.Now().UTC().Add(-2 * time.Hour).Truncate(time.Second)
		o, err := orders.Create(ctx, domain.NewOrder{
			ID: uuid.NewString(), HotelID: seedHotelA, CreatedAt: created, Status: domain.StatusPending,
			Priority: domain.PriorityHigh, Location: "Habitación - IT", PlaceDetail: ptr("IT"), Description: "indicadores", ApplicantName: "IT",
			ActorID: "usr-tecnico", ActorName: "IT", RoomOutOfService: true,
		})
		if err != nil || !o.RoomOutOfService {
			t.Fatalf("crear: %+v %v", o, err)
		}
		started := created.Add(30 * time.Minute)
		if _, err := orders.Update(ctx, seedHotelA, o.ID, func(cur domain.Order) (*domain.OrderPatch, []domain.NewOrderEvent, error) {
			from, to, off := cur.Status, domain.StatusInProgress, false
			return &domain.OrderPatch{Status: &to, RoomOutOfService: &off, UpdatedAt: started},
				[]domain.NewOrderEvent{{Kind: domain.EventStatusChanged, FromStatus: &from, ToStatus: &to, ActorID: "usr-tecnico", ActorName: "IT", CreatedAt: started}}, nil
		}); err != nil {
			t.Fatal(err)
		}
		facts, err := postgres.NewReportRepository(db).OrderFacts(ctx, seedHotelA, created.Add(-time.Hour), time.Now().Add(time.Hour), domain.KPIMaxFacts)
		if err != nil {
			t.Fatal(err)
		}
		var f *domain.OrderFact
		for i := range facts {
			if facts[i].ID == o.ID {
				f = &facts[i]
			}
		}
		if f == nil || f.RoomOutOfService || f.RespondedAt == nil || !f.RespondedAt.Equal(started) || f.Sector != "Habitación" || f.Place != "IT" {
			t.Fatalf("orden en los indicadores: %+v", f)
		}
		if b, _ := postgres.NewReportRepository(db).OrderFacts(ctx, seedHotelB, created.Add(-time.Hour), time.Now().Add(time.Hour), 100); len(b) > 0 {
			for _, x := range b {
				if x.ID == o.ID {
					t.Fatal("la orden aparece en otro hotel")
				}
			}
		}
	})
}

func ptr[T any](v T) *T { return &v }
