package domain

import (
	"testing"
	"time"
)

func TestDecideKenfixBlock(t *testing.T) {
	high := PriorityHigh
	d20 := Date("2026-12-20")
	row := func(id string, st KenfixStatus, p *Priority, bd *Date, details string) KenfixReviewRow {
		return KenfixReviewRow{ID: id, RoomID: "r", Room: 1006, KenfixReviewFields: KenfixReviewFields{
			Date: "2026-12-16", Status: st, BlockPriority: p, BlockDate: bd, Details: details}}
	}

	// abre uno nuevo
	ch, _ := DecideKenfixBlock(row("a", KenfixBlockPending, &high, &d20, "Pintura"), nil, nil, false)
	if ch.Action != BlockActionCreate || ch.Block.Priority != PriorityHigh || *ch.Block.BlockDate != d20 || ch.Block.Immediate ||
		ch.Block.DetectedOn != "2026-12-16" || *ch.Block.OriginReviewID != "a" {
		t.Fatalf("crear: %+v", ch)
	}
	open := &KenfixBlock{ID: "blk", Status: BlockOpen, Priority: PriorityHigh, Details: "Pintura", DetectedOn: "2026-12-16",
		BlockDate: &d20, OriginReviewID: ptrStr("a")}

	// OK sin confirmar: el bloqueo sigue abierto
	if ch, _ := DecideKenfixBlock(row("b", KenfixOK, nil, nil, ""), nil, open, false); ch.Action != BlockActionNone {
		t.Fatalf("OK sin confirmar: %+v", ch)
	}
	// OK confirmando: hecho
	if ch, _ := DecideKenfixBlock(row("b", KenfixOK, nil, nil, ""), nil, open, true); ch.Action != BlockActionDone || ch.BlockID != "blk" {
		t.Fatalf("OK confirmado: %+v", ch)
	}
	// otra revisión con bloqueo inmediato: actualiza el abierto y suma el detalle
	ch, _ = DecideKenfixBlock(row("c", KenfixBlockImmediate, nil, nil, "Pérdida en el baño"), nil, open, false)
	if ch.Action != BlockActionUpdate || !ch.Block.Immediate || ch.Block.Priority != PriorityMedium ||
		ch.Block.Details != "Pintura\nPérdida en el baño" || *ch.Block.BlockDate != d20 {
		t.Fatalf("actualizar: %+v", ch)
	}
	// se edita la revisión de origen a OK: se anula
	prev := &KenfixReview{ID: "a", Status: KenfixBlockPending, Date: "2026-12-16", Details: "Pintura", BlockDate: &d20}
	if ch, _ := DecideKenfixBlock(row("a", KenfixOK, nil, nil, "Pintura"), prev, open, false); ch.Action != BlockActionCancel {
		t.Fatalf("editada a OK: %+v", ch)
	}
	// se edita el detalle de la de origen sin tocar la fecha: la fecha (cambiada en Bloqueos) se conserva
	d25 := Date("2026-12-25")
	moved := *open
	moved.BlockDate = &d25
	ch, _ = DecideKenfixBlock(row("a", KenfixBlockPending, &high, &d20, "Pintura y zócalos"), prev, &moved, false)
	if ch.Action != BlockActionUpdate || *ch.Block.BlockDate != d25 || ch.Block.Details != "Pintura y zócalos" {
		t.Fatalf("editar origen: %+v", ch)
	}
}

func TestKenfixBlockOps(t *testing.T) {
	now := time.Now()
	b := KenfixBlock{ID: "x", Status: BlockOpen}
	done, err := ApplyKenfixBlockOp(b, BlockOpDone, "u", now)
	if err != nil || done.Status != BlockDone || done.ClosedAt == nil {
		t.Fatalf("hecho: %+v %v", done, err)
	}
	if _, err := ApplyKenfixBlockOp(done, BlockOpCancel, "u", now); !IsKind(err, KindConflict) {
		t.Fatal("anular uno cerrado")
	}
	re, err := ApplyKenfixBlockOp(done, BlockOpReopen, "u", now)
	if err != nil || re.Status != BlockOpen || re.ClosedAt != nil {
		t.Fatalf("reabrir: %+v %v", re, err)
	}
	if _, err := ApplyKenfixBlockPatch("2026-12-16", done, KenfixBlockPatch{}); !IsKind(err, KindConflict) {
		t.Fatal("editar uno cerrado")
	}
	p, err := ApplyKenfixBlockPatch("2026-12-16", re, KenfixBlockPatch{BlockDate: Set("2026-12-20"), ReturnDate: Set("2026-12-22")})
	if err != nil || *p.BlockDate != "2026-12-20" || *p.ReturnDate != "2026-12-22" {
		t.Fatalf("fechas: %+v %v", p, err)
	}
	p, err = ApplyKenfixBlockPatch("2026-12-16", p, KenfixBlockPatch{BlockDate: Optional[string]{Set: true}, ReturnDate: Optional[string]{Set: true}})
	if err != nil || p.BlockDate != nil || p.ReturnDate != nil {
		t.Fatalf("sin fecha: %+v %v", p, err)
	}
	if _, err := ApplyKenfixBlockPatch("2026-12-16", re, KenfixBlockPatch{BlockDate: Set("2026-02-31")}); err == nil {
		t.Fatal("fecha imposible")
	}
	if _, err := ApplyKenfixBlockPatch("2026-12-16", re, KenfixBlockPatch{BlockDate: Set("2026-12-20"), ReturnDate: Set("2026-12-19")}); err == nil {
		t.Fatal("devolución antes del bloqueo")
	}
}

func ptrStr(s string) *string { return &s }
