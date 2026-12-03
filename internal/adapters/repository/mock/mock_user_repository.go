package mock

import (
	"context"
	"sort"
	"strings"

	"hotels-management-backend-service/internal/core/domain"
	"hotels-management-backend-service/internal/core/ports"
)

type userRepository struct{ s *Store }

func NewUserRepository(s *Store) ports.UserRepository { return &userRepository{s: s} }

var errUserNotFound = domain.NotFound("usuario no encontrado")

func (r *userRepository) FindForLogin(_ context.Context, username string) (*domain.UserCredentials, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	for _, u := range r.s.users {
		if strings.EqualFold(u.Username, strings.TrimSpace(username)) {
			return &domain.UserCredentials{User: u.User, PasswordHash: u.hash}, nil
		}
	}
	return nil, errUserNotFound
}

func (r *userRepository) GetByID(_ context.Context, id string) (*domain.UserCredentials, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	if u, ok := r.s.users[id]; ok {
		return &domain.UserCredentials{User: u.User, PasswordHash: u.hash}, nil
	}
	return nil, errUserNotFound
}

func (r *userRepository) GetInHotel(_ context.Context, hotelID, id string) (*domain.User, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	if u, ok := r.s.users[id]; ok && u.InHotel(hotelID) {
		cp := u.User
		return &cp, nil
	}
	return nil, errUserNotFound
}

func (r *userRepository) ListInHotel(_ context.Context, hotelID string, roles []domain.Role, activeOnly bool, q domain.PageQuery) (domain.Page[domain.User], error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	cur, err := domain.DecodeCursor(q.Cursor)
	if err != nil {
		return domain.Page[domain.User]{}, err
	}
	var all []domain.User
	for _, u := range r.s.users {
		if !u.InHotel(hotelID) || (activeOnly && !u.Active) {
			continue
		}
		if len(roles) > 0 && !containsRole(roles, u.Role) {
			continue
		}
		if cur != nil && (u.Name < cur.Key || (u.Name == cur.Key && u.ID <= cur.ID)) {
			continue
		}
		all = append(all, u.User)
	}
	sort.Slice(all, func(i, j int) bool {
		if all[i].Name != all[j].Name {
			return all[i].Name < all[j].Name
		}
		return all[i].ID < all[j].ID
	})
	limit := q.LimitOr(200, 500)
	page := domain.Page[domain.User]{Items: []domain.User{}}
	if len(all) > limit {
		last := all[limit-1]
		page.NextCursor = domain.Cursor{Key: last.Name, ID: last.ID}.Encode()
		all = all[:limit]
	}
	page.Items = append(page.Items, all...)
	return page, nil
}

func containsRole(roles []domain.Role, r domain.Role) bool {
	for _, x := range roles {
		if x == r {
			return true
		}
	}
	return false
}

func (r *userRepository) FindByNameInHotel(_ context.Context, hotelID, name string) ([]domain.User, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	return r.s.usersByName(hotelID, name), nil
}

func (s *Store) usersByName(hotelID, name string) []domain.User {
	var out []domain.User
	for _, u := range s.users {
		if u.InHotel(hotelID) && u.Active && strings.EqualFold(u.Name, strings.TrimSpace(name)) {
			out = append(out, u.User)
		}
	}
	return out
}

func (r *userRepository) Create(_ context.Context, n domain.NewUser) (*domain.User, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	for _, u := range r.s.users {
		if strings.EqualFold(u.Username, n.Username) {
			return nil, domain.Conflict("DUPLICATE", "ya existe un usuario con ese nombre de usuario")
		}
	}
	hotel := n.HotelID
	row := &userRow{hash: n.PasswordHash, User: domain.User{
		ID: n.ID, HotelID: &hotel, Name: n.Name, Username: n.Username, Role: n.Role, RoleTitle: n.RoleTitle,
		Cargo: n.Cargo, AvatarURL: n.AvatarURL, Area: n.Area, Active: true, MustChangePassword: n.MustChangePassword,
		CreatedAt: r.s.now(),
	}}
	r.s.users[n.ID] = row
	cp := row.User
	return &cp, nil
}

func (r *userRepository) Update(_ context.Context, hotelID, id string, p domain.UserPatch) (*domain.User, error) {
	return r.update(&hotelID, id, p)
}

func (r *userRepository) UpdateSelf(_ context.Context, id string, p domain.UserPatch) (*domain.User, error) {
	return r.update(nil, id, p)
}

func (r *userRepository) update(hotelID *string, id string, p domain.UserPatch) (*domain.User, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	u, ok := r.s.users[id]
	if !ok || (hotelID != nil && !u.InHotel(*hotelID)) {
		return nil, errUserNotFound
	}
	if p.Username != nil {
		for _, o := range r.s.users {
			if o.ID != id && strings.EqualFold(o.Username, *p.Username) {
				return nil, domain.Conflict("DUPLICATE", "ya existe un usuario con ese nombre de usuario")
			}
		}
		u.Username = *p.Username
	}
	set := func(dst *string, v *string) {
		if v != nil {
			*dst = *v
		}
	}
	set(&u.Name, p.Name)
	set(&u.RoleTitle, p.RoleTitle)
	set(&u.Cargo, p.Cargo)
	set(&u.AvatarURL, p.AvatarURL)
	set(&u.Area, p.Area)
	set(&u.hash, p.PasswordHash)
	if p.Role != nil {
		u.Role = *p.Role
	}
	if p.Active != nil {
		u.Active = *p.Active
	}
	if p.MustChangePassword != nil {
		u.MustChangePassword = *p.MustChangePassword
	}
	cp := u.User
	return &cp, nil
}
