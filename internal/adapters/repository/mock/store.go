// Package mock implementa los repositorios en memoria para los tests.
// Todos comparten un Store protegido por un mutex (thread-safe).
package mock

import (
	"sync"
	"time"

	"hotels-management-backend-service/internal/core/domain"
)

// IDs fijos de los datos de prueba: dos hoteles con usuarios de cada rol.
const (
	HotelA = "aaaaaaaa-0000-4000-8000-000000000001"
	HotelB = "bbbbbbbb-0000-4000-8000-000000000002"

	UserSuperAdmin = "usr-super"
	UserAdminA     = "usr-admin-a"
	UserTechA      = "usr-tech-a"
	UserAppA       = "usr-app-a"
	UserMustChange = "usr-newpwd-a"
	UserInactiveA  = "usr-inactive-a"
	UserAdminB     = "usr-admin-b"
	UserTechB      = "usr-tech-b"
	UserAppB       = "usr-app-b"
)

type userRow struct {
	domain.User
	hash string
}

type catalogRow struct {
	domain.CatalogItem
	hotelID string
}

// Store es la "base" en memoria.
type Store struct {
	mu       sync.Mutex
	now      func() time.Time
	seq      int
	hotels   map[string]*domain.Hotel
	users    map[string]*userRow
	catalogs map[domain.CatalogKind][]*catalogRow
	orders   map[string]*orderRow
	events   []eventRow
	counters map[string]int
	attach   []domain.StoredAttachment
	subs     map[string]domain.PushSubscription
	inbox    []inboxRow
	ctl      controlData
	cons     consumptionData
	logbook  map[string]*logbookRow
	kf       kenfixData
}

var defaultSectors = []string{
	"Habitación", "Cocina", "Restaurant", "Bar", "Recepción", "Sala de eventos",
	"Piscina", "Gimnasio", "Sala de calderas", "Sala de bombas", "Generador",
	"Azotea", "Taller", "Otro",
}

var defaultFailureTypes = []string{
	"Baño y Fontanería", "Aire Acondicionado y Clima", "Iluminación y Electricidad",
	"Cama y Mobiliario", "Cerraduras y Accesos", "TV y Entretenimiento", "General / Estructural",
}

// NewStore crea el store con los datos de prueba. passwordHash es el hash que
// tienen todos los usuarios (los tests lo generan con bcrypt).
func NewStore(passwordHash string) *Store {
	s := &Store{
		now:      time.Now,
		hotels:   map[string]*domain.Hotel{},
		users:    map[string]*userRow{},
		catalogs: map[domain.CatalogKind][]*catalogRow{},
		orders:   map[string]*orderRow{},
		counters: map[string]int{},
		subs:     map[string]domain.PushSubscription{},
		logbook:  map[string]*logbookRow{},
	}
	created := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	city := "Montevideo"
	s.hotels[HotelA] = &domain.Hotel{ID: HotelA, Name: "Hotel A", Slug: "hotel-a", City: &city, TotalRooms: 92, Kitchens: 2, Timezone: "America/Montevideo", Active: true, CreatedAt: created}
	s.hotels[HotelB] = &domain.Hotel{ID: HotelB, Name: "Hotel B", Slug: "hotel-b", TotalRooms: 40, Kitchens: 1, Timezone: "America/Montevideo", Active: true, CreatedAt: created}
	for _, h := range []string{HotelA, HotelB} {
		s.provision(h)
	}

	add := func(id, hotel, name, username string, role domain.Role, active, mustChange bool) {
		var hp *string
		if hotel != "" {
			h := hotel
			hp = &h
		}
		title, cargo := domain.DefaultRoleTexts(role)
		s.users[id] = &userRow{hash: passwordHash, User: domain.User{
			ID: id, HotelID: hp, Name: name, Username: username, Role: role, RoleTitle: title, Cargo: cargo,
			AvatarURL: domain.DefaultAvatar(username), Area: "Mantenimiento", Active: active,
			MustChangePassword: mustChange, CreatedAt: created,
		}}
	}
	add(UserSuperAdmin, "", "Soporte SIGEMA", "superadmin", domain.RoleSuperAdmin, true, false)
	add(UserAdminA, HotelA, "Juan Pérez", "admin", domain.RoleAdmin, true, false)
	add(UserTechA, HotelA, "Carlos Gómez", "tecnico", domain.RoleTechnician, true, false)
	add(UserAppA, HotelA, "Ana López", "colaborador", domain.RoleApplicant, true, false)
	add(UserMustChange, HotelA, "Nuevo Usuario", "nuevo", domain.RoleTechnician, true, true)
	add(UserInactiveA, HotelA, "Ex Empleado", "ex", domain.RoleTechnician, false, false)
	add(UserAdminB, HotelB, "Lucía Martínez", "admin.b", domain.RoleAdmin, true, false)
	add(UserTechB, HotelB, "Diego Silva", "tecnico.b", domain.RoleTechnician, true, false)
	add(UserAppB, HotelB, "Pedro Ruiz", "colaborador.b", domain.RoleApplicant, true, false)
	for _, seed := range seeders {
		seed(s)
	}
	return s
}

// SetNow cambia el reloj del store (para tests que dependen de la fecha).
func (s *Store) SetNow(now func() time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.now = now
}

func (s *Store) nextID(prefix string) string {
	s.seq++
	return prefix + "-" + time.Now().Format("150405") + "-" + itoa(s.seq)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}

// provision carga los catálogos por defecto de un hotel (como sigema_provision_hotel).
func (s *Store) provision(hotelID string) {
	for i, n := range defaultSectors {
		s.catalogs[domain.CatalogSector] = append(s.catalogs[domain.CatalogSector],
			&catalogRow{hotelID: hotelID, CatalogItem: domain.CatalogItem{ID: hotelID[:8] + "-sec-" + itoa(i+1), Name: n, Position: i + 1, Active: true}})
	}
	for i, n := range defaultFailureTypes {
		s.catalogs[domain.CatalogFailureType] = append(s.catalogs[domain.CatalogFailureType],
			&catalogRow{hotelID: hotelID, CatalogItem: domain.CatalogItem{ID: hotelID[:8] + "-ft-" + itoa(i+1), Name: n, Position: i + 1, Active: true}})
	}
	for _, fn := range provisioners {
		fn(s, hotelID)
	}
}

// seeders cargan datos de ejemplo de cada módulo (órdenes, controles, ...).
var seeders []func(s *Store)

// provisioners agregan datos por defecto de otros módulos (equipos, plantillas, medidores).
var provisioners []func(s *Store, hotelID string)

func ptr[T any](v T) *T { return &v }
