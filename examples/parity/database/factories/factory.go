// Package factories holds app-owned deterministic model factories that build
// model values with gofakeit/v7 and persist them through domain repositories.
package factories

import (
	"context"
	"fmt"

	"github.com/brianvoe/gofakeit/v7"

	"github.com/jordanbrauer/hex/examples/parity/domain/work"
)

// DefaultSeed is the deterministic gofakeit seed used by both factories.
const DefaultSeed uint64 = 42

// ProjectFactory builds and persists projects.
type ProjectFactory struct {
	faker  *gofakeit.Faker
	repo   work.ProjectRepository
	states []func(*work.Project)
	count  int
}

// NewProjectFactory wires a deterministic factory to repo.
func NewProjectFactory(repo work.ProjectRepository, seed uint64) *ProjectFactory {
	if seed == 0 {
		seed = DefaultSeed
	}

	return &ProjectFactory{faker: gofakeit.New(seed), repo: repo, count: 1}
}

// State appends value mutators.
func (f *ProjectFactory) State(mutators ...func(*work.Project)) *ProjectFactory {
	clone := *f
	clone.states = append(append([]func(*work.Project){}, f.states...), mutators...)

	return &clone
}

// Count sets how many values Make/Create build.
func (f *ProjectFactory) Count(n int) *ProjectFactory {
	clone := *f
	clone.count = n

	return &clone
}

// Make builds count unpersisted projects.
func (f *ProjectFactory) Make() []work.Project {
	items := make([]work.Project, 0, f.count)
	for range f.count {
		p := work.Project{
			Name:        f.faker.Name(),
			Status:      f.faker.RandomString([]string{"active", "archived"}),
			Description: f.faker.Sentence(6),
		}
		for _, mutate := range f.states {
			mutate(&p)
		}
		items = append(items, p)
	}

	return items
}

// Create persists each built project through the repository.
func (f *ProjectFactory) Create(ctx context.Context) ([]work.Project, error) {
	items := f.Make()
	created := make([]work.Project, 0, len(items))
	for _, item := range items {
		out, err := f.repo.Create(ctx, item)
		if err != nil {
			return nil, fmt.Errorf("factories: create project: %w", err)
		}
		created = append(created, out)
	}

	return created, nil
}

// TaskFactory builds and persists tasks linked to one project.
type TaskFactory struct {
	faker     *gofakeit.Faker
	repo      work.TaskRepository
	projectID string
	states    []func(*work.Task)
	count     int
}

// NewTaskFactory wires a deterministic factory to repo for projectID.
func NewTaskFactory(repo work.TaskRepository, projectID string, seed uint64) *TaskFactory {
	if seed == 0 {
		seed = DefaultSeed
	}

	return &TaskFactory{faker: gofakeit.New(seed), repo: repo, projectID: projectID, count: 1}
}

// State appends value mutators.
func (f *TaskFactory) State(mutators ...func(*work.Task)) *TaskFactory {
	clone := *f
	clone.states = append(append([]func(*work.Task){}, f.states...), mutators...)

	return &clone
}

// Count sets how many values Make/Create build.
func (f *TaskFactory) Count(n int) *TaskFactory {
	clone := *f
	clone.count = n

	return &clone
}

// Make builds count unpersisted tasks.
func (f *TaskFactory) Make() []work.Task {
	items := make([]work.Task, 0, f.count)
	for range f.count {
		t := work.Task{
			ProjectID: f.projectID,
			Title:     f.faker.Sentence(3),
			Status:    f.faker.RandomString([]string{"open", "in_progress", "done"}),
			Priority:  f.faker.IntRange(0, 5),
		}
		for _, mutate := range f.states {
			mutate(&t)
		}
		items = append(items, t)
	}

	return items
}

// Create persists each built task through the repository.
func (f *TaskFactory) Create(ctx context.Context) ([]work.Task, error) {
	items := f.Make()
	created := make([]work.Task, 0, len(items))
	for _, item := range items {
		out, err := f.repo.Create(ctx, item)
		if err != nil {
			return nil, fmt.Errorf("factories: create task: %w", err)
		}
		created = append(created, out)
	}

	return created, nil
}
