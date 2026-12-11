// Package testrouter mounts the production document-service router for
// in-process HTTP boundary tests. It is not linked into the service binary.
package testrouter

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"sync"

	"github.com/google/uuid"

	"github.com/freight-platform/document-service/internal/domain"
	httpapi "github.com/freight-platform/document-service/internal/http"
	"github.com/freight-platform/document-service/internal/repository"
	"github.com/freight-platform/document-service/internal/service"
	"github.com/freight-platform/shared-go/internalauth"
	"github.com/freight-platform/shared-go/writeauthority"
)

// Effects records what a fail-closed router received and whether a repository write ran.
type Effects struct {
	mu          sync.Mutex
	Requests    int
	Mutations   int
	GrantHeader string
	Path        string
}

func (e *Effects) observe(r *http.Request) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.Requests++
	e.GrantHeader = r.Header.Get(writeauthority.HeaderWriteGrant)
	e.Path = r.URL.Path
}

func (e *Effects) mutate() {
	e.mu.Lock()
	e.Mutations++
	e.mu.Unlock()
}

// FailClosedRouter is the production router with write authority unloaded.
func FailClosedRouter(effects *Effects) http.Handler {
	if effects == nil {
		effects = &Effects{}
	}
	store := &countingStore{effects: effects}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	router := httpapi.NewRouter(
		log,
		nil,
		service.NewDocumentService(store),
		nil,
		nil,
		nil,
		service.NewShipperDocumentService(nil, nil),
		service.NewCarrierDocumentService(nil, nil),
		nil,
		internalauth.Config{Token: "dedicated-document-token", Environment: "test"},
		nil,
	)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		effects.observe(r)
		router.ServeHTTP(w, r)
	})
}

type countingStore struct {
	effects *Effects
}

func (s *countingStore) touch() {
	if s != nil && s.effects != nil {
		s.effects.mutate()
	}
}

func (s *countingStore) CompanyExists(context.Context, uuid.UUID, uuid.UUID) (bool, error) {
	s.touch()
	return false, nil
}
func (s *countingStore) ShipmentExists(context.Context, uuid.UUID, uuid.UUID) (bool, error) {
	s.touch()
	return false, nil
}
func (s *countingStore) CreateDocument(context.Context, domain.CreateDocumentInput) (*domain.Document, *domain.DocumentVersion, error) {
	s.touch()
	return nil, nil, nil
}
func (s *countingStore) GetDetail(context.Context, uuid.UUID, uuid.UUID) (*repository.DocumentDetail, error) {
	s.touch()
	return nil, nil
}
func (s *countingStore) List(context.Context, domain.ListDocumentsFilter) ([]domain.Document, int, error) {
	s.touch()
	return nil, 0, nil
}
func (s *countingStore) GetByIDAndTenant(context.Context, uuid.UUID, uuid.UUID) (*domain.Document, error) {
	s.touch()
	return nil, nil
}
func (s *countingStore) HasVersions(context.Context, uuid.UUID) (bool, error) {
	s.touch()
	return false, nil
}
func (s *countingStore) CreateVersion(context.Context, uuid.UUID, domain.CreateDocumentVersionInput) (*domain.DocumentVersion, error) {
	s.touch()
	return nil, nil
}
func (s *countingStore) VersionBelongsToDocument(context.Context, uuid.UUID, uuid.UUID) (bool, error) {
	s.touch()
	return false, nil
}
func (s *countingStore) AddFile(context.Context, uuid.UUID, domain.CreateDocumentFileInput) (*domain.DocumentFile, error) {
	s.touch()
	return nil, nil
}
func (s *countingStore) UpdateDocumentStatus(context.Context, uuid.UUID, uuid.UUID, string, int) (*domain.Document, error) {
	s.touch()
	return nil, nil
}
