package mock

import (
	"context"
	"sort"
	"strings"

	"github.com/google/uuid"

	"hotels-management-backend-service/internal/core/domain"
	"hotels-management-backend-service/internal/core/ports"
)

type equipmentRow struct {
	domain.Equipment
	hotelID string
}

type templateRow struct {
	domain.ControlTemplate // Items se arma al leer
	hotelID                string
}

type runRow struct {
	domain.NewControlRun
	createdAt int64
}

// controlData son las tablas de controles del Store.
type controlData struct {
	equipment []*equipmentRow
	templates []*templateRow
	items     []*domain.ControlTemplateItem
	runs      map[string]*runRow
}

func init() { provisioners = append(provisioners, provisionControls) }

type seedItem struct {
	section, key, code, label string
	kind                      domain.ItemKind
	opts                      domain.StateOptions
	unit                      string
	min, max                  *float64
}

// provisionControls carga equipos y plantillas como sigema_seed_hotel_controls
// (una versión reducida de la rutina SAC).
func provisionControls(s *Store, hotelID string) {
	c := &s.ctl
	if c.runs == nil {
		c.runs = map[string]*runRow{}
	}
	codes := map[string]string{}
	for _, e := range []struct {
		system domain.EquipmentSystem
		code   string
		name   string
	}{
		{domain.SystemElectrical, "TG", "Tablero general"}, {domain.SystemElectrical, "GEN", "Generador"},
		{domain.SystemPumps, "B-PRES", "Bomba de presurización"}, {domain.SystemPumps, "B-ELEV", "Bombas elevadoras"},
		{domain.SystemFire, "INC-J", "Bomba jockey (incendio)"}, {domain.SystemHVAC, "AA", "Aire acondicionado"},
		{domain.SystemHotWater, "C1", "Caldera C1"}, {domain.SystemHotWater, "ACS", "Salida ACS"},
		{domain.SystemHotWater, "BSC1", "Bomba BSC1"}, {domain.SystemPool, "C3", "Caldera C3 (piscina)"},
		{domain.SystemPool, "FILTRO", "Filtro (piscina)"}, {domain.SystemPool, "BOMBA", "Bomba (piscina)"},
		{domain.SystemPool, "TE", "Tablero eléctrico (piscina)"}, {domain.SystemPool, "CLOR", "Clorador (piscina)"},
	} {
		id := uuid.NewString()
		code := e.code
		codes[code] = id
		c.equipment = append(c.equipment, &equipmentRow{hotelID: hotelID, Equipment: domain.Equipment{
			ID: id, System: e.system, Code: &code, Name: e.name, Active: true, CreatedAt: s.now(),
		}})
	}
	addTemplate := func(t domain.ControlType, name string, shifts []domain.Shift, items []seedItem) {
		tpl := &templateRow{hotelID: hotelID, ControlTemplate: domain.ControlTemplate{
			ID: uuid.NewString(), Type: t, Name: name, ExpectedShifts: shifts, Version: 1, Active: true,
		}}
		c.templates = append(c.templates, tpl)
		for i, it := range items {
			item := &domain.ControlTemplateItem{
				ID: uuid.NewString(), TemplateID: tpl.ID, Key: it.key, Section: it.section, Label: it.label,
				Kind: it.kind, NormalMin: it.min, NormalMax: it.max, Position: i + 1, Active: true,
			}
			if id, ok := codes[it.code]; ok {
				item.EquipmentID = &id
			}
			if it.opts != "" {
				item.StateOptions = ptr(it.opts)
			}
			if it.unit != "" {
				item.Unit = ptr(it.unit)
			}
			c.items = append(c.items, item)
		}
	}
	state := func(section, code, label string) seedItem {
		return seedItem{section: section, key: "state:" + code, code: code, label: label, kind: domain.ItemKindState, opts: domain.StatesOnOff}
	}
	addTemplate(domain.ControlDailyChecklist, "Check list diario", []domain.Shift{domain.ShiftMorning, domain.ShiftNight}, []seedItem{
		state("Tablero y generador", "TG", "Tablero general"),
		state("Tablero y generador", "GEN", "Generador"),
		state("Bombas", "B-PRES", "Presurización"),
		state("Bombas", "B-ELEV", "Elevadoras"),
		state("Sistema de incendio", "INC-J", "Bomba jockey"),
		state("HVAC", "AA", "Aire acondicionado"),
	})
	addTemplate(domain.ControlHotWaterRoutine, "Rutina agua caliente (SAC)", []domain.Shift{domain.ShiftMorning}, []seedItem{
		{section: "Principal", key: "status:C1", code: "C1", label: "Caldera C1 · estado", kind: domain.ItemKindState, opts: domain.StatesInService},
		{section: "Principal", key: "temp:C1", code: "C1", label: "Caldera C1 · temperatura", kind: domain.ItemKindNumber, unit: "°C", min: ptr(55.0), max: ptr(65.0)},
		{section: "Principal", key: "temp:ACS", code: "ACS", label: "Salida ACS", kind: domain.ItemKindNumber, unit: "°C", min: ptr(50.0), max: ptr(60.0)},
		{section: "Principal", key: "pump:BSC1", code: "BSC1", label: "Bomba BSC1", kind: domain.ItemKindState, opts: domain.StatesOnOff},
		{section: "Piscina", key: "status:C3", code: "C3", label: "Caldera C3 · estado", kind: domain.ItemKindState, opts: domain.StatesInService},
		{section: "Piscina", key: "temp:C3", code: "C3", label: "Caldera C3 · temperatura", kind: domain.ItemKindNumber, unit: "°C"},
	})
	// Igual que sigema_seed_hotel_pool (00014).
	num := func(section, key, label, unit string) seedItem {
		return seedItem{section: section, key: key, label: label, kind: domain.ItemKindNumber, unit: unit}
	}
	st := func(section, key, code, label string, opts domain.StateOptions) seedItem {
		return seedItem{section: section, key: key, code: code, label: label, kind: domain.ItemKindState, opts: opts}
	}
	ph := num("Agua", "num:ph", "pH", "")
	ph.min, ph.max = ptr(7.2), ptr(7.6)
	addTemplate(domain.ControlPoolRoutine, "Rutina piscina", []domain.Shift{domain.ShiftMorning, domain.ShiftNight}, []seedItem{
		ph,
		num("Agua", "num:cl", "Cloro", "ppm"),
		num("Agua", "num:temp", "Temperatura", "°C"),
		num("Agua", "num:salt", "Sal", "ppm"),
		st("Equipos", "state:FILTRO", "FILTRO", "Filtro", domain.StatesOkFail),
		st("Equipos", "state:BOMBA", "BOMBA", "Bomba", domain.StatesOkFail),
		st("Equipos", "state:TE", "TE", "Tablero eléctrico", domain.StatesOkFail),
		st("Equipos", "state:CLOR", "CLOR", "Clorador", domain.StatesOkFail),
		st("Equipos", "state:C3", "C3", "Caldera", domain.StatesInService),
		st("Válvulas", "state:V-SKIM", "", "Skimmer", domain.StatesOpenClose),
		st("Válvulas", "state:V-ASP", "", "Aspiración", domain.StatesOpenClose),
		st("Válvulas", "state:V-FONDO", "", "Fondo", domain.StatesOpenClose),
		num("Ajustes", "num:salt_add", "Sal agregada", "kg"),
		num("Ajustes", "num:ph_add", "Corrector de pH", "L"),
	})
}

