package handlers_test

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"hotels-management-backend-service/internal/adapters/repository/mock"
	"hotels-management-backend-service/internal/core/domain"
	"hotels-management-backend-service/internal/core/services"
)

// 2026-12-16 (miércoles) a las 10:00 de Montevideo.
var kenfixNow = time.Date(2026, 12, 16, 13, 0, 0, 0, time.UTC)

func kenfixApp(t *testing.T) *testApp {
	t.Helper()
	app := newTestApp(t)
	app.setClock(kenfixNow)
	var res domain.KenfixBulkResult
	expect(t, app.do("POST", "/v1/kenfix/rooms", mock.UserAdminA,
		domain.KenfixRoomsRequest{Numbers: []int{101, 102, 201, 202, 0, 101}}), http.StatusOK, &res)
	if res.Added != 4 || len(res.Ignored) != 1 || res.Ignored[0] != 0 {
		t.Fatalf("alta de habitaciones: %+v", res)
	}
	return app
}

func kenfixPlan(t *testing.T, app *testApp, user string) domain.KenfixPlan {
	t.Helper()
	var p domain.KenfixPlan
	expect(t, app.do("GET", "/v1/kenfix/plan", user, nil), http.StatusOK, &p)
	return p
}

func planRoom(t *testing.T, p domain.KenfixPlan, n int) domain.KenfixRoomPlan {
	t.Helper()
	for _, r := range p.Rooms {
		if r.Number == n {
			return r
		}
	}
	t.Fatalf("la habitación %d no está en el plan", n)
	return domain.KenfixRoomPlan{}
}

func review(room int, date string, status domain.KenfixStatus) domain.KenfixReviewRequest {
	return domain.KenfixReviewRequest{ID: uuid.NewString(), Room: room, Date: date, Status: string(status)}
}

