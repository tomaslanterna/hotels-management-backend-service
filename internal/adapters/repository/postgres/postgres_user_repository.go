package postgres

import (
	"context"
	"database/sql"
	"strings"

	"github.com/lib/pq"

	"hotels-management-backend-service/internal/core/domain"
	"hotels-management-backend-service/internal/core/ports"
)

type userRepository struct {
	db *sql.DB
}

func NewUserRepository(db *sql.DB) ports.UserRepository {
	return &userRepository{db: db}
}

const userCols = `id, hotel_id, name, username, role, role_title, cargo, avatar_url, area, active, must_change_password, created_at`

const errUserNotFound = "usuario no encontrado"

func scanUser(s scanner, withHash bool) (*domain.UserCredentials, error) {
	var u domain.UserCredentials
	var hotel, hash sql.NullString
	dest := []any{&u.ID, &hotel, &u.Name, &u.Username, &u.Role, &u.RoleTitle, &u.Cargo, &u.AvatarURL, &u.Area, &u.Active, &u.MustChangePassword, &u.CreatedAt}
	if withHash {
		dest = append(dest, &hash)
	}
	if err := s.Scan(dest...); err != nil {
		return nil, err
	}
	u.HotelID = strPtr(hotel)
	u.PasswordHash = hash.String
	return &u, nil
}

func (r *userRepository) FindForLogin(ctx context.Context, username string) (*domain.UserCredentials, error) {
	row := r.db.QueryRowContext(ctx, `SELECT `+userCols+`, password_hash FROM users WHERE lower(username) = lower($1)`, strings.TrimSpace(username))
	u, err := scanUser(row, true)
	return u, wrap(mapErr(err, errUserNotFound), "buscando usuario")
}

func (r *userRepository) GetByID(ctx context.Context, id string) (*domain.UserCredentials, error) {
	row := r.db.QueryRowContext(ctx, `SELECT `+userCols+`, password_hash FROM users WHERE id = $1`, id)
	u, err := scanUser(row, true)
	return u, wrap(mapErr(err, errUserNotFound), "buscando usuario")
}

func (r *userRepository) GetInHotel(ctx context.Context, hotelID, id string) (*domain.User, error) {
	row := r.db.QueryRowContext(ctx, `SELECT `+userCols+` FROM users WHERE hotel_id = $1 AND id = $2`, hotelID, id)
	u, err := scanUser(row, false)
	if err != nil {
		return nil, wrap(mapErr(err, errUserNotFound), "buscando usuario")
	}
	return &u.User, nil
}

func (r *userRepository) ListInHotel(ctx context.Context, hotelID string, roles []domain.Role, activeOnly bool, q domain.PageQuery) (domain.Page[domain.User], error) {
	limit := q.LimitOr(200, 500)
	var b setBuilder
	where := []string{"hotel_id = " + b.arg(hotelID)}
	if len(roles) > 0 {
		rs := make([]string, len(roles))
		for i, rl := range roles {
			rs[i] = string(rl)
		}
		where = append(where, "role = ANY("+b.arg(pq.Array(rs))+")")
	}
	if activeOnly {
		where = append(where, "active")
	}
	cur, err := domain.DecodeCursor(q.Cursor)
	if err != nil {
		return domain.Page[domain.User]{}, err
	}
	if cur != nil {
		where = append(where, "(name, id) > ("+b.arg(cur.Key)+", "+b.arg(cur.ID)+")")
	}
	query := `SELECT ` + userCols + ` FROM users WHERE ` + strings.Join(where, " AND ") +
		` ORDER BY name, id LIMIT ` + b.arg(limit+1)
	rows, err := r.db.QueryContext(ctx, query, b.args...)
	if err != nil {
		return domain.Page[domain.User]{}, wrap(err, "listando usuarios")
	}
	defer rows.Close()
	page := domain.Page[domain.User]{Items: []domain.User{}}
	for rows.Next() {
		u, err := scanUser(rows, false)
		if err != nil {
			return page, wrap(err, "leyendo usuarios")
		}
		page.Items = append(page.Items, u.User)
	}
	if err := rows.Err(); err != nil {
		return page, wrap(err, "leyendo usuarios")
	}
	if len(page.Items) > limit {
		page.Items = page.Items[:limit]
		last := page.Items[limit-1]
		page.NextCursor = domain.Cursor{Key: last.Name, ID: last.ID}.Encode()
	}
	return page, nil
}

func (r *userRepository) FindByNameInHotel(ctx context.Context, hotelID, name string) ([]domain.User, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT `+userCols+` FROM users WHERE hotel_id = $1 AND active AND lower(name) = lower($2) ORDER BY id LIMIT 10`,
		hotelID, strings.TrimSpace(name))
	if err != nil {
		return nil, wrap(err, "buscando usuario por nombre")
	}
	defer rows.Close()
	var out []domain.User
	for rows.Next() {
		u, err := scanUser(rows, false)
		if err != nil {
			return nil, wrap(err, "leyendo usuarios")
		}
		out = append(out, u.User)
	}
	return out, wrap(rows.Err(), "leyendo usuarios")
}

func (r *userRepository) Create(ctx context.Context, n domain.NewUser) (*domain.User, error) {
	row := r.db.QueryRowContext(ctx, `
		INSERT INTO users (id, hotel_id, name, username, role, role_title, cargo, avatar_url, area, password_hash, must_change_password)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		RETURNING `+userCols,
		n.ID, n.HotelID, n.Name, n.Username, n.Role, n.RoleTitle, n.Cargo, n.AvatarURL, n.Area, n.PasswordHash, n.MustChangePassword)
	u, err := scanUser(row, false)
	if err != nil {
		return nil, wrap(mapErr(err, errUserNotFound), "creando usuario")
	}
	return &u.User, nil
}

func (r *userRepository) Update(ctx context.Context, hotelID, id string, p domain.UserPatch) (*domain.User, error) {
	return r.update(ctx, &hotelID, id, p)
}

func (r *userRepository) UpdateSelf(ctx context.Context, id string, p domain.UserPatch) (*domain.User, error) {
	return r.update(ctx, nil, id, p)
}

func (r *userRepository) update(ctx context.Context, hotelID *string, id string, p domain.UserPatch) (*domain.User, error) {
	var b setBuilder
	b.sets = append(b.sets, "updated_at = now()")
	if p.Username != nil {
		b.add("username", *p.Username)
	}
	if p.Name != nil {
		b.add("name", *p.Name)
	}
	if p.Role != nil {
		b.add("role", string(*p.Role))
	}
	if p.RoleTitle != nil {
		b.add("role_title", *p.RoleTitle)
	}
	if p.Cargo != nil {
		b.add("cargo", *p.Cargo)
	}
	if p.AvatarURL != nil {
		b.add("avatar_url", *p.AvatarURL)
	}
	if p.Area != nil {
		b.add("area", *p.Area)
	}
	if p.Active != nil {
		b.add("active", *p.Active)
	}
	if p.PasswordHash != nil {
		b.add("password_hash", *p.PasswordHash)
	}
	if p.MustChangePassword != nil {
		b.add("must_change_password", *p.MustChangePassword)
	}
	where := "id = " + b.arg(id)
	if hotelID != nil {
		where += " AND hotel_id = " + b.arg(*hotelID)
	}
	row := r.db.QueryRowContext(ctx, `UPDATE users SET `+strings.Join(b.sets, ", ")+` WHERE `+where+` RETURNING `+userCols, b.args...)
	u, err := scanUser(row, false)
	if err != nil {
		return nil, wrap(mapErr(err, errUserNotFound), "actualizando usuario")
	}
	return &u.User, nil
}
