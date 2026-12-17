package domain

import (
	"strings"
	"time"
)

// KenfixReviewRow es una revisión lista para guardar (crear o editar).
type KenfixReviewRow struct {
	ID      string
	HotelID string
	RoomID  string
	Room    int
	KenfixReviewFields
	ActorID string
	At      time.Time
}

// Acciones sobre el bloqueo de la habitación al guardar una revisión.
const (
	BlockActionNone   = ""
	BlockActionCreate = "CREATE"
	BlockActionUpdate = "UPDATE"
	BlockActionDone   = "DONE"
	BlockActionCancel = "CANCEL"
)

// KenfixBlockChange es lo que hay que hacer con el bloqueo. Para CREATE y
// UPDATE, Block trae los valores nuevos (prioridad, inmediato, detalle,
// fecha detectada, fecha de bloqueo y revisión de origen).
type KenfixBlockChange struct {
	Action  string
	BlockID string
	Block   KenfixBlock
}

// DecideKenfixBlock decide qué pasa con el bloqueo de la habitación al guardar
// la revisión rev. prev es la revisión antes de editarla (nil al crear) y
// open el bloqueo abierto de la habitación (nil si no hay).
//
//   - Una revisión con bloqueo abre uno nuevo o actualiza el abierto (un solo
//     bloqueo abierto por habitación): prioridad, inmediato, fecha y detalle.
//   - Una revisión OK con closeOpen cierra como hecho el bloqueo abierto. Sin
//     closeOpen el bloqueo sigue abierto: no desaparece porque se cargue otra
//     revisión.
//   - Si se edita la revisión que abrió el bloqueo y deja de pedir bloqueo, el
//     bloqueo se anula (la revisión se corrigió).
func DecideKenfixBlock(rev KenfixReviewRow, prev *KenfixReview, open *KenfixBlock, closeOpen bool) (KenfixBlockChange, error) {
	isOrigin := open != nil && prev != nil && open.OriginReviewID != nil && *open.OriginReviewID == rev.ID
	if !rev.Status.OpensBlock() {
		switch {
		case open != nil && closeOpen && rev.Status == KenfixOK:
			return KenfixBlockChange{Action: BlockActionDone, BlockID: open.ID}, nil
		case isOrigin && prev.Status.OpensBlock():
			return KenfixBlockChange{Action: BlockActionCancel, BlockID: open.ID}, nil
		}
		return KenfixBlockChange{}, nil
	}
	priority := PriorityMedium
	if rev.BlockPriority != nil {
		priority = *rev.BlockPriority
	}
	origin := rev.ID
	if open == nil {
		return KenfixBlockChange{Action: BlockActionCreate, Block: KenfixBlock{
			RoomID: rev.RoomID, Room: rev.Room, Immediate: rev.Status == KenfixBlockImmediate, Priority: priority,
			Details: rev.Details, DetectedOn: rev.Date, BlockDate: rev.BlockDate, Status: BlockOpen, OriginReviewID: &origin,
		}}, nil
	}
	b := *open
	b.Priority = priority
	b.OriginReviewID = &origin
	if isOrigin {
		// se editó la revisión que abrió el bloqueo: manda lo nuevo
		b.Immediate = rev.Status == KenfixBlockImmediate
		// la fecha se pudo cambiar desde Bloqueos: solo se pisa si cambió en la revisión
		if !sameDate(rev.BlockDate, prev.BlockDate) {
			b.BlockDate = rev.BlockDate
		}
		if b.Details == "" || b.Details == prev.Details {
			b.Details = rev.Details
		}
		if b.DetectedOn == prev.Date {
			b.DetectedOn = rev.Date
		}
	} else {
		// otra revisión sobre una habitación con el bloqueo abierto
		b.Immediate = b.Immediate || rev.Status == KenfixBlockImmediate
		if rev.BlockDate != nil {
			b.BlockDate = rev.BlockDate
		}
		b.Details = appendDetails(b.Details, rev.Details)
	}
	return KenfixBlockChange{Action: BlockActionUpdate, BlockID: open.ID, Block: b}, nil
}

func sameDate(a, b *Date) bool {
	return (a == nil && b == nil) || (a != nil && b != nil && *a == *b)
}

func appendDetails(cur, add string) string {
	add = strings.TrimSpace(add)
	switch {
	case add == "" || strings.Contains(cur, add):
		return cur
	case strings.TrimSpace(cur) == "":
		return add
	}
	out := cur + "\n" + add
	if len(out) > 4000 {
		return cur
	}
	return out
}

// Acciones de la lista de Bloqueos.
const (
	BlockOpDone   = "DONE"
	BlockOpCancel = "CANCEL"
	BlockOpReopen = "REOPEN"
)

// ApplyKenfixBlockOp marca un bloqueo como hecho, lo anula o lo reabre.
func ApplyKenfixBlockOp(b KenfixBlock, op, actorID string, at time.Time) (KenfixBlock, error) {
	switch op {
	case BlockOpDone, BlockOpCancel:
		if b.Status != BlockOpen {
			return b, Conflict("NOT_OPEN", "el bloqueo ya estaba cerrado")
		}
		b.Status = BlockDone
		if op == BlockOpCancel {
			b.Status = BlockCancelled
		}
		b.ClosedAt, b.ClosedByID = &at, &actorID
	case BlockOpReopen:
		if b.Status == BlockOpen {
			return b, Conflict("NOT_CLOSED", "el bloqueo ya está abierto")
		}
		b.Status, b.ClosedAt, b.ClosedByID, b.ClosedByName = BlockOpen, nil, nil, nil
	default:
		return b, Validation("acción inválida")
	}
	return b, nil
}

// ApplyKenfixBlockPatch edita prioridad, detalle y fechas de un bloqueo abierto.
func ApplyKenfixBlockPatch(today Date, b KenfixBlock, p KenfixBlockPatch) (KenfixBlock, error) {
	if b.Status != BlockOpen {
		return b, Conflict("NOT_OPEN", "el bloqueo está cerrado; reabrilo para editarlo")
	}
	if p.Priority != nil {
		v, ok := ParsePriority(*p.Priority)
		if !ok {
			return b, FieldError("priority", "prioridad inválida (ALTA, MEDIA o BAJA)")
		}
		b.Priority = v
	}
	if p.Details != nil {
		d := strings.TrimSpace(*p.Details)
		if len(d) > 4000 {
			return b, FieldError("details", "el detalle puede tener hasta 4000 caracteres")
		}
		b.Details = d
	}
	for _, f := range []struct {
		name string
		v    Optional[string]
		dst  **Date
	}{{"blockDate", p.BlockDate, &b.BlockDate}, {"returnDate", p.ReturnDate, &b.ReturnDate}} {
		if !f.v.Set {
			continue
		}
		if f.v.Value == nil || strings.TrimSpace(*f.v.Value) == "" {
			*f.dst = nil
			continue
		}
		d, err := ParseKenfixBlockDate(today, f.name, *f.v.Value)
		if err != nil {
			return b, err
		}
		*f.dst = &d
	}
	if b.BlockDate != nil && b.ReturnDate != nil && *b.ReturnDate < *b.BlockDate {
		return b, FieldError("returnDate", "la devolución no puede ser antes del bloqueo")
	}
	return b, nil
}
