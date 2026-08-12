package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"hotels-management-backend-service/internal/core/domain"
	"hotels-management-backend-service/internal/core/ports"
)

type orderRepository struct {
	db *sql.DB
	mu sync.Mutex
}

func NewOrderRepository(db *sql.DB) ports.OrderRepository {
	return &orderRepository{db: db}
}

func (r *orderRepository) GetAll(ctx context.Context, params domain.OrderFilterParams) ([]domain.Order, error) {
	query := `SELECT id, created_at, applicant_name, priority, location, status, description, observations, failure_type, photo_base64, operator_name FROM orders WHERE 1=1`
	var args []interface{}
	argIdx := 1

	if params.Status != "" {
		query += fmt.Sprintf(" AND LOWER(status) = LOWER($%d)", argIdx)
		args = append(args, params.Status)
		argIdx++
	}
	if params.Priority != "" {
		query += fmt.Sprintf(" AND LOWER(priority) = LOWER($%d)", argIdx)
		args = append(args, params.Priority)
		argIdx++
	}
	if params.Location != "" {
		query += fmt.Sprintf(" AND LOWER(location) LIKE $%d", argIdx)
		args = append(args, "%"+strings.ToLower(params.Location)+"%")
		argIdx++
	}
	if params.FailureType != "" {
		query += fmt.Sprintf(" AND LOWER(failure_type) = LOWER($%d)", argIdx)
		args = append(args, params.FailureType)
		argIdx++
	}

	query += " ORDER BY id DESC;"

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("error consultando órdenes en PostgreSQL: %w", err)
	}
	defer rows.Close()

	orders := []domain.Order{}
	for rows.Next() {
		var o domain.Order
		var photo, op sql.NullString
		if err := rows.Scan(
			&o.ID, &o.CreatedAt, &o.ApplicantName, &o.Priority, &o.Location,
			&o.Status, &o.Description, &o.Observations, &o.FailureType,
			&photo, &op,
		); err != nil {
			continue
		}
		if photo.Valid {
			p := photo.String
			o.PhotoBase64 = &p
		}
		if op.Valid {
			opStr := op.String
			o.OperatorName = &opStr
		}
		orders = append(orders, o)
	}

	return orders, nil
}

func (r *orderRepository) GetByID(ctx context.Context, id string) (*domain.Order, error) {
	query := `SELECT id, created_at, applicant_name, priority, location, status, description, observations, failure_type, photo_base64, operator_name FROM orders WHERE id = $1;`
	row := r.db.QueryRowContext(ctx, query, id)

	var o domain.Order
	var photo, op sql.NullString
	err := row.Scan(
		&o.ID, &o.CreatedAt, &o.ApplicantName, &o.Priority, &o.Location,
		&o.Status, &o.Description, &o.Observations, &o.FailureType,
		&photo, &op,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, errors.New("orden no encontrada")
		}
		return nil, fmt.Errorf("error consultando orden por ID: %w", err)
	}
	if photo.Valid {
		p := photo.String
		o.PhotoBase64 = &p
	}
	if op.Valid {
		opStr := op.String
		o.OperatorName = &opStr
	}

	return &o, nil
}

func (r *orderRepository) Create(ctx context.Context, req domain.CreateOrderRequest) (*domain.Order, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	// Obtener el mayor ID numérico actual
	var maxIDStr sql.NullString
	err := r.db.QueryRowContext(ctx, `SELECT MAX(CAST(id AS INTEGER)) FROM orders WHERE id ~ '^[0-9]+$';`).Scan(&maxIDStr)
	nextIDVal := 2590
	if err == nil && maxIDStr.Valid {
		if val, err := strconv.Atoi(maxIDStr.String); err == nil && val >= nextIDVal {
			nextIDVal = val + 1
		}
	}
	newID := fmt.Sprintf("%d", nextIDVal)
	nowISO := time.Now().UTC().Format(time.RFC3339)

	var photoVal interface{} = nil
	if req.PhotoBase64 != nil {
		photoVal = *req.PhotoBase64
	}

	var operatorVal interface{} = nil
	if req.OperatorName != nil && *req.OperatorName != "" {
		operatorVal = *req.OperatorName
	}

	status := req.Status
	if status == "" {
		status = "PENDING"
	}

	query := `
		INSERT INTO orders (id, created_at, applicant_name, priority, location, status, description, observations, failure_type, photo_base64, operator_name)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		RETURNING id, created_at, applicant_name, priority, location, status, description, observations, failure_type, photo_base64, operator_name;
	`
	row := r.db.QueryRowContext(ctx, query, newID, nowISO, req.ApplicantName, req.Priority, req.Location, status, req.Description, req.Observations, req.FailureType, photoVal, operatorVal)

	var o domain.Order
	var photo, op sql.NullString
	err = row.Scan(
		&o.ID, &o.CreatedAt, &o.ApplicantName, &o.Priority, &o.Location,
		&o.Status, &o.Description, &o.Observations, &o.FailureType,
		&photo, &op,
	)
	if err != nil {
		return nil, fmt.Errorf("error insertando orden en PostgreSQL: %w", err)
	}

	if photo.Valid {
		p := photo.String
		o.PhotoBase64 = &p
	}
	if op.Valid {
		opStr := op.String
		o.OperatorName = &opStr
	}

	return &o, nil
}