type controlRepository struct{ s *Store }

func NewControlRepository(s *Store) ports.ControlRepository { return &controlRepository{s: s} }

func (s *Store) templateWithItems(t *templateRow, includeInactive bool) domain.ControlTemplate {
	out := t.ControlTemplate
	out.Items = []domain.ControlTemplateItem{}
	for _, it := range s.ctl.items {
		if it.TemplateID == t.ID && (it.Active || includeInactive) {
			out.Items = append(out.Items, *it)
		}
	}
	sort.SliceStable(out.Items, func(i, j int) bool { return out.Items[i].Position < out.Items[j].Position })
	return out
}

func (r *controlRepository) ListTemplates(_ context.Context, hotelID string, t domain.ControlType, includeInactive bool) ([]domain.ControlTemplate, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	out := []domain.ControlTemplate{}
	for _, tpl := range r.s.ctl.templates {
		if tpl.hotelID == hotelID && (t == "" || tpl.Type == t) && (tpl.Active || includeInactive) {
			out = append(out, r.s.templateWithItems(tpl, includeInactive))
		}
	}
	return out, nil
}

func (s *Store) findTemplate(hotelID, id string) *templateRow {
	for _, t := range s.ctl.templates {
		if t.hotelID == hotelID && t.ID == id {
			return t
		}
	}
	return nil
}

func (r *controlRepository) GetTemplate(_ context.Context, hotelID, id string) (*domain.ControlTemplate, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	t := r.s.findTemplate(hotelID, id)
	if t == nil {
		return nil, domain.NotFound("plantilla no encontrada")
	}
	out := r.s.templateWithItems(t, true)
	return &out, nil
}

