package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// Course é uma turma criada pela Diretoria.
type Course struct {
	ID          string    `json:"id"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	DirectorID  string    `json:"director_id"`
	CreatedAt   time.Time `json:"created_at"`
}

// Enrollment espelha a matrícula de um usuário em uma turma.
type Enrollment struct {
	CourseID   string    `json:"course_id"`
	UserID     string    `json:"user_id"`
	Role       UserRole  `json:"role"`
	EnrolledAt time.Time `json:"enrolled_at"`
}

// ErrAlreadyEnrolled indica matrícula duplicada.
var ErrAlreadyEnrolled = errors.New("ja matriculado")

// CreateCourse cria uma turma.
func (s *Store) CreateCourse(ctx context.Context, directorID, title, description string) (*Course, error) {
	var c Course
	err := s.db.QueryRowContext(ctx, `
		INSERT INTO courses (title, description, director_id)
		VALUES ($1, $2, $3)
		RETURNING id, title, description, director_id, created_at`,
		title, description, directorID).Scan(&c.ID, &c.Title, &c.Description, &c.DirectorID, &c.CreatedAt)
	if err != nil {
		return nil, err
	}
	return &c, nil
}

// ListCourses devolve todas as turmas.
func (s *Store) ListCourses(ctx context.Context) ([]Course, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, title, description, director_id, created_at
		FROM courses ORDER BY created_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Course
	for rows.Next() {
		var c Course
		if err := rows.Scan(&c.ID, &c.Title, &c.Description, &c.DirectorID, &c.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// GetCourse busca uma turma pelo id.
func (s *Store) GetCourse(ctx context.Context, id string) (*Course, error) {
	var c Course
	err := s.db.QueryRowContext(ctx, `
		SELECT id, title, description, director_id, created_at
		FROM courses WHERE id = $1`, id).Scan(&c.ID, &c.Title, &c.Description, &c.DirectorID, &c.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &c, nil
}

// EnrollInCourse matricula um usuário em uma turma (aluno ou professor).
func (s *Store) EnrollInCourse(ctx context.Context, courseID, userID string, role UserRole) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO course_enrollments (course_id, user_id, role)
		VALUES ($1, $2, $3)
		ON CONFLICT (course_id, user_id) DO UPDATE SET role = EXCLUDED.role`,
		courseID, userID, role)
	return err
}

// ListCourseUsers devolve as matrículas de uma turma.
func (s *Store) ListCourseUsers(ctx context.Context, courseID string) ([]Enrollment, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT course_id, user_id, role, enrolled_at
		FROM course_enrollments WHERE course_id = $1`, courseID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Enrollment
	for rows.Next() {
		var e Enrollment
		if err := rows.Scan(&e.CourseID, &e.UserID, &e.Role, &e.EnrolledAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}
