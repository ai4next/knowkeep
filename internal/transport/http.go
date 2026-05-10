package transport

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/rs/zerolog"

	"github.com/cv70/knowkeep/internal/domain"
	"github.com/cv70/knowkeep/internal/service"
)

// HTTPHandler registers all REST API endpoints and handles HTTP transport.
type HTTPHandler struct {
	atomSvc   *service.AtomService
	ingestSvc *service.IngestionService
	searchSvc *service.SearchService
	logger    zerolog.Logger
}

func NewHTTPHandler(atomSvc *service.AtomService, ingestSvc *service.IngestionService, searchSvc *service.SearchService) *HTTPHandler {
	return &HTTPHandler{
		atomSvc:   atomSvc,
		ingestSvc: ingestSvc,
		searchSvc: searchSvc,
		logger:    zerolog.New(zerolog.ConsoleWriter{Out: log.Writer()}).With().Timestamp().Logger(),
	}
}

// RegisterRoutes sets up all HTTP routes on the provided mux.
func (h *HTTPHandler) RegisterRoutes(mux *http.ServeMux) {
	// Atom CRUD
	mux.HandleFunc("POST /api/v1/atoms", h.handleCreateAtom)
	mux.HandleFunc("GET /api/v1/atoms/{id}", h.handleGetAtom)
	mux.HandleFunc("GET /api/v1/atoms", h.handleListAtoms)
	mux.HandleFunc("PATCH /api/v1/atoms/{id}", h.handleUpdateAtom)
	mux.HandleFunc("DELETE /api/v1/atoms/{id}", h.handleDeleteAtom)
	mux.HandleFunc("POST /api/v1/atoms/batch", h.handleBatchCreate)

	// Search
	mux.HandleFunc("GET /api/v1/atoms/search", h.handleSearch)

	// Health
	mux.HandleFunc("GET /healthz", h.handleHealth)
}

type createAtomRequest struct {
	UserID          string `json:"user_id"`
	AtomType        string `json:"atom_type"`
	Title           string `json:"title"`
	ContentMarkdown string `json:"content_markdown"`
	ContentText     string `json:"content_plaintext"`
	LanguageCode    string `json:"language_code"`
	SourceConnector string `json:"source_connector_id"`
	SourceURI       string `json:"source_uri"`
	OccurredAt      string `json:"occurred_at"`
	TagIDs          []string `json:"tag_ids"`
}

func (h *HTTPHandler) handleCreateAtom(w http.ResponseWriter, r *http.Request) {
	var req createAtomRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, errorResponse("invalid request body: "+err.Error()))
		return
	}

	tenantID, userID, err := extractTenantAndUser(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errorResponse("invalid tenant or user: "+err.Error()))
		return
	}

	if req.AtomType == "" {
		writeJSON(w, http.StatusBadRequest, errorResponse("atom_type is required"))
		return
	}

	var occurredAt time.Time
	if req.OccurredAt != "" {
		occurredAt, err = time.Parse(time.RFC3339, req.OccurredAt)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, errorResponse("invalid occurred_at: "+err.Error()))
			return
		}
	}

	var tagUUIDs []uuid.UUID
	for _, tid := range req.TagIDs {
		uid, err := uuid.Parse(tid)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, errorResponse("invalid tag_id: "+tid))
			return
		}
		tagUUIDs = append(tagUUIDs, uid)
	}

	atom, duplicated, err := h.ingestSvc.Ingest(r.Context(), &domain.CreateAtomInput{
		TenantID:          tenantID,
		UserID:            userID,
		AtomType:          domain.AtomType(req.AtomType),
		Title:             req.Title,
		ContentMarkdown:   req.ContentMarkdown,
		ContentPlaintext:  req.ContentText,
		LanguageCode:      req.LanguageCode,
		SourceConnectorID: req.SourceConnector,
		SourceURI:         req.SourceURI,
		OccurredAt:        occurredAt,
		TagIDs:            tagUUIDs,
	})
	if err != nil {
		h.logger.Error().Err(err).Msg("failed to create atom")
		writeJSON(w, http.StatusInternalServerError, errorResponse("internal error"))
		return
	}
	if duplicated {
		writeJSON(w, http.StatusConflict, errorResponse("duplicate content"))
		return
	}

	writeJSON(w, http.StatusCreated, atom)
}