func TestKenfixRolesAndCatalog(t *testing.T) {
	app := kenfixApp(t)

	// solo ADMIN y TECHNICIAN
	expect(t, app.do("GET", "/v1/kenfix/plan", mock.UserAppA, nil), http.StatusForbidden, nil)
	expect(t, app.do("POST", "/v1/kenfix/reviews", mock.UserAppA, review(101, "", domain.KenfixOK)), http.StatusForbidden, nil)
	// catálogo, frecuencias, uso, configuración, log e importador: solo ADMIN
	expect(t, app.do("POST", "/v1/kenfix/rooms", mock.UserTechA, domain.KenfixRoomsRequest{Numbers: []int{301}}), http.StatusForbidden, nil)
	expect(t, app.do("PUT", "/v1/kenfix/rooms/frequencies", mock.UserTechA, domain.KenfixFrequenciesRequest{}), http.StatusForbidden, nil)
	expect(t, app.do("PUT", "/v1/kenfix/settings", mock.UserTechA, domain.KenfixSettingsRequest{}), http.StatusForbidden, nil)
	expect(t, app.do("GET", "/v1/kenfix/audit", mock.UserTechA, nil), http.StatusForbidden, nil)
	expect(t, app.do("POST", "/v1/kenfix/import", mock.UserTechA, domain.KenfixImportRequest{}), http.StatusForbidden, nil)
	expect(t, app.do("POST", "/v1/kenfix/notify-today", mock.UserTechA, nil), http.StatusForbidden, nil)

	p := kenfixPlan(t, app, mock.UserTechA)
	if len(p.Rooms) != 4 || p.Today != "2026-12-16" || p.Week.Start != "2026-12-14" || p.Vacancy != nil {
		t.Fatalf("plan: %+v", p)
	}
	// aislamiento: el hotel B no ve el catálogo del A
	if pb := kenfixPlan(t, app, mock.UserTechB); len(pb.Rooms) != 0 {
		t.Fatalf("el hotel B ve habitaciones del A: %+v", pb.Rooms)
	}

	var bulk domain.KenfixBulkResult
	expect(t, app.do("PUT", "/v1/kenfix/rooms/frequencies", mock.UserAdminA,
		domain.KenfixFrequenciesRequest{Three: []int{101}, Two: []int{201, 999}}), http.StatusOK, &bulk)
	if bulk.Applied != 2 || len(bulk.Ignored) != 1 || bulk.Ignored[0] != 999 {
		t.Fatalf("frecuencias: %+v", bulk)
	}
	rr := app.do("PUT", "/v1/kenfix/rooms/frequencies", mock.UserAdminA, domain.KenfixFrequenciesRequest{Three: []int{101}, Two: []int{101}})
	expect(t, rr, http.StatusBadRequest, nil)

	expect(t, app.do("PUT", "/v1/kenfix/rooms/usage", mock.UserAdminA,
		domain.KenfixUsageRequest{Items: []domain.KenfixUsageItem{{Room: 101, Nights: 211}, {Room: 999, Nights: 3}}}), http.StatusOK, &bulk)
	if bulk.Applied != 1 || len(bulk.Ignored) != 1 {
		t.Fatalf("uso: %+v", bulk)
	}
	expect(t, app.do("PUT", "/v1/kenfix/rooms/usage", mock.UserAdminA,
		domain.KenfixUsageRequest{Items: []domain.KenfixUsageItem{{Room: 101, Nights: 400}}}), http.StatusBadRequest, nil)

	// el uso es interno: nunca sale en la API
	raw := app.do("GET", "/v1/kenfix/plan", mock.UserAdminA, nil).Body.String()
	if strings.Contains(raw, "usageNights") || strings.Contains(raw, "211") {
		t.Fatal("el plan expone las noches de uso")
	}

	var room domain.KenfixRoom
	expect(t, app.do("PATCH", "/v1/kenfix/rooms/202", mock.UserAdminA, map[string]any{"outOfService": true, "notes": "  obra  "}),
		http.StatusOK, &room)
	if !room.OutOfService || room.Notes == nil || *room.Notes != "obra" {
		t.Fatalf("habitación: %+v", room)
	}
	expect(t, app.do("PATCH", "/v1/kenfix/rooms/202", mock.UserAdminA, map[string]any{"frequency": 4}), http.StatusBadRequest, nil)
	expect(t, app.do("PATCH", "/v1/kenfix/rooms/202", mock.UserAdminB, map[string]any{"frequency": 2}), http.StatusNotFound, nil)

	p = kenfixPlan(t, app, mock.UserAdminA)
	if p.UsageLoaded != 1 || planRoom(t, p, 202).State != domain.RoomOutOfService || planRoom(t, p, 101).Frequency != 3 {
		t.Fatalf("plan después de editar: %+v", p)
	}
	// 3 + 2 + 1 (la 202 fuera de servicio no cuenta) = 6 por ciclo → meta 1, lista de 3
	if p.Week.ReviewsPerCycle != 6 || p.Week.Goal != 1 || p.Week.ListSize != 3 {
		t.Fatalf("semana: %+v", p.Week)
	}

	app.setClock(kenfixNow.Add(time.Minute)) // el log se ordena por hora
	var s domain.KenfixSettings
	expect(t, app.do("PUT", "/v1/kenfix/settings", mock.UserAdminA,
		map[string]any{"blockReleaseTime": "11:30", "checklistItems": []string{"Canilla", "  Canilla ", "Ducha"}}), http.StatusOK, &s)
	if s.BlockReleaseTime != "11:30" || len(s.ChecklistItems) != 2 || s.CycleMonths != 6 {
		t.Fatalf("configuración: %+v", s)
	}
	expect(t, app.do("PUT", "/v1/kenfix/settings", mock.UserAdminA, map[string]any{"cycleMonths": 0}), http.StatusBadRequest, nil)
	if sb := kenfixPlan(t, app, mock.UserAdminB).Settings; sb.BlockReleaseTime != "12:00" {
		t.Fatal("la configuración se filtró al hotel B")
	}

	var audit domain.Page[domain.KenfixAuditEntry]
	expect(t, app.do("GET", "/v1/kenfix/audit?limit=2", mock.UserAdminA, nil), http.StatusOK, &audit)
	if len(audit.Items) != 2 || audit.NextCursor == "" || audit.Items[0].Entity != "SETTINGS" || audit.Items[0].ActorName != "Juan Pérez" {
		t.Fatalf("log: %+v", audit)
	}
	expect(t, app.do("GET", "/v1/kenfix/audit", mock.UserAdminB, nil), http.StatusOK, &audit)
	if len(audit.Items) != 0 {
		t.Fatal("el log del hotel A se ve en el B")
	}
}

