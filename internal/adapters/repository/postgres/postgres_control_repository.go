package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"

	"hotels-management-backend-service/internal/core/domain"
	"hotels-management-backend-service/internal/core/ports"
)

const (
	errTemplateNotFound = "plantilla no encontrada"
	errItemNotFound     = "ítem no encontrado"
	errRunNotFound      = "control no encontrado"
)

type controlRepository struct {
	db *sql.DB
}

func NewControlRepository(db *sql.DB) ports.ControlRepository {
	return &controlRepository{db: db}
}

// ── Plantillas ──────────────────────────────────────────────────────────────

const templateCols = `t.id, t.type, t.name, t.expected_shifts, t.version, t.active`

func scanTemplate(s scanner) (*domain.ControlTemplate, error) {
	var t domain.ControlTemplate
	var shifts []string
	if err := s.Scan(&t.ID, &t.Type, &t.Name, pq.Array(&shifts), &t.Version, &t.Active); err != nil {
		return nil, err
	}
	for _, sh := range shifts {
		t.ExpectedShifts = append(t.ExpectedShifts, domain.Shift(sh))
	}
	t.Items = []domain.ControlTemplateItem{}
	return &t, nil
}

const itemCols = `i.id, i.template_id, i.key, i.section, i.equipment_id, i.label, i.kind, i.state_options, i.unit,
	i.normal_min, i.normal_max, i.position, i.active`

func scanItem(s scanner) (*domain.ControlTemplateItem, error) {
	var i domain.ControlTemplateItem
	var equipment, opts, unit sql.NullString
	var mn, mx sql.NullFloat64
	if err := s.Scan(&i.ID, &i.TemplateID, &i.Key, &i.Section, &equipment, &i.Label, &i.Kind, &opts, &unit,
		&mn, &mx, &i.Position, &i.Active); err != nil {
		return nil, err
	}
	i.EquipmentID, i.Unit = strPtr(equipment), strPtr(unit)
	if opts.Valid {
		o := domain.StateOptions(opts.String)
		i.StateOptions = &o
	}
	i.NormalMin, i.NormalMax = floatPtr(mn), floatPtr(mx)
	return &i, nil
}

func floatPtr(n sql.NullFloat64) *float64 {
	if !n.Valid {
		return nil
	}
	v := n.Float64
	return &v
}

func nullFloat(f *float64) any {
	if f == nil {
		return nil
	}
	return *f
}

