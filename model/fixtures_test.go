package model_test

import "time"

// Status is a named string enum type used by schema and validation tests.
type Status string

// Priority is a named int enum type used by schema tests.
type Priority int

// Owner is a minimal related model.
type Owner struct {
	ID   string `model:"primary"`
	Name string
}

// Customer is a belongs_to relation target.
type Customer struct {
	ID   string `model:"primary"`
	Name string
}

// Item is a has_many relation target.
type Item struct {
	ID       string `model:"primary"`
	WidgetID string
}

// Tag is a many_to_many relation target.
type Tag struct {
	ID string `model:"primary"`
}

// Widget exercises the settled tag contract, persisted kinds, transients,
// relations, and surface overrides.
type Widget struct {
	ID          string         `model:"primary" httpx:"id" lua:"id"`
	Name        string         `httpx:"name" lua:"name" validate:"required,min=2"`
	PriceCents  int            `validate:"min=0"`
	Status      Status         `validate:"oneof=draft published"`
	Secret      string         `httpx:"-" lua:"-" cli:"-" db:"secret_col" json:"leak" yaml:"leak" toml:"leak"`
	Computed    string         `model:"transient" httpx:"computed"`
	Cache       []string       `model:"transient"`
	Meta        map[string]any `model:"transient"`
	CustomerID  string
	Customer    *Customer `model:"belongs_to=customer_id" httpx:"customer"`
	Items       []Item    `model:"has_many=widget_id" httpx:"items"`
	Tags        []Tag     `model:"many_to_many=widget_tag" httpx:"tags"`
	CreatedAt   time.Time `model:"readonly" httpx:"created_at"`
	UpdatedAt   time.Time `model:"readonly" db:"updated_at"`
	DisplayName string    `json:"display_name_json" db:"display_name"`
	Blob        []byte
	Note        *string
	Priority    Priority
	Quantity    uint32
}

// Timestamps is an embedded base struct flattened into models.
type Timestamps struct {
	CreatedAt time.Time `model:"readonly"`
	UpdatedAt time.Time `model:"readonly"`
}

// Audited is a value-embedded base struct.
type Audited struct {
	CreatedBy string
}

// EmbeddedRecord exercises deterministic embedded field flattening.
type EmbeddedRecord struct {
	ID string `model:"primary"`
	Audited
	*Timestamps
	Label string
}

// Validated exercises string, integer, and named enum validation rules.
type Validated struct {
	ID       string   `model:"primary"`
	Email    string   `validate:"required,min=5,email"`
	Age      int      `validate:"min=18,max=120"`
	Status   Status   `validate:"oneof=draft published"`
	Priority Priority `validate:"min=1,max=5"`
}

// ValidatedPointer exercises nullable field validation schemas.
type ValidatedPointer struct {
	ID       string  `model:"primary"`
	Nickname *string `validate:"min=2"`
	Label    *string `validate:"required,min=2"`
}

// Task exercises default belongs_to naming.
type Task struct {
	ID      string `model:"primary"`
	OwnerID string
	Owner   *Owner `model:"belongs_to"`
}

// Project exercises default has_many naming derived from the owner type.
type Project struct {
	ID    string `model:"primary"`
	Tasks []Task `model:"has_many"`
}

// Role and User exercise default singular alphabetical pivot naming.
type Role struct {
	ID    string `model:"primary"`
	Users []User `model:"many_to_many"`
}

// User is the other side of Role's many_to_many relation.
type User struct {
	ID string `model:"primary"`
}

// Post and Tag exercise default post_tag pivot naming.
type Post struct {
	ID   string `model:"primary"`
	Tags []Tag  `model:"many_to_many"`
}

// LegacyPost exercises an explicit pivot override.
type LegacyPost struct {
	ID     string `model:"primary"`
	Labels []Tag  `model:"many_to_many=legacy_post_tags"`
}

// Naming types used by the embedded naming fixture.
type NamingWidget struct {
	ID string `model:"primary"`
}

type NamingBlogPost struct {
	ID string `model:"primary"`
}

type NamingCategory struct {
	ID string `model:"primary"`
}

type NamingPerson struct {
	ID string `model:"primary"`
}

type NamingPolicy struct {
	ID string `model:"primary"`
}

// Minimal is a plain model with no options and no tags beyond the primary ID.
type Minimal struct {
	ID string `model:"primary"`
}
