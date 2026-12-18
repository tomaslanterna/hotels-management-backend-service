package domain

import "testing"

func f(v float64) *float64 { return &v }

func TestConsumptionCompute(t *testing.T) {
	c := ConsumptionReading{Date: "2026-06-01", OccupiedRooms: 40, Readings: []MeterReading{
		{Kind: MeterGas, Value: 1000.5, Next: &MeterNeighbor{Date: "2026-06-02", Value: 1080.5}},
		{Kind: MeterWater, Value: 500, Next: &MeterNeighbor{Date: "2026-06-04", Value: 530}},
		{Kind: MeterElectricity, Value: 10, Next: &MeterNeighbor{Date: "2026-06-02", Value: 2, Replaced: true}},
	}}
	c.Compute(2)
	gas, water, elec := c.Readings[0], c.Readings[1], c.Readings[2]
	if *gas.Consumption != 80 || *gas.PeriodDays != 1 || *gas.PerRoom != 2 {
		t.Fatalf("gas: %v %v %v", *gas.Consumption, *gas.PeriodDays, *gas.PerRoom)
	}
	if *water.Consumption != 30 || *water.PeriodDays != 3 || *water.PerRoom != 0.75 {
		t.Fatalf("agua: %v %v %v", *water.Consumption, *water.PeriodDays, *water.PerRoom)
	}
	// el gas se reparte por cocina y día: 80 m³ / 2 cocinas / 1 día
	if gas.PerKitchenDay == nil || *gas.PerKitchenDay != 40 {
		t.Fatalf("gas por cocina: %v", gas.PerKitchenDay)
	}
	if water.PerKitchenDay != nil {
		t.Fatal("el agua no se reparte por cocina")
	}
	if elec.Consumption != nil || elec.PerRoom != nil || elec.PerKitchenDay != nil {
		t.Fatal("con cambio de medidor no hay consumo")
	}
	if *c.GasReading != 1000.5 || *c.WaterReading != 500 {
		t.Fatal("campos de compatibilidad")
	}

	// ocupación 0: hay consumo pero no por habitación
	c.OccupiedRooms = 0
	c.Compute(2)
	if *c.Readings[0].Consumption != 80 || c.Readings[0].PerRoom != nil || *c.Readings[0].PerKitchenDay != 40 {
		t.Fatalf("ocupación 0: %+v", c.Readings[0])
	}
	// sin lectura siguiente
	last := ConsumptionReading{Date: "2026-06-05", OccupiedRooms: 10, Readings: []MeterReading{{Kind: MeterGas, Value: 1}}}
	last.Compute(2)
	if last.Readings[0].Consumption != nil || last.Readings[0].PeriodDays != nil || last.Readings[0].PerKitchenDay != nil {
		t.Fatal("la última lectura no tiene consumo")
	}
	// redondeo: 0.1 + 0.2
	r := ConsumptionReading{Date: "2026-06-01", OccupiedRooms: 3, Readings: []MeterReading{{Value: 0.1, Next: &MeterNeighbor{Date: "2026-06-02", Value: 0.3}}}}
	r.Compute(1)
	if *r.Readings[0].Consumption != 0.2 || *r.Readings[0].PerRoom != 0.067 {
		t.Fatalf("redondeo: %v %v", *r.Readings[0].Consumption, *r.Readings[0].PerRoom)
	}
}

// El gas por cocina divide por los días del período (lecturas salteadas).
func TestConsumptionPerKitchenDay(t *testing.T) {
	c := ConsumptionReading{Date: "2026-06-01", OccupiedRooms: 40, Readings: []MeterReading{
		{Kind: MeterGas, Value: 100, Next: &MeterNeighbor{Date: "2026-06-04", Value: 130}},
	}}
	c.Compute(2)
	if g := c.Readings[0]; *g.Consumption != 30 || *g.PeriodDays != 3 || *g.PerKitchenDay != 5 {
		t.Fatalf("3 días, 2 cocinas: %v %v %v", *g.Consumption, *g.PeriodDays, *g.PerKitchenDay)
	}
	c.Compute(3)
	if g := c.Readings[0]; *g.PerKitchenDay != 3.333 {
		t.Fatalf("redondeo: %v", *g.PerKitchenDay)
	}
	c.Compute(0)
	if c.Readings[0].PerKitchenDay != nil {
		t.Fatal("sin cocinas no hay gas por cocina")
	}
}

func TestCheckMonotonic(t *testing.T) {
	meters := []Meter{{ID: "g", Name: "Gas", Active: true}}
	prev := map[string]MeterNeighbor{"g": {Date: "2026-06-01", Value: 100}}
	next := map[string]MeterNeighbor{"g": {Date: "2026-06-03", Value: 120}}
	cases := []struct {
		v      NewMeterValue
		next   map[string]MeterNeighbor
		wantOK bool
	}{
		{NewMeterValue{MeterID: "g", Value: 110}, next, true},
		{NewMeterValue{MeterID: "g", Value: 100}, next, true}, // sin consumo es válido
		{NewMeterValue{MeterID: "g", Value: 99}, next, false},
		{NewMeterValue{MeterID: "g", Value: 5, Replaced: true}, next, true},
		{NewMeterValue{MeterID: "g", Value: 121}, next, false},
		{NewMeterValue{MeterID: "g", Value: 121}, map[string]MeterNeighbor{"g": {Date: "2026-06-03", Value: 3, Replaced: true}}, true},
	}
	for i, c := range cases {
		err := CheckMonotonic(meters, []NewMeterValue{c.v}, prev, c.next)
		if (err == nil) != c.wantOK {
			t.Fatalf("caso %d: err=%v", i, err)
		}
		if err != nil {
			if e, _ := AsError(err); e.Code != "READING_DECREASED" {
				t.Fatalf("caso %d: código %s", i, e.Code)
			}
		}
	}
}

func TestBuildMeterValues(t *testing.T) {
	meters := []Meter{{ID: "g", Kind: MeterGas, Name: "Gas", Active: true}, {ID: "w", Kind: MeterWater, Name: "Agua", Active: true}, {ID: "x", Name: "Viejo"}}
	if _, err := BuildMeterValues(meters, CreateConsumptionReadingRequest{GasReading: f(1)}); err == nil {
		t.Fatal("falta el agua")
	}
	got, err := BuildMeterValues(meters, CreateConsumptionReadingRequest{GasReading: f(1.005), WaterReading: f(2)})
	if err != nil || len(got) != 2 || got[0].MeterID != "g" || got[1].Value != 2 {
		t.Fatalf("legacy: %v %v", got, err)
	}
	if _, err := BuildMeterValues(meters, CreateConsumptionReadingRequest{Readings: []MeterReadingInput{{MeterID: "x", Value: f(1)}}}); err == nil {
		t.Fatal("medidor inactivo")
	}
	if _, err := BuildMeterValues(meters, CreateConsumptionReadingRequest{GasReading: f(-1), WaterReading: f(2)}); err == nil {
		t.Fatal("negativo")
	}
	if _, err := BuildMeterValues(meters, CreateConsumptionReadingRequest{GasReading: f(1), Readings: []MeterReadingInput{{MeterID: "g", Value: f(1)}}, WaterReading: f(1)}); err == nil {
		t.Fatal("repetido")
	}
}