func (r *controlRepository) ListTemplates(ctx context.Context, hotelID string, t domain.ControlType, includeInactive bool) ([]domain.ControlTemplate, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT `+templateCols+` FROM control_templates t
		WHERE t.hotel_id = $1 AND ($2 = '' OR t.type = $2) AND (t.active OR $3)
		ORDER BY t.type, t.created_at, t.id LIMIT 50`, hotelID, string(t), includeInactive)
	if err != nil {
		return nil, wrap(err, "listando plantillas")
	}
	defer rows.Close()
	out := []domain.ControlTemplate{}
	for rows.Next() {
		tpl, err := scanTemplate(rows)
		if err != nil {
			return nil, wrap(err, "leyendo plantillas")
		}
		out = append(out, *tpl)
	}
	if err := rows.Err(); err != nil {
		return nil, wrap(err, "leyendo plantillas")
	}
	return out, r.loadItems(ctx, hotelID, out, includeInactive)
}

func (r *controlRepository) loadItems(ctx context.Context, hotelID string, templates []domain.ControlTemplate, includeInactive bool) error {
	if len(templates) == 0 {
		return nil
	}
	ids := make([]string, len(templates))
	idx := map[string]int{}
	for n, t := range templates {
		ids[n] = t.ID
		idx[t.ID] = n
	}
	rows, err := r.db.QueryContext(ctx, `SELECT `+itemCols+` FROM control_template_items i
		WHERE i.hotel_id = $3 AND i.template_id = ANY($1::uuid[]) AND (i.active OR $2)
		ORDER BY i.template_id, i.position, i.id LIMIT 2000`, pq.Array(ids), includeInactive, hotelID)
	if err != nil {
		return wrap(err, "listando ítems")
	}
	defer rows.Close()
	for rows.Next() {
		it, err := scanItem(rows)
		if err != nil {
			return wrap(err, "leyendo ítems")
		}
		n := idx[it.TemplateID]
		templates[n].Items = append(templates[n].Items, *it)
	}
	return wrap(rows.Err(), "leyendo ítems")
}

func (r *controlRepository) GetTemplate(ctx context.Context, hotelID, id string) (*domain.ControlTemplate, error) {
	tpl, err := scanTemplate(r.db.QueryRowContext(ctx, `SELECT `+templateCols+` FROM control_templates t
		WHERE t.hotel_id = $1 AND t.id = $2`, hotelID, id))
	if err != nil {
		return nil, wrap(mapErr(err, errTemplateNotFound), "buscando plantilla")
	}
	list := []domain.ControlTemplate{*tpl}
	if err := r.loadItems(ctx, hotelID, list, true); err != nil {
		return nil, err
	}
	return &list[0], nil
}

func (r *controlRepository) UpdateItem(ctx context.Context, hotelID, id string, change func(domain.ControlTemplateItem) (*domain.ControlTemplateItem, error)) (*domain.ControlTemplateItem, error) {
	var result *domain.ControlTemplateItem
	err := inTx(ctx, r.db, func(tx *sql.Tx) error {
		cur, err := scanItem(tx.QueryRowContext(ctx, `SELECT `+itemCols+` FROM control_template_items i
			WHERE i.hotel_id = $1 AND i.id = $2 FOR UPDATE`, hotelID, id))
		if err != nil {
			return mapErr(err, errItemNotFound)
		}
		next, err := change(*cur)
		if err != nil {
			return err
		}
		if next == nil {
			result = cur
			return nil
		}
		if _, err := tx.ExecContext(ctx, `UPDATE control_template_items
			SET label = $2, unit = $3, normal_min = $4, normal_max = $5, position = $6, active = $7
			WHERE id = $1`, cur.ID, next.Label, nullStr(next.Unit), nullFloat(next.NormalMin), nullFloat(next.NormalMax),
			next.Position, next.Active); err != nil {
			return mapErr(err, errItemNotFound)
		}
		if _, err := tx.ExecContext(ctx, `UPDATE control_templates SET version = version + 1 WHERE id = $1`, cur.TemplateID); err != nil {
			return err
		}
		result = next
		return nil
	})
	return result, wrap(err, "actualizando ítem")
}

// ── Ejecuciones ─────────────────────────────────────────────────────────────

const runSelect = `
SELECT r.id, t.type, r.template_id, t.name, r.template_version, r.operator_id, COALESCE(u.name, ''),
       r.shift, r.performed_at, r.local_date, r.notes, r.created_at,
       (SELECT count(*) FROM control_values v WHERE v.hotel_id = r.hotel_id AND v.run_id = r.id AND v.out_of_range),
       (SELECT count(*) FROM control_values v WHERE v.hotel_id = r.hotel_id AND v.run_id = r.id AND v.state IN ('OFF', 'OUT_OF_SERVICE', 'FAIL'))
FROM control_runs r
JOIN control_templates t ON t.id = r.template_id
LEFT JOIN users u ON u.id = r.operator_id`

func scanRun(s scanner) (*domain.ControlRun, error) {
	var run domain.ControlRun
	var notes sql.NullString
	var localDate time.Time
	if err := s.Scan(&run.ID, &run.Type, &run.TemplateID, &run.TemplateName, &run.TemplateVersion, &run.OperatorID,
		&run.OperatorName, &run.Shift, &run.PerformedAt, &localDate, &notes, &run.CreatedAt,
		&run.OutOfRangeCount, &run.DownCount); err != nil {
		return nil, err
	}
	run.LocalDate = domain.DateOf(localDate)
	run.Notes = strPtr(notes)
	return &run, nil
}

func (r *controlRepository) CreateRun(ctx context.Context, run domain.NewControlRun) (bool, error) {
	created := false
	err := inTx(ctx, r.db, func(tx *sql.Tx) error {
		var id string
		err := tx.QueryRowContext(ctx, `
			INSERT INTO control_runs (id, hotel_id, template_id, template_version, operator_id, shift, performed_at, local_date, notes)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
			ON CONFLICT (id) DO NOTHING
			RETURNING id`,
			run.ID, run.HotelID, run.TemplateID, run.TemplateVersion, run.OperatorID, string(run.Shift),
			run.PerformedAt, string(run.LocalDate), nullStr(run.Notes)).Scan(&id)
		if err == sql.ErrNoRows {
			// Ya existía (reintento). Si es de otro hotel, no se revela nada más.
			var owner string
			if err := tx.QueryRowContext(ctx, `SELECT hotel_id FROM control_runs WHERE id = $1`, run.ID).Scan(&owner); err != nil {
				return err
			}
			if !strings.EqualFold(owner, run.HotelID) {
				return domain.Conflict("ID_TAKEN", "ese id ya está en uso; generá uno nuevo")
			}
			return nil
		}
		if err != nil {
			return mapErr(err, errRunNotFound)
		}
		if err := insertControlValues(ctx, tx, run.HotelID, run.ID, run.Values); err != nil {
			return mapErr(err, errRunNotFound)
		}
		created = true
		return nil
	})
	return created, wrap(err, "guardando control")
}

func insertControlValues(ctx context.Context, tx *sql.Tx, hotelID, runID string, values []domain.NewControlValue) error {
	if len(values) == 0 {
		return nil
	}
	var b setBuilder
	rowsSQL := make([]string, 0, len(values))
	run, hotel := b.arg(runID), b.arg(hotelID)
	for _, v := range values {
		var state any
		if v.State != nil {
			state = string(*v.State)
		}
		rowsSQL = append(rowsSQL, fmt.Sprintf("(%s, %s, %s, %s, %s, %s, %s, %s, %s)", run, hotel, b.arg(v.ItemID), b.arg(state),
			b.arg(nullFloat(v.Number)), b.arg(nullStr(v.Text)), b.arg(nullFloat(v.NormalMin)), b.arg(nullFloat(v.NormalMax)),
			b.arg(v.OutOfRange)))
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO control_values (run_id, hotel_id, item_id, state, number, text, normal_min, normal_max, out_of_range)
		VALUES `+strings.Join(rowsSQL, ", "), b.args...)
	return err
}

