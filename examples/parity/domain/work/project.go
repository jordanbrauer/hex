// Package work holds the fixture's related Project and Task models, their
// persistence ports, lifecycle hooks, and authorization authorizer.
package work

import "time"

// Project is a hex model persisted in the projects table.
type Project struct {
	ID          string    `model:"primary" httpx:"id" lua:"id" cli:"id" db:"id"`
	Name        string    `httpx:"name" lua:"name" cli:"name" query:"name" db:"name" validate:"required,min=2,max=80"`
	Status      string    `httpx:"status" lua:"status" cli:"status" query:"status" db:"status" validate:"required,oneof=active archived"`
	Description string    `httpx:"description" lua:"description" cli:"description" db:"description" validate:"max=280"`
	CreatedAt   time.Time `model:"readonly" httpx:"created_at" lua:"created_at" cli:"created_at" db:"created_at"`
	UpdatedAt   time.Time `model:"readonly" httpx:"updated_at" lua:"updated_at" cli:"updated_at" db:"updated_at"`
	Tasks       []Task    `model:"has_many=project_id" httpx:"tasks" lua:"tasks" cli:"tasks"`
}