func (r *orderRepository) UpdateStatus(ctx context.Context, id string, status string, operatorName string) (*domain.Order, error) {
	query := `
		UPDATE orders
		SET status = $1,
		    operator_name = COALESCE(NULLIF($2, ''), operator_name)
		WHERE id = $3
		RETURNING id, created_at, applicant_name, priority, location, status, description, observations, failure_type, photo_base64, operator_name;
	`
	row := r.db.QueryRowContext(ctx, query, status, operatorName, id)

	var o domain.Order
	var photo, op sql.NullString
	err := row.Scan(
		&o.ID, &o.CreatedAt, &o.ApplicantName, &o.Priority, &o.Location,
		&o.Status, &o.Description, &o.Observations, &o.FailureType,
		&photo, &op,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, errors.New("orden no encontrada")
		}
		return nil, fmt.Errorf("error actualizando estado de orden en PostgreSQL: %w", err)
	}

	if photo.Valid {
		p := photo.String
		o.PhotoBase64 = &p
	}
	if op.Valid {
		opStr := op.String
		o.OperatorName = &opStr
	}

	return &o, nil
}

func (r *orderRepository) UpdateOrder(ctx context.Context, id string, req domain.UpdateOrderRequest) (*domain.Order, error) {
	existing, err := r.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}

	if req.ApplicantName != "" {
		existing.ApplicantName = req.ApplicantName
	}
	if req.Priority != "" {
		existing.Priority = req.Priority
	}
	if req.Location != "" {
		existing.Location = req.Location
	}
	if req.FailureType != "" {
		existing.FailureType = req.FailureType
	}
	if req.Description != "" {
		existing.Description = req.Description
	}
	if req.Observations != "" {
		existing.Observations = req.Observations
	}
	if req.Status != "" {
		existing.Status = req.Status
	}
	if req.OperatorName != nil {
		existing.OperatorName = req.OperatorName
	}

	var photoVal interface{} = nil
	if existing.PhotoBase64 != nil {
		photoVal = *existing.PhotoBase64
	}

	var operatorVal interface{} = nil
	if existing.OperatorName != nil {
		operatorVal = *existing.OperatorName
	}

	query := `
		UPDATE orders
		SET applicant_name = $1,
		    priority = $2,
		    location = $3,
		    failure_type = $4,
		    description = $5,
		    observations = $6,
		    status = $7,
		    operator_name = $8,
		    photo_base64 = $9
		WHERE id = $10
		RETURNING id, created_at, applicant_name, priority, location, status, description, observations, failure_type, photo_base64, operator_name;
	`
	row := r.db.QueryRowContext(ctx, query,
		existing.ApplicantName,
		existing.Priority,
		existing.Location,
		existing.FailureType,
		existing.Description,
		existing.Observations,
		existing.Status,
		operatorVal,
		photoVal,
		id,
	)

	var o domain.Order
	var photo, op sql.NullString
	err = row.Scan(
		&o.ID, &o.CreatedAt, &o.ApplicantName, &o.Priority, &o.Location,
		&o.Status, &o.Description, &o.Observations, &o.FailureType,
		&photo, &op,
	)
	if err != nil {
		return nil, fmt.Errorf("error actualizando orden en PostgreSQL: %w", err)
	}

	if photo.Valid {
		p := photo.String
		o.PhotoBase64 = &p
	}
	if op.Valid {
		opStr := op.String
		o.OperatorName = &opStr
	}

	return &o, nil
}
