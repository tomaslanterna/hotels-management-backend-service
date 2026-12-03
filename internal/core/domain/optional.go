package domain

import "encoding/json"

// Optional distingue en un PATCH entre "no vino" (Set=false), "vino null"
// (Set=true, Value=nil) y "vino un valor".
type Optional[T any] struct {
	Set   bool
	Value *T
}

func (o *Optional[T]) UnmarshalJSON(b []byte) error {
	o.Set = true
	if string(b) == "null" {
		o.Value = nil
		return nil
	}
	var v T
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	o.Value = &v
	return nil
}

func (o Optional[T]) MarshalJSON() ([]byte, error) { return json.Marshal(o.Value) }

// Set devuelve un Optional con valor (para tests y llamadas internas).
func Set[T any](v T) Optional[T] { return Optional[T]{Set: true, Value: &v} }