func (r *controlRepository) UpdateItem(_ context.Context, hotelID, id string, change func(domain.ControlTemplateItem) (*domain.ControlTemplateItem, error)) (*domain.ControlTemplateItem, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	for _, it := range r.s.ctl.items {
		if it.ID != id {
			continue
		}
		tpl := r.s.findTemplate(hotelID, it.TemplateID)
		if tpl == nil {
			break
		}
		next, err := change(*it)
		if err != nil {
			return nil, err
		}
		if next == nil {
			cp := *it
			return &cp, nil
		}
		*it = *next
		tpl.Version++
		cp := *it
		return &cp, nil
	}
	return nil, domain.NotFound("ítem no encontrado")
}

func (r *controlRepository) CreateRun(_ context.Context, run domain.NewControlRun) (bool, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	if existing, ok := r.s.ctl.runs[run.ID]; ok {
		if existing.HotelID != run.HotelID {
			return false, domain.Conflict("ID_TAKEN", "ese id ya está en uso; generá uno nuevo")
		}
		return false, nil
	}
	r.s.seq++
	r.s.ctl.runs[run.ID] = &runRow{NewControlRun: run, createdAt: int64(r.s.seq)}
	return true, nil
}

// buildRun arma la vista del control (withValues = detalle).
func (s *Store) buildRun(row *runRow, withValues bool) domain.ControlRun {
	tpl := s.findTemplate(row.HotelID, row.TemplateID)
	out := domain.ControlRun{
		ID: row.ID, Type: tpl.Type, TemplateID: tpl.ID, TemplateName: tpl.Name, TemplateVersion: row.TemplateVersion,
		OperatorID: row.OperatorID, Shift: row.Shift, PerformedAt: row.PerformedAt, LocalDate: row.LocalDate,
		Notes: row.Notes, CreatedAt: row.PerformedAt,
	}
	if u, ok := s.users[row.OperatorID]; ok {
		out.OperatorName = u.Name
	}
	items := map[string]*domain.ControlTemplateItem{}
	for _, it := range s.ctl.items {
		items[it.ID] = it
	}
	if withValues {
		out.Values = []domain.ControlValue{}
	}
	for _, v := range row.Values {
		if v.OutOfRange {
			out.OutOfRangeCount++
		}
		if v.State != nil && v.State.Down() {
			out.DownCount++
		}
		if withValues {
			it := items[v.ItemID]
			out.Values = append(out.Values, domain.ControlValue{
				ItemID: v.ItemID, Key: it.Key, Section: it.Section, Label: it.Label, Kind: it.Kind, State: v.State,
				Number: v.Number, Text: v.Text, Unit: it.Unit, NormalMin: v.NormalMin, NormalMax: v.NormalMax, OutOfRange: v.OutOfRange,
			})
		}
	}
	return out
}

func (r *controlRepository) GetRun(_ context.Context, hotelID, id string) (*domain.ControlRun, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	row, ok := r.s.ctl.runs[strings.ToLower(id)]
	if !ok || row.HotelID != hotelID {
		return nil, domain.NotFound("control no encontrado")
	}
	run := r.s.buildRun(row, true)
	return &run, nil
}

// sortedRuns devuelve los controles del hotel del más nuevo al más viejo.
func (s *Store) sortedRuns(hotelID string, match func(*runRow) bool) []*runRow {
	var rows []*runRow
	for _, row := range s.ctl.runs {
		if row.HotelID == hotelID && match(row) {
			rows = append(rows, row)
		}
	}
	sort.Slice(rows, func(i, j int) bool {
		if !rows[i].PerformedAt.Equal(rows[j].PerformedAt) {
			return rows[i].PerformedAt.After(rows[j].PerformedAt)
		}
		return rows[i].ID > rows[j].ID
	})
	return rows
}

func (r *controlRepository) typeOf(row *runRow) domain.ControlType {
	if t := r.s.findTemplate(row.HotelID, row.TemplateID); t != nil {
		return t.Type
	}
	return ""
}

func (r *controlRepository) LatestRun(_ context.Context, hotelID string, t domain.ControlType) (*domain.ControlRun, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	rows := r.s.sortedRuns(hotelID, func(row *runRow) bool { return r.typeOf(row) == t })
	if len(rows) == 0 {
		return nil, nil
	}
	run := r.s.buildRun(rows[0], true)
	return &run, nil
}