func (r *controlRepository) GetRun(ctx context.Context, hotelID, id string) (*domain.ControlRun, error) {
	run, err := scanRun(r.db.QueryRowContext(ctx, runSelect+` WHERE r.hotel_id = $1 AND r.id = $2`, hotelID, id))
	if err != nil {
		return nil, wrap(mapErr(err, errRunNotFound), "buscando control")
	}
	return run, r.loadValues(ctx, hotelID, []*domain.ControlRun{run})
}

func (r *controlRepository) LatestRun(ctx context.Context, hotelID string, t domain.ControlType) (*domain.ControlRun, error) {
	run, err := scanRun(r.db.QueryRowContext(ctx, runSelect+` WHERE r.hotel_id = $1 AND t.type = $2
		ORDER BY r.performed_at DESC, r.id DESC LIMIT 1`, hotelID, string(t)))
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, wrap(err, "buscando último control")
	}
	return run, r.loadValues(ctx, hotelID, []*domain.ControlRun{run})
}

// loadValues carga los valores de varios controles en una sola consulta.
func (r *controlRepository) loadValues(ctx context.Context, hotelID string, runs []*domain.ControlRun) error {
	if len(runs) == 0 {
		return nil
	}
	byID := make(map[string]*domain.ControlRun, len(runs))
	ids := make([]string, 0, len(runs))
	for _, run := range runs {
		run.Values = []domain.ControlValue{}
		byID[run.ID] = run
		ids = append(ids, run.ID)
	}
	rows, err := r.db.QueryContext(ctx, `
		SELECT v.run_id, v.item_id, i.key, i.section, i.label, i.kind, v.state, v.number, v.text, i.unit,
		       v.normal_min, v.normal_max, v.out_of_range
		FROM control_values v
		JOIN control_template_items i ON i.id = v.item_id
		WHERE v.hotel_id = $2 AND v.run_id = ANY($1::uuid[])
		ORDER BY v.run_id, i.position, i.id
		LIMIT $3`, pq.Array(ids), hotelID, 500*len(ids))
	if err != nil {
		return wrap(err, "leyendo valores")
	}
	defer rows.Close()
	for rows.Next() {
		var v domain.ControlValue
		var runID string
		var state, text, unit sql.NullString
		var num, mn, mx sql.NullFloat64
		if err := rows.Scan(&runID, &v.ItemID, &v.Key, &v.Section, &v.Label, &v.Kind, &state, &num, &text, &unit,
			&mn, &mx, &v.OutOfRange); err != nil {
			return wrap(err, "leyendo valores")
		}
		run := byID[runID]
		if run == nil {
			continue
		}
		if state.Valid {
			st := domain.ItemState(state.String)
			v.State = &st
		}
		v.Number, v.Text, v.Unit, v.NormalMin, v.NormalMax = floatPtr(num), strPtr(text), strPtr(unit), floatPtr(mn), floatPtr(mx)
		run.Values = append(run.Values, v)
	}
	return wrap(rows.Err(), "leyendo valores")
}

