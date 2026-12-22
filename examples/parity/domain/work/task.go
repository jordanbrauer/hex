package work

import "time"

// Task is a hex model persisted in the tasks table and related to one Project.
type Task struct {
	ID        string    `model:"primary" httpx:"id" lua:"id" cli:"id" db:"id"`
	ProjectID string    `httpx:"project_id" lua:"project_id" cli:"project_id" query:"project_id" db:"project_id" validate:"required"`
	Title     string    `httpx:"title" lua:"title" cli:"title" query:"title" db:"title" validate:"required,min=2,max=120"`
	Status    string    `httpx:"status" lua:"status" cli:"status" query:"status" db:"status" validate:"required,oneof=open in_progress done"`
	Priority  int       `httpx:"priority" lua:"priority" cli:"priority" query:"priority" db:"priority" validate:"min=0,max=5"`
	CreatedAt time.Time `model:"readonly" httpx:"created_at" lua:"created_at" cli:"created_at" db:"created_at"`
	UpdatedAt time.Time `model:"readonly" httpx:"updated_at" lua:"updated_at" cli:"updated_at" db:"updated_at"`
	Project   *Project  `model:"belongs_to=project_id" httpx:"project" lua:"project" cli:"project"`
}
