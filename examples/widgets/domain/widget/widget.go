// Package widget contains the Widget model and its persistence port.
// The model is ordinary editable Go source: add validation tags, hooks, or
// custom actions as your domain grows.
package widget

import (
	"time"
)

// Widget is a hex model persisted in the widgets table.
type Widget struct {
	ID         string    `model:"primary" httpx:"id" lua:"id" db:"id"`
	Name       string    `httpx:"name" lua:"name" query:"name" db:"name" validate:"required,min=2"`
	PriceCents int       `httpx:"price_cents" lua:"price_cents" query:"price_cents" db:"price_cents" validate:"min=0"`
	Status     string    `httpx:"status" lua:"status" query:"status" db:"status" validate:"required,oneof=draft published"`
	Secret     string    `httpx:"-" lua:"-" db:"secret"`
	CreatedAt  time.Time `model:"readonly" httpx:"created_at" lua:"created_at" db:"created_at"`
	UpdatedAt  time.Time `model:"readonly" httpx:"updated_at" lua:"updated_at" db:"updated_at"`
}