func (r *controlRepository) ListRuns(ctx context.Context, hotelID string, f domain.ControlRunFilter, q domain.PageQuery) (domain.Page[domain.ControlRun], error) {
	limit := q.LimitOr(50, 200)
	var b setBuilder
	where := []string{"r.hotel_id = " + b.arg(hotelID)}
	if f.Type != "" {
		where = append(where, "t.type = "+b.arg(string(f.Type)))
	}
	if f.From != nil {
		where = append(where, "r.local_date >= "+b.arg(string(*f.From)))
	}
	if f.To != nil {
		where = append(where, "r.local_date <= "+b.arg(string(*f.To)))
	}
	cur, err := domain.DecodeCursor(q.Cursor)
	if err != nil {
		return domain.Page[domain.ControlRun]{}, err
	}
	if cur != nil {
		t, err := cur.Time()
		if err != nil {
			return domain.Page[domain.ControlRun]{}, err
		}
		if _, err := uuid.Parse(cur.ID); err != nil {
			return domain.Page[domain.ControlRun]{}, domain.FieldError("before", "cursor inválido")
		}
		where = append(where, "(r.performed_at, r.id) < ("+b.arg(t)+", "+b.arg(cur.ID)+"::uuid)")
	}
	rows, err := r.db.QueryContext(ctx, runSelect+` WHERE `+strings.Join(where, " AND ")+
		` ORDER BY r.performed_at DESC, r.id DESC LIMIT `+b.arg(limit+1), b.args...)
	if err != nil {
		return domain.Page[domain.ControlRun]{}, wrap(err, "listando controles")
	}
	defer rows.Close()
	page := domain.Page[domain.ControlRun]{Items: []domain.ControlRun{}}
	for rows.Next() {
		run, err := scanRun(rows)
		if err != nil {
			return page, wrap(err, "leyendo controles")
		}
		page.Items = append(page.Items, *run)
	}
	if err := rows.Err(); err != nil {
		return page, wrap(err, "leyendo controles")
	}
	if len(page.Items) > limit {
		page.Items = page.Items[:limit]
		last := page.Items[limit-1]
		page.NextCursor = domain.TimeCursor(last.PerformedAt, last.ID)
	}
	if f.WithValues {
		runs := make([]*domain.ControlRun, len(page.Items))
		for i := range page.Items {
			runs[i] = &page.Items[i]
		}
		if err := r.loadValues(ctx, hotelID, runs); err != nil {
			return page, err
		}
	}
	return page, nil
}