func TestKenfixReviews(t *testing.T) {
	app := kenfixApp(t)
	expect(t, app.do("POST", "/v1/kenfix/rooms", mock.UserAdminB, domain.KenfixRoomsRequest{Numbers: []int{101}}), http.StatusOK, nil)

	req := review(101, "", domain.KenfixOK)
	req.Checklist = []domain.KenfixCheck{{Item: "Ducha", Result: "OK"}}
	var r domain.KenfixReview
	expect(t, app.do("POST", "/v1/kenfix/reviews", mock.UserTechA, req), http.StatusCreated, &r)
	if r.ID != req.ID || r.Room != 101 || r.Date != "2026-12-16" || !r.CountsForPlan || !r.WasDue || r.CreatedByName != "Carlos Gómez" || r.Photos == nil {
		t.Fatalf("revisión: %+v", r)
	}
	// idempotencia
	expect(t, app.do("POST", "/v1/kenfix/reviews", mock.UserTechA, req), http.StatusOK, nil)
	rr := app.do("POST", "/v1/kenfix/reviews", mock.UserTechB, req)
	expect(t, rr, http.StatusConflict, nil)
	if errorCode(t, rr) != "ID_TAKEN" {
		t.Fatalf("código: %s", errorCode(t, rr))
	}

	// validaciones
	bad := review(101, "2026-12-17", domain.KenfixOK)
	expect(t, app.do("POST", "/v1/kenfix/reviews", mock.UserTechA, bad), http.StatusBadRequest, nil)
	bad = review(101, "", domain.KenfixOK)
	bad.BlockPriority = ptr("ALTA")
	expect(t, app.do("POST", "/v1/kenfix/reviews", mock.UserTechA, bad), http.StatusBadRequest, nil)
	bad = review(101, "", "ROTA")
	expect(t, app.do("POST", "/v1/kenfix/reviews", mock.UserTechA, bad), http.StatusBadRequest, nil)
	bad = review(999, "", domain.KenfixOK)
	expect(t, app.do("POST", "/v1/kenfix/reviews", mock.UserTechA, bad), http.StatusBadRequest, nil)
	bad = review(101, "", domain.KenfixBlockImmediate)
	bad.BlockDate = ptr("2026-12-20")
	expect(t, app.do("POST", "/v1/kenfix/reviews", mock.UserTechA, bad), http.StatusBadRequest, nil)

	p := kenfixPlan(t, app, mock.UserTechA)
	if r101 := planRoom(t, p, 101); r101.State != domain.RoomUpToDate || r101.LastReviewID == nil || *r101.LastReviewID != req.ID {
		t.Fatalf("101 en el plan: %+v", r101)
	}

	// regla de los 14 días: dos revisiones a menos de 14 días se juntan y vale la última
	a := review(102, "2026-12-01", domain.KenfixOK)
	b := review(102, "2026-12-10", domain.KenfixOK)
	occupied := review(102, "2026-12-12", domain.KenfixOccupied)
	for _, x := range []domain.KenfixReviewRequest{a, b, occupied} {
		expect(t, app.do("POST", "/v1/kenfix/reviews", mock.UserTechA, x), http.StatusCreated, nil)
	}
	var list []domain.KenfixReview
	expect(t, app.do("GET", "/v1/kenfix/rooms/102/reviews", mock.UserTechA, nil), http.StatusOK, &list)
	if len(list) != 3 || list[0].ID != occupied.ID || list[0].CountsForPlan || list[1].ID != b.ID || !list[1].CountsForPlan ||
		list[2].CountsForPlan || list[2].SupersededBy == nil || *list[2].SupersededBy != b.ID {
		t.Fatalf("regla de los 14 días: %+v", list)
	}
	if r102 := planRoom(t, kenfixPlan(t, app, mock.UserTechA), 102); r102.LastReviewDate == nil || *r102.LastReviewDate != "2026-12-10" {
		t.Fatalf("102 en el plan: %+v", r102)
	}

	// editar: se mueve la fecha y deja de juntarse
	var edited domain.KenfixReview
	expect(t, app.do("PATCH", "/v1/kenfix/reviews/"+a.ID, mock.UserAdminA, map[string]any{"date": "2026-11-20", "details": "corregida"}),
		http.StatusOK, &edited)
	if !edited.CountsForPlan || edited.SupersededBy != nil || edited.Details != "corregida" || edited.UpdatedByName == nil {
		t.Fatalf("revisión editada: %+v", edited)
	}
	expect(t, app.do("PATCH", "/v1/kenfix/reviews/"+a.ID, mock.UserAdminA, map[string]any{"date": "2027-01-01"}), http.StatusBadRequest, nil)
	expect(t, app.do("PATCH", "/v1/kenfix/reviews/"+a.ID, mock.UserTechB, map[string]any{"details": "x"}), http.StatusNotFound, nil)

	// fotos en una revisión guardada
	expect(t, uploadTo(app, "/v1/kenfix/reviews/"+req.ID+"/attachments", mock.UserTechA), http.StatusCreated, nil)
	expect(t, uploadTo(app, "/v1/kenfix/reviews/"+req.ID+"/attachments", mock.UserTechB), http.StatusNotFound, nil)
	expect(t, app.do("GET", "/v1/kenfix/rooms/101/reviews", mock.UserTechA, nil), http.StatusOK, &list)
	if len(list) != 1 || len(list[0].Photos) != 1 {
		t.Fatalf("fotos: %+v", list)
	}

	// historial: por rango y paginado
	var page domain.Page[domain.KenfixReview]
	expect(t, app.do("GET", "/v1/kenfix/reviews?from=2026-12-01&to=2026-12-31&limit=2", mock.UserTechA, nil), http.StatusOK, &page)
	if len(page.Items) != 2 || page.NextCursor == "" || page.Items[0].ID != req.ID {
		t.Fatalf("historial: %+v", page)
	}
	var page2 domain.Page[domain.KenfixReview]
	expect(t, app.do("GET", "/v1/kenfix/reviews?from=2026-12-01&to=2026-12-31&limit=2&before="+page.NextCursor, mock.UserTechA, nil),
		http.StatusOK, &page2)
	if len(page2.Items) != 1 || page2.Items[0].ID != b.ID || page2.NextCursor != "" {
		t.Fatalf("historial, página 2: %+v", page2)
	}
	expect(t, app.do("GET", "/v1/kenfix/reviews", mock.UserTechB, nil), http.StatusOK, &page)
	if len(page.Items) != 0 {
		t.Fatal("el hotel B ve revisiones del A")
	}

	// borrar
	expect(t, app.do("DELETE", "/v1/kenfix/reviews/"+occupied.ID, mock.UserTechB, nil), http.StatusNotFound, nil)
	expect(t, app.do("DELETE", "/v1/kenfix/reviews/"+occupied.ID, mock.UserTechA, nil), http.StatusNoContent, nil)
	expect(t, app.do("DELETE", "/v1/kenfix/reviews/"+occupied.ID, mock.UserTechA, nil), http.StatusNotFound, nil)
}