func (r *controlRepository) ListRuns(_ context.Context, hotelID string, f domain.ControlRunFilter, q domain.PageQuery) (domain.Page[domain.ControlRun], error) {
	cur, err := domain.DecodeCursor(q.Cursor)
	if err != nil {
		return domain.Page[domain.ControlRun]{}, err
	}
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	rows := r.s.sortedRuns(hotelID, func(row *runRow) bool {
		return (f.Type == "" || r.typeOf(row) == f.Type) &&
			(f.From == nil || row.LocalDate >= *f.From) && (f.To == nil || row.LocalDate <= *f.To)
	})
	limit := q.LimitOr(50, 200)
	page := domain.Page[domain.ControlRun]{Items: []domain.ControlRun{}}
	for _, row := range rows {
		if cur != nil {
			t, err := cur.Time()
			if err != nil {
				return page, err
			}
			if row.PerformedAt.After(t) || (row.PerformedAt.Equal(t) && row.ID >= cur.ID) {
				continue
			}
		}
		if len(page.Items) == limit {
			last := page.Items[limit-1]
			page.NextCursor = domain.TimeCursor(last.PerformedAt, last.ID)
			break
		}
		page.Items = append(page.Items, r.s.buildRun(row, f.WithValues))
	}
	return page, nil
}

// ── Equipos ─────────────────────────────────────────────────────────────────

type equipmentRepository struct{ s *Store }

func NewEquipmentRepository(s *Store) ports.EquipmentRepository { return &equipmentRepository{s: s} }

func (s *Store) equipmentView(e *equipmentRow) domain.Equipment {
	out := e.Equipment
	out.Sector = nil
	if out.SectorID != nil {
		if c := s.catalogFind(domain.CatalogSector, e.hotelID, func(c *catalogRow) bool { return c.ID == *out.SectorID }); c != nil {
			out.Sector = ptr(c.Name)
		}
	}
	return out
}

func (r *equipmentRepository) List(_ context.Context, hotelID string, includeInactive bool) ([]domain.Equipment, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	out := []domain.Equipment{}
	for _, e := range r.s.ctl.equipment {
		if e.hotelID == hotelID && (e.Active || includeInactive) {
			out = append(out, r.s.equipmentView(e))
		}
	}
	return out, nil
}

func (r *equipmentRepository) find(hotelID, id string) *equipmentRow {
	for _, e := range r.s.ctl.equipment {
		if e.hotelID == hotelID && e.ID == id {
			return e
		}
	}
	return nil
}

func (r *equipmentRepository) Get(_ context.Context, hotelID, id string) (*domain.Equipment, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	if e := r.find(hotelID, id); e != nil {
		v := r.s.equipmentView(e)
		return &v, nil
	}
	return nil, domain.NotFound("equipo no encontrado")
}

func (r *equipmentRepository) duplicate(hotelID, id string, name, code *string) error {
	for _, e := range r.s.ctl.equipment {
		if e.hotelID != hotelID || e.ID == id {
			continue
		}
		if name != nil && strings.EqualFold(e.Name, *name) {
			return domain.Conflict("DUPLICATE", "ya existe un registro con ese nombre")
		}
		if code != nil && e.Code != nil && *e.Code == *code {
			return domain.Conflict("DUPLICATE", "ya existe un equipo con ese código")
		}
	}
	return nil
}

func (r *equipmentRepository) Create(_ context.Context, hotelID string, req domain.EquipmentRequest) (*domain.Equipment, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	if err := r.duplicate(hotelID, "", req.Name, req.Code.Value); err != nil {
		return nil, err
	}
	e := &equipmentRow{hotelID: hotelID, Equipment: domain.Equipment{
		ID: uuid.NewString(), System: domain.EquipmentSystem(*req.System), Code: req.Code.Value, Name: *req.Name,
		SectorID: req.SectorID.Value, Active: true, CreatedAt: r.s.now(),
	}}
	r.s.ctl.equipment = append(r.s.ctl.equipment, e)
	v := r.s.equipmentView(e)
	return &v, nil
}

func (r *equipmentRepository) Update(_ context.Context, hotelID, id string, req domain.EquipmentRequest) (*domain.Equipment, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	e := r.find(hotelID, id)
	if e == nil {
		return nil, domain.NotFound("equipo no encontrado")
	}
	var code *string
	if req.Code.Set {
		code = req.Code.Value
	}
	if err := r.duplicate(hotelID, id, req.Name, code); err != nil {
		return nil, err
	}
	if req.System != nil {
		e.System = domain.EquipmentSystem(*req.System)
	}
	if req.Code.Set {
		e.Code = req.Code.Value
	}
	if req.Name != nil {
		e.Name = *req.Name
	}
	if req.SectorID.Set {
		e.SectorID = req.SectorID.Value
	}
	if req.Active != nil {
		e.Active = *req.Active
	}
	v := r.s.equipmentView(e)
	return &v, nil
}