func (h *HTTPHandler) handleGetAtom(w http.ResponseWriter, r *http.Request) {
	atomID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errorResponse("invalid atom_id"))
		return
	}

	tenantID, _, err := extractTenantAndUser(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errorResponse("invalid tenant"))
		return
	}

	atom, err := h.atomSvc.Get(r.Context(), tenantID, atomID)
	if err != nil {
		if err == domain.ErrNotFound {
			writeJSON(w, http.StatusNotFound, errorResponse("atom not found"))
			return
		}
		h.logger.Error().Err(err).Str("atom_id", atomID.String()).Msg("failed to get atom")
		writeJSON(w, http.StatusInternalServerError, errorResponse("internal error"))
		return
	}

	writeJSON(w, http.StatusOK, atom)
}

func (h *HTTPHandler) handleListAtoms(w http.ResponseWriter, r *http.Request) {
	tenantID, _, err := extractTenantAndUser(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errorResponse("invalid tenant"))
		return
	}

	q := r.URL.Query()
	filter := domain.AtomFilter{
		TenantID: tenantID,
		Limit:    parseIntParam(q.Get("limit"), 50),
		Offset:   parseIntParam(q.Get("offset"), 0),
	}

	if t := q.Get("atom_type"); t != "" {
		at := domain.AtomType(t)
		filter.AtomType = &at
	}
	if s := q.Get("state"); s != "" {
		as := domain.AtomState(s)
		filter.State = &as
	}

	atoms, total, err := h.atomSvc.List(r.Context(), filter)
	if err != nil {
		h.logger.Error().Err(err).Msg("failed to list atoms")
		writeJSON(w, http.StatusInternalServerError, errorResponse("internal error"))
		return
	}
	if atoms == nil {
		atoms = []*domain.KnowledgeAtom{}
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"atoms": atoms,
		"total": total,
		"limit": filter.Limit,
		"offset": filter.Offset,
	})
}

type updateAtomRequest struct {
	Title           *string `json:"title"`
	ContentMarkdown *string `json:"content_markdown"`
	ContentText     *string `json:"content_plaintext"`
	LanguageCode    *string `json:"language_code"`
	State           *string `json:"state"`
	TagIDs          []string `json:"tag_ids"`
	Version         int64   `json:"version"`
}

func (h *HTTPHandler) handleUpdateAtom(w http.ResponseWriter, r *http.Request) {
	atomID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errorResponse("invalid atom_id"))
		return
	}

	tenantID, _, err := extractTenantAndUser(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errorResponse("invalid tenant"))
		return
	}

	var req updateAtomRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, errorResponse("invalid request body"))
		return
	}

	// Fetch existing atom for version check
	existing, err := h.atomSvc.Get(r.Context(), tenantID, atomID)
	if err != nil {
		if err == domain.ErrNotFound {
			writeJSON(w, http.StatusNotFound, errorResponse("atom not found"))
			return
		}
		writeJSON(w, http.StatusInternalServerError, errorResponse("internal error"))
		return
	}

	// Optimistic concurrency check
	if req.Version > 0 && req.Version != existing.Version {
		writeJSON(w, http.StatusConflict, errorResponse("version conflict"))
		return
	}

	if req.Title != nil {
		existing.Title = *req.Title
	}
	if req.ContentMarkdown != nil {
		existing.ContentMarkdown = *req.ContentMarkdown
	}
	if req.ContentText != nil {
		existing.ContentPlaintext = *req.ContentText
	}
	if req.LanguageCode != nil {
		existing.LanguageCode = *req.LanguageCode
	}
	if req.State != nil {
		existing.State = domain.AtomState(*req.State)
	}
	if req.TagIDs != nil {
		var tagUUIDs []uuid.UUID
		for _, tid := range req.TagIDs {
			uid, _ := uuid.Parse(tid)
			tagUUIDs = append(tagUUIDs, uid)
		}
		existing.TagIDs = tagUUIDs
	}

	updated, err := h.atomSvc.Update(r.Context(), existing)
	if err != nil {
		if err == domain.ErrConflict {
			writeJSON(w, http.StatusConflict, errorResponse("version conflict"))
			return
		}
		h.logger.Error().Err(err).Msg("failed to update atom")
		writeJSON(w, http.StatusInternalServerError, errorResponse("internal error"))
		return
	}

	writeJSON(w, http.StatusOK, updated)
}

func (h *HTTPHandler) handleDeleteAtom(w http.ResponseWriter, r *http.Request) {
	atomID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errorResponse("invalid atom_id"))
		return
	}

	tenantID, _, err := extractTenantAndUser(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errorResponse("invalid tenant"))
		return
	}

	hardDelete := r.URL.Query().Get("hard") == "true"

	if err := h.atomSvc.Delete(r.Context(), tenantID, atomID, hardDelete); err != nil {
		if err == domain.ErrNotFound {
			writeJSON(w, http.StatusNotFound, errorResponse("atom not found"))
			return
		}
		h.logger.Error().Err(err).Msg("failed to delete atom")
		writeJSON(w, http.StatusInternalServerError, errorResponse("internal error"))
		return
	}

	writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
}

