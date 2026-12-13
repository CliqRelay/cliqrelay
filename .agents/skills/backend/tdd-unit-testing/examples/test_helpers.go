// These mocks and helpers illustrate the Todos domain. Mocks reused across
// packages belong in a shared tests/ folder (e.g. tests/mock_todo.go);
// only package-local helpers stay in the package's own _test.go files.

package todos_test

import (
	"context"
	"errors"
	"testing"

	"uuid"

	"github.com/stretchr/testify/mock"
)

// Sentinel errors: table-driven tests assert these with require.ErrorIs
// via a wantErr error field, never a wantErr bool.
var (
	ErrEmptyTitle   = errors.New("empty title")
	ErrTodoNotFound = errors.New("todo not found")
)

// todoOption customises a Todo inside newTestTodo (functional options
// pattern). Each option is a small func that sets one field; options are
// unexported and local to these test helpers.
type todoOption func(*Todo)

func withTodoID(id string) todoOption {
	return func(todo *Todo) {
		todo.ID = id
	}
}

func withTodoTitle(title string) todoOption {
	return func(todo *Todo) {
		todo.Title = title
	}
}

// newTestTodo is a domain factory (Level 2): consistent defaults, fresh
// value on every call. With no options it returns a valid default todo;
// variations are expressed as functional options, e.g.
//
//	newTestTodo(t)
//	newTestTodo(t, withTodoTitle("Buy milk"))
//	newTestTodo(t, withTodoID("todo-1"), withTodoTitle("Buy milk"))
func newTestTodo(t *testing.T, opts ...todoOption) *Todo {
	t.Helper()

	todo := &Todo{
		ID:    uuid.NewString(),
		Title: "Write tests",
	}

	for _, opt := range opts {
		opt(todo)
	}

	return todo
}

// MockTodoService demonstrates mocking a service interface in tests.
// Use testify/mock to set up expectations and verify calls without real database access.
type MockTodoService struct {
	mock.Mock
}

// CreateTodo mocks the service method.
func (m *MockTodoService) CreateTodo(ctx context.Context, title string) (todoID string, err error) {
	args := m.Called(ctx, title)
	return args.String(0), args.Error(1)
}

// MarkTodoComplete mocks the service method.
func (m *MockTodoService) MarkTodoComplete(ctx context.Context, todoID string) error {
	args := m.Called(ctx, todoID)
	return args.Error(0)
}

// GetTodo mocks the service method.
func (m *MockTodoService) GetTodo(ctx context.Context, todoID string) (title string, completed bool, err error) {
	args := m.Called(ctx, todoID)
	return args.String(0), args.Bool(1), args.Error(2)
}

// MockTodoRepository demonstrates mocking a repository interface.
type MockTodoRepository struct {
	mock.Mock
}

// Create mocks repository insert.
func (m *MockTodoRepository) Create(ctx context.Context, title string) (todoID string, err error) {
	args := m.Called(ctx, title)
	return args.String(0), args.Error(1)
}

// GetByID mocks repository select.
func (m *MockTodoRepository) GetByID(ctx context.Context, todoID string) (title string, completed bool, err error) {
	args := m.Called(ctx, todoID)
	return args.String(0), args.Bool(1), args.Error(2)
}

// MarkComplete mocks repository update.
func (m *MockTodoRepository) MarkComplete(ctx context.Context, todoID string) error {
	args := m.Called(ctx, todoID)
	return args.Error(0)
}