func TestKenfixBlocks(t *testing.T) {
	app := kenfixApp(t)

	pending := review(201, "", domain.KenfixBlockPending)
	pending.BlockPriority, pending.BlockDate, pending.Details = ptr("ALTA"), ptr("2026-12-16"), "Pierde la ducha"
	pending.Checklist = []domain.KenfixCheck{{Item: "Ducha", Result: "PROBLEM"}, {Item: "Canilla", Result: "OK"}}
	var r domain.KenfixReview
	expect(t, app.do("POST", "/v1/kenfix/reviews", mock.UserTechA, pending), http.StatusCreated, &r)
	if r.BlockID == nil {
		t.Fatalf("la revisión no abrió bloqueo: %+v", r)
	}
	p := kenfixPlan(t, app, mock.UserTechA)
	if len(p.Blocks) != 1 {
		t.Fatalf("bloqueos: %+v", p.Blocks)
	}
	blk := p.Blocks[0]
	if blk.Room != 201 || blk.Priority != "ALTA" || blk.Immediate || blk.BlockDate == nil || *blk.BlockDate != "2026-12-16" ||
		len(blk.ProblemItems) != 1 || blk.ProblemItems[0] != "Ducha" || blk.Status != domain.BlockOpen {
		t.Fatalf("bloqueo: %+v", blk)
	}
	if planRoom(t, p, 201).OpenBlockID == nil {
		t.Fatal("el plan no marca el bloqueo abierto")
	}

	// una segunda revisión con bloqueo actualiza el mismo (un solo bloqueo abierto por habitación)
	imm := review(201, "", domain.KenfixBlockImmediate)
	imm.Details = "Además, la canilla"
	expect(t, app.do("POST", "/v1/kenfix/reviews", mock.UserTechA, imm), http.StatusCreated, nil)
	var open []domain.KenfixBlock
	expect(t, app.do("GET", "/v1/kenfix/blocks", mock.UserTechA, nil), http.StatusOK, &open)
	if len(open) != 1 || open[0].ID != blk.ID || !open[0].Immediate || !strings.Contains(open[0].Details, "canilla") {
		t.Fatalf("bloqueo actualizado: %+v", open)
	}

	// Inicio: se bloquea hoy, todavía no se liberó
	var home domain.HomeToday
	expect(t, app.do("GET", "/v1/home/today", mock.UserTechA, nil), http.StatusOK, &home)
	if home.Kenfix == nil || len(home.Kenfix.BlocksToday) != 1 || home.Kenfix.BlocksToday[0] != 201 || home.Kenfix.Released ||
		home.Kenfix.OpenBlocks != 1 || home.Kenfix.Rooms != 4 {
		t.Fatalf("Inicio: %+v", home.Kenfix)
	}
	expect(t, app.do("GET", "/v1/home/today", mock.UserAppA, nil), http.StatusOK, &home)
	if home.Kenfix != nil {
		t.Fatal("un colaborador ve Ken-Fix en Inicio")
	}
	expect(t, app.do("GET", "/v1/home/today", mock.UserTechB, nil), http.StatusOK, &home)
	if home.Kenfix != nil {
		t.Fatal("el hotel B sin habitaciones tiene resumen de Ken-Fix")
	}

	// aviso del día: una sola vez, a ADMIN y TECHNICIAN
	for user, tok := range map[string]string{mock.UserTechA: "tok-carlos", mock.UserAppA: "tok-ana"} {
		expect(t, app.do("POST", "/v1/notifications/subscribe", user, domain.SubscribeNotificationRequest{Token: tok}), http.StatusOK, nil)
	}
	var n domain.KenfixNotifyResult
	expect(t, app.do("POST", "/v1/kenfix/notify-today", mock.UserAdminA, nil), http.StatusOK, &n)
	if !n.Sent || len(n.Rooms) != 1 {
		t.Fatalf("aviso: %+v", n)
	}
	msgs := app.push.Messages()
	if len(msgs) != 1 || !strings.Contains(msgs[0].Title, "201") || len(msgs[0].Tokens) != 1 || msgs[0].Tokens[0] != "tok-carlos" ||
		msgs[0].Data["type"] != "KENFIX_BLOCKS_TODAY" {
		t.Fatalf("push: %+v", msgs)
	}
	if in := inbox(t, app, mock.UserAdminA); len(in.Items) != 1 || in.Items[0].Type != domain.InboxKenfixBlocksToday || in.Items[0].OrderID != nil {
		t.Fatalf("bandeja del admin: %+v", in)
	}
	if in := inbox(t, app, mock.UserAppA); len(in.Items) != 0 {
		t.Fatalf("el colaborador recibió el aviso: %+v", in)
	}
	expect(t, app.do("POST", "/v1/kenfix/notify-today", mock.UserAdminA, nil), http.StatusOK, &n)
	if n.Sent {
		t.Fatal("el aviso salió dos veces")
	}

	// editar: sin fecha, prioridad
	var b domain.KenfixBlock
	expect(t, app.do("PATCH", "/v1/kenfix/blocks/"+blk.ID, mock.UserTechA, map[string]any{"blockDate": nil, "priority": "BAJA"}), http.StatusOK, &b)
	if b.BlockDate != nil || b.Priority != "BAJA" {
		t.Fatalf("bloqueo editado: %+v", b)
	}
	expect(t, app.do("PATCH", "/v1/kenfix/blocks/"+blk.ID, mock.UserTechA,
		map[string]any{"blockDate": "2026-12-20", "returnDate": "2026-12-19"}), http.StatusBadRequest, nil)
	expect(t, app.do("PATCH", "/v1/kenfix/blocks/"+blk.ID, mock.UserTechB, map[string]any{"priority": "ALTA"}), http.StatusNotFound, nil)

	// fechas desde el PDF de recepción
	var dates domain.KenfixBlockDatesResult
	expect(t, app.do("POST", "/v1/kenfix/blocks/dates", mock.UserTechA, domain.KenfixBlockDatesRequest{Items: []domain.KenfixBlockDateItem{
		{Room: 201, BlockDate: "2026-12-18", ReturnDate: ptr("2026-12-19")}, {Room: 102, BlockDate: "2026-12-18"},
	}}), http.StatusOK, &dates)
	if len(dates.Applied) != 1 || dates.Applied[0] != 201 || len(dates.Ignored) != 1 {
		t.Fatalf("fechas: %+v", dates)
	}

	// hecho / anular / reabrir
	expect(t, app.do("POST", "/v1/kenfix/blocks/"+blk.ID+"/done", mock.UserTechB, nil), http.StatusNotFound, nil)
	expect(t, app.do("POST", "/v1/kenfix/blocks/"+blk.ID+"/done", mock.UserTechA, nil), http.StatusOK, &b)
	if b.Status != domain.BlockDone || b.ClosedAt == nil || b.ClosedByName == nil || *b.ClosedByName != "Carlos Gómez" {
		t.Fatalf("hecho: %+v", b)
	}
	expect(t, app.do("POST", "/v1/kenfix/blocks/"+blk.ID+"/done", mock.UserTechA, nil), http.StatusConflict, nil)
	expect(t, app.do("PATCH", "/v1/kenfix/blocks/"+blk.ID, mock.UserTechA, map[string]any{"priority": "ALTA"}), http.StatusConflict, nil)
	var closed []domain.KenfixBlock
	expect(t, app.do("GET", "/v1/kenfix/blocks?status=CLOSED", mock.UserTechA, nil), http.StatusOK, &closed)
	if len(closed) != 1 || closed[0].ID != blk.ID {
		t.Fatalf("cerrados: %+v", closed)
	}
	expect(t, app.do("GET", "/v1/kenfix/blocks?status=X", mock.UserTechA, nil), http.StatusBadRequest, nil)
	expect(t, app.do("POST", "/v1/kenfix/blocks/"+blk.ID+"/reopen", mock.UserTechA, nil), http.StatusOK, &b)
	if b.Status != domain.BlockOpen || b.ClosedAt != nil {
		t.Fatalf("reabierto: %+v", b)
	}
	expect(t, app.do("POST", "/v1/kenfix/blocks/"+blk.ID+"/cancel", mock.UserTechA, nil), http.StatusOK, &b)
	if b.Status != domain.BlockCancelled {
		t.Fatalf("anulado: %+v", b)
	}
	expect(t, app.do("POST", "/v1/kenfix/blocks/"+blk.ID+"/reopen", mock.UserTechA, nil), http.StatusOK, nil)

	// una revisión OK que cierra el bloqueo abierto
	ok := review(201, "", domain.KenfixOK)
	ok.CloseOpenBlock = true
	expect(t, app.do("POST", "/v1/kenfix/reviews", mock.UserTechA, ok), http.StatusCreated, nil)
	expect(t, app.do("GET", "/v1/kenfix/blocks", mock.UserTechA, nil), http.StatusOK, &open)
	if len(open) != 0 {
		t.Fatalf("la revisión OK no cerró el bloqueo: %+v", open)
	}

	// borrar la revisión que abrió un bloqueo lo anula
	other := review(102, "", domain.KenfixBlockPending)
	expect(t, app.do("POST", "/v1/kenfix/reviews", mock.UserTechA, other), http.StatusCreated, &r)
	if r.BlockPriority == nil || *r.BlockPriority != "MEDIA" {
		t.Fatalf("prioridad por defecto: %+v", r)
	}
	expect(t, app.do("DELETE", "/v1/kenfix/reviews/"+other.ID, mock.UserTechA, nil), http.StatusNoContent, nil)
	expect(t, app.do("GET", "/v1/kenfix/blocks", mock.UserTechA, nil), http.StatusOK, &open)
	if len(open) != 0 {
		t.Fatalf("el bloqueo de la revisión borrada sigue abierto: %+v", open)
	}

	// corregir la revisión que abrió el bloqueo a OK lo anula
	third := review(202, "", domain.KenfixBlockImmediate)
	expect(t, app.do("POST", "/v1/kenfix/reviews", mock.UserTechA, third), http.StatusCreated, &r)
	expect(t, app.do("PATCH", "/v1/kenfix/reviews/"+third.ID, mock.UserTechA, map[string]any{"status": "OK"}), http.StatusOK, nil)
	var got domain.KenfixBlock
	if r.BlockID == nil {
		t.Fatal("sin bloqueo")
	}
	expect(t, app.do("GET", "/v1/kenfix/blocks?status=CLOSED", mock.UserTechA, nil), http.StatusOK, &closed)
	for _, c := range closed {
		if c.ID == *r.BlockID {
			got = c
		}
	}
	if got.Status != domain.BlockCancelled {
		t.Fatalf("bloqueo de la revisión corregida: %+v", got)
	}

	var mark domain.KenfixExportMark
	expect(t, app.do("POST", "/v1/kenfix/blocks/exported", mock.UserTechA, nil), http.StatusOK, &mark)
	if mark.PreviousExportAt != nil {
		t.Fatal("primera exportación con fecha anterior")
	}
	expect(t, app.do("POST", "/v1/kenfix/blocks/exported", mock.UserTechA, nil), http.StatusOK, &mark)
	if mark.PreviousExportAt == nil {
		t.Fatal("la segunda exportación no recuerda la anterior")
	}
}