func (h *HTTPHandler) handleBatchCreate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Atoms []createAtomRequest `json:"atoms"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, errorResponse("invalid request body"))
		return
	}
	if len(req.Atoms) == 0 {
		writeJSON(w, http.StatusBadRequest, errorResponse("atoms array is required"))
		return
	}

	tenantID, userID, err := extractTenantAndUser(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errorResponse("invalid tenant"))
		return
	}

	inputs := make([]*domain.CreateAtomInput, 0, len(req.Atoms))
	for _, a := range req.Atoms {
		inputs = append(inputs, &domain.CreateAtomInput{
			TenantID:          tenantID,
			UserID:            userID,
			AtomType:          domain.AtomType(a.AtomType),
			Title:             a.Title,
			ContentMarkdown:   a.ContentMarkdown,
			ContentPlaintext:  a.ContentText,
			SourceConnectorID: a.SourceConnector,
			SourceURI:         a.SourceURI,
		})
	}

	atoms, duplicates, err := h.ingestSvc.BatchIngest(r.Context(), inputs)
	if err != nil {
		h.logger.Error().Err(err).Msg("batch ingest failed")
		writeJSON(w, http.StatusInternalServerError, errorResponse("batch ingest failed"))
		return
	}
	if atoms == nil {
		atoms = []*domain.KnowledgeAtom{}
	}

	writeJSON(w, http.StatusCreated, map[string]interface{}{
		"atoms":      atoms,
		"created":    len(atoms),
		"duplicates": duplicates,
	})
}

func (h *HTTPHandler) handleSearch(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	query := q.Get("q")
	if query == "" {
		writeJSON(w, http.StatusBadRequest, errorResponse("query parameter 'q' is required"))
		return
	}

	tenantID, _, err := extractTenantAndUser(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errorResponse("invalid tenant"))
		return
	}

	mode := domain.SearchMode(q.Get("mode"))
	if mode == "" {
		mode = domain.SearchModeHybrid
	}

	filter := domain.SearchFilter{
		TenantID:   tenantID,
		Query:      query,
		SearchMode: mode,
		Limit:      parseIntParam(q.Get("limit"), 20),
		Offset:     parseIntParam(q.Get("offset"), 0),
	}

	results, total, err := h.searchSvc.Search(r.Context(), filter)
	if err != nil {
		h.logger.Error().Err(err).Msg("search failed")
		writeJSON(w, http.StatusInternalServerError, errorResponse("search failed"))
		return
	}
	if results == nil {
		results = []*domain.SearchResult{}
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"results": results,
		"total":   total,
		"query":   query,
		"mode":    mode,
	})
}

func (h *HTTPHandler) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// --- Helpers ---

func errorResponse(msg string) map[string]string {
	return map[string]string{"error": msg}
}

func extractTenantAndUser(r *http.Request) (uuid.UUID, uuid.UUID, error) {
	tenantID, ok := r.Context().Value("tenant_id").(string)
	if !ok || tenantID == "" {
		tenantID = "00000000-0000-0000-0000-000000000001"
	}
	tid, err := uuid.Parse(tenantID)
	if err != nil {
		return uuid.Nil, uuid.Nil, err
	}

	// Default dev user if not provided
	userIDStr := r.Header.Get("X-User-ID")
	if userIDStr == "" {
		userIDStr = "00000000-0000-0000-0000-000000000001"
	}
	uid, err := uuid.Parse(userIDStr)
	if err != nil {
		return uuid.Nil, uuid.Nil, err
	}

	return tid, uid, nil
}

func parseIntParam(s string, fallback int) int {
	if s == "" {
		return fallback
	}
	var v int
	if _, err := fmt.Sscanf(s, "%d", &v); err != nil {
		return fallback
	}
	return v
}

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

// CORSMiddleware for development.
func CORSMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PATCH, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Tenant-ID, X-User-ID")
		if r.Method == "OPTIONS" {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// TenantMiddleware extracts tenant context from the request.
func TenantMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tenantID := r.Header.Get("X-Tenant-ID")
		if tenantID == "" {
			tenantID = "00000000-0000-0000-0000-000000000001"
		}
		ctx := context.WithValue(r.Context(), "tenant_id", tenantID)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}