// ── Equipos ─────────────────────────────────────────────────────────────────

type equipmentRepository struct {
	db *sql.DB
}

func NewEquipmentRepository(db *sql.DB) ports.EquipmentRepository {
	return &equipmentRepository{db: db}
}

const errEquipmentNotFound = "equipo no encontrado"

const equipmentSelect = `SELECT e.id, e.system, e.code, e.name, e.sector_id, s.name, e.active, e.created_at
FROM equipment e LEFT JOIN sectors s ON s.id = e.sector_id`

func scanEquipment(sc scanner) (*domain.Equipment, error) {
	var e domain.Equipment
	var code, sectorID, sector sql.NullString
	if err := sc.Scan(&e.ID, &e.System, &code, &e.Name, &sectorID, &sector, &e.Active, &e.CreatedAt); err != nil {
		return nil, err
	}
	e.Code, e.SectorID, e.Sector = strPtr(code), strPtr(sectorID), strPtr(sector)
	return &e, nil
}

func (r *equipmentRepository) List(ctx context.Context, hotelID string, includeInactive bool) ([]domain.Equipment, error) {
	rows, err := r.db.QueryContext(ctx, equipmentSelect+` WHERE e.hotel_id = $1 AND (e.active OR $2)
		ORDER BY e.system, lower(e.name), e.id LIMIT 1000`, hotelID, includeInactive)
	if err != nil {
		return nil, wrap(err, "listando equipos")
	}
	defer rows.Close()
	out := []domain.Equipment{}
	for rows.Next() {
		e, err := scanEquipment(rows)
		if err != nil {
			return nil, wrap(err, "leyendo equipos")
		}
		out = append(out, *e)
	}
	return out, wrap(rows.Err(), "leyendo equipos")
}

func (r *equipmentRepository) Get(ctx context.Context, hotelID, id string) (*domain.Equipment, error) {
	e, err := scanEquipment(r.db.QueryRowContext(ctx, equipmentSelect+` WHERE e.hotel_id = $1 AND e.id = $2`, hotelID, id))
	return e, wrap(mapErr(err, errEquipmentNotFound), "buscando equipo")
}

func (r *equipmentRepository) Create(ctx context.Context, hotelID string, req domain.EquipmentRequest) (*domain.Equipment, error) {
	var id string
	err := r.db.QueryRowContext(ctx, `INSERT INTO equipment (hotel_id, system, code, name, sector_id)
		VALUES ($1, $2, $3, $4, $5) RETURNING id`,
		hotelID, *req.System, nullStr(req.Code.Value), *req.Name, nullStr(req.SectorID.Value)).Scan(&id)
	if err != nil {
		return nil, wrap(mapErr(err, errEquipmentNotFound), "creando equipo")
	}
	return r.Get(ctx, hotelID, id)
}

func (r *equipmentRepository) Update(ctx context.Context, hotelID, id string, req domain.EquipmentRequest) (*domain.Equipment, error) {
	var b setBuilder
	if req.System != nil {
		b.add("system", *req.System)
	}
	if req.Code.Set {
		b.add("code", nullStr(req.Code.Value))
	}
	if req.Name != nil {
		b.add("name", *req.Name)
	}
	if req.SectorID.Set {
		b.add("sector_id", nullStr(req.SectorID.Value))
	}
	if req.Active != nil {
		b.add("active", *req.Active)
	}
	if len(b.sets) == 0 {
		return r.Get(ctx, hotelID, id)
	}
	where := "hotel_id = " + b.arg(hotelID) + " AND id = " + b.arg(id)
	var got string
	err := r.db.QueryRowContext(ctx, `UPDATE equipment SET `+strings.Join(b.sets, ", ")+` WHERE `+where+` RETURNING id`, b.args...).Scan(&got)
	if err != nil {
		return nil, wrap(mapErr(err, errEquipmentNotFound), "actualizando equipo")
	}
	return r.Get(ctx, hotelID, id)
}