func TestKenfixVacancy(t *testing.T) {
	app := kenfixApp(t)
	rr := app.do("GET", "/v1/kenfix/vacancy/today", mock.UserTechA, nil)
	expect(t, rr, http.StatusOK, nil)
	if strings.TrimSpace(rr.Body.String()) != "null" {
		t.Fatalf("lista sin cargar: %s", rr.Body.String())
	}

	var res domain.KenfixVacancyResult
	expect(t, app.do("PUT", "/v1/kenfix/vacancy/today", mock.UserTechA, domain.KenfixVacancyRequest{Items: []domain.KenfixVacancyItem{
		{Room: 201, RawStatus: "Departed/ Arrival"}, {Room: 101, RawStatus: "Vacant"}, {Room: 999}, {Room: 101},
	}}), http.StatusOK, &res)
	if len(res.Ignored) != 1 || len(res.List.Items) != 2 || res.List.Items[0].Room != 101 || res.List.Items[0].Arrival ||
		!res.List.Items[1].Arrival || res.List.Date != "2026-12-16" || res.List.LoadedByName != "Carlos Gómez" {
		t.Fatalf("lista: %+v", res)
	}
	expect(t, app.do("PUT", "/v1/kenfix/vacancy/today", mock.UserTechA,
		domain.KenfixVacancyRequest{Items: []domain.KenfixVacancyItem{{Room: 999}}}), http.StatusBadRequest, nil)
	if p := kenfixPlan(t, app, mock.UserTechA); p.Vacancy == nil || len(p.Vacancy.Items) != 2 {
		t.Fatalf("lista en el plan: %+v", p.Vacancy)
	}
	if p := kenfixPlan(t, app, mock.UserTechB); p.Vacancy != nil {
		t.Fatal("el hotel B ve la lista del A")
	}

	// al otro día la lista de ayer no se usa
	app.setClock(kenfixNow.Add(24 * time.Hour))
	if p := kenfixPlan(t, app, mock.UserTechA); p.Vacancy != nil || p.Today != "2026-12-17" {
		t.Fatalf("se usó la lista de ayer: %+v", p.Vacancy)
	}
}

func TestKenfixPriorityOrder(t *testing.T) {
	app := newTestApp(t)
	app.setClock(kenfixNow)
	expect(t, app.do("POST", "/v1/kenfix/rooms", mock.UserAdminA, domain.KenfixRoomsRequest{Numbers: []int{101, 102, 103, 104, 105}}),
		http.StatusOK, nil)
	expect(t, app.do("PUT", "/v1/kenfix/rooms/frequencies", mock.UserAdminA,
		domain.KenfixFrequenciesRequest{Three: []int{105}, Two: []int{104}}), http.StatusOK, nil)
	expect(t, app.do("PUT", "/v1/kenfix/rooms/usage", mock.UserAdminA, domain.KenfixUsageRequest{Items: []domain.KenfixUsageItem{
		{Room: 102, Nights: 50}, {Room: 103, Nights: 300},
	}}), http.StatusOK, nil)
	// la 101 vencida hace mucho: entre las de 1× gana por atraso sobre la que no tiene uso cargado
	expect(t, app.do("POST", "/v1/kenfix/reviews", mock.UserTechA, review(101, "2026-01-10", domain.KenfixOK)), http.StatusCreated, nil)

	p := kenfixPlan(t, app, mock.UserTechA)
	want := map[int]int{105: 0, 104: 1, 103: 2, 102: 3, 101: 4}
	for n, rank := range want {
		r := planRoom(t, p, n)
		if r.PriorityRank == nil || *r.PriorityRank != rank {
			t.Fatalf("orden de la %d: %v (plan %+v)", n, r.PriorityRank, p.Rooms)
		}
	}
	if r := planRoom(t, p, 101); r.State != domain.RoomOverdue {
		t.Fatalf("101: %+v", r)
	}
	// 3 + 2 + 1 + 1 + 1 = 8 revisiones por ciclo de 180 días → meta semanal 1
	if p.Week.ReviewsPerCycle != 8 || p.Week.Goal != 1 {
		t.Fatalf("meta: %+v", p.Week)
	}
}

func TestKenfixImport(t *testing.T) {
	app := newTestApp(t)
	app.setClock(kenfixNow)
	body := domain.KenfixImportRequest{
		Rooms: []domain.KenfixImportRoom{{Number: "0101", Frequency: ptr(3)}, {Number: 102}, {Number: "abc"}},
		Reviews: []domain.KenfixImportReview{
			{Room: "101", Date: "2026-11-01", Status: "OK"},
			{Room: 102, Date: "05/12/2026", Status: "BLOCK_PENDING", BlockPriority: ptr("ALTA"), Details: "Humedad"},
			{Room: 555, Date: "2026-11-01", Status: "OK"},
			{Room: 101, Date: "2027-01-01", Status: "OK"},
		},
		Usage: map[string]int{"0101": 120, "777": 4},
	}
	var res domain.KenfixImportResult
	expect(t, app.do("POST", "/v1/kenfix/import?dryRun=true", mock.UserAdminA, body), http.StatusOK, &res)
	if !res.DryRun || res.RoomsAdded != 2 || res.ReviewsAdded != 2 || res.UsageApplied != 1 || len(res.Warnings) != 4 {
		t.Fatalf("simulación: %+v", res)
	}
	if p := kenfixPlan(t, app, mock.UserAdminA); len(p.Rooms) != 0 {
		t.Fatal("la simulación guardó datos")
	}

	expect(t, app.do("POST", "/v1/kenfix/import", mock.UserAdminA, body), http.StatusOK, &res)
	p := kenfixPlan(t, app, mock.UserAdminA)
	if res.DryRun || len(p.Rooms) != 2 || planRoom(t, p, 101).Frequency != 3 || len(p.Blocks) != 1 || p.Blocks[0].Room != 102 || p.UsageLoaded != 1 {
		t.Fatalf("importado: %+v / %+v", res, p)
	}
	// importar de nuevo no duplica
	expect(t, app.do("POST", "/v1/kenfix/import", mock.UserAdminA, body), http.StatusOK, &res)
	if res.ReviewsAdded != 0 || res.ReviewsExisting != 2 || res.RoomsAdded != 0 {
		t.Fatalf("reimportado: %+v", res)
	}
	var page domain.Page[domain.KenfixReview]
	expect(t, app.do("GET", "/v1/kenfix/reviews", mock.UserAdminA, nil), http.StatusOK, &page)
	if len(page.Items) != 2 {
		t.Fatalf("revisiones después de reimportar: %d", len(page.Items))
	}
}

// El aviso automático solo sale entre las 7:00 y la hora de liberación, una vez por día.
func TestKenfixDailyNotificationWindow(t *testing.T) {
	app := kenfixApp(t)
	pending := review(201, "", domain.KenfixBlockPending)
	pending.BlockDate = ptr("2026-12-17")
	expect(t, app.do("POST", "/v1/kenfix/reviews", mock.UserTechA, pending), http.StatusCreated, nil)

	now := kenfixNow
	push := &mock.PushSender{}
	users := mock.NewUserRepository(app.store)
	svc := services.NewKenfixService(services.KenfixDeps{
		Kenfix: mock.NewKenfixRepository(app.store), Hotels: mock.NewHotelRepository(app.store),
		Notifier: services.NewNotificationService(mock.NewNotificationRepository(app.store), users, push),
		Clock:    func() time.Time { return now },
	})
	sentTo := func(at time.Time) []string {
		t.Helper()
		now = at
		res, err := svc.RunDailyNotifications(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, r := range res {
			if r.Sent {
				out = append(out, r.HotelID)
			}
		}
		return out
	}
	// hoy no se bloquea nada
	if got := sentTo(kenfixNow); len(got) != 0 {
		t.Fatalf("aviso sin bloqueos: %v", got)
	}
	tomorrow := kenfixNow.Add(24 * time.Hour)
	// 06:30 en Montevideo: todavía no
	if got := sentTo(tomorrow.Add(-3*time.Hour - 30*time.Minute)); len(got) != 0 {
		t.Fatalf("aviso antes de las 7: %v", got)
	}
	// 10:00: sale una vez, solo del hotel A
	if got := sentTo(tomorrow); len(got) != 1 || got[0] != mock.HotelA {
		t.Fatalf("aviso: %v", got)
	}
	if got := sentTo(tomorrow.Add(15 * time.Minute)); len(got) != 0 {
		t.Fatalf("aviso repetido: %v", got)
	}
	// al otro día también se bloquea: a las 12:30 ya se liberó y no sale; a las 11:00 sí
	var open []domain.KenfixBlock
	expect(t, app.do("GET", "/v1/kenfix/blocks", mock.UserTechA, nil), http.StatusOK, &open)
	expect(t, app.do("PATCH", "/v1/kenfix/blocks/"+open[0].ID, mock.UserTechA, map[string]any{"blockDate": "2026-12-18"}), http.StatusOK, nil)
	next := tomorrow.Add(24 * time.Hour)
	if got := sentTo(next.Add(2*time.Hour + 30*time.Minute)); len(got) != 0 {
		t.Fatalf("aviso después de la liberación: %v", got)
	}
	if got := sentTo(next.Add(time.Hour)); len(got) != 1 {
		t.Fatalf("aviso del día siguiente: %v", got)
	}
}
