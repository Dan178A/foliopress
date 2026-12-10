// Package api expone el compilador y el almacén de activos por HTTP.
package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Dan178A/foliopress/server/internal/assets"
	"github.com/Dan178A/foliopress/server/internal/compiler"
	"github.com/Dan178A/foliopress/server/internal/contract"
	"github.com/Dan178A/foliopress/server/internal/id"
)

// Options configura la API.
type Options struct {
	// MaxBodyBytes limita el JSON de un documento (por defecto 2 MiB).
	MaxBodyBytes int64
	// CORSOrigins es la lista de orígenes permitidos; vacía o con "*" permite
	// cualquiera (adecuado para desarrollo local).
	CORSOrigins []string
}

// DefaultMaxBodyBytes es el límite por defecto del JSON de un documento.
const DefaultMaxBodyBytes int64 = 2 << 20

// Server agrupa las dependencias de la API.
type Server struct {
	compiler *compiler.Compiler
	assets   *assets.Store
	maxBody  int64
	cors     []string

	mu      sync.RWMutex
	reports map[string]*report
}

type report struct {
	doc     *contract.Document
	created time.Time
	updated time.Time
}

// New crea el servidor HTTP.
func New(c *compiler.Compiler, a *assets.Store, opts Options) *Server {
	maxBody := opts.MaxBodyBytes
	if maxBody <= 0 {
		maxBody = DefaultMaxBodyBytes
	}
	return &Server{
		compiler: c,
		assets:   a,
		maxBody:  maxBody,
		cors:     opts.CORSOrigins,
		reports:  map[string]*report{},
	}
}

// Handler devuelve el mux con todos los endpoints y middlewares.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", s.handleHealth)
	mux.HandleFunc("POST /api/v1/reports", s.handleCreateReport)
	mux.HandleFunc("GET /api/v1/reports/{id}", s.handleGetReport)
	mux.HandleFunc("PUT /api/v1/reports/{id}", s.handleUpdateReport)
	mux.HandleFunc("GET /api/v1/reports/{id}/preview.pdf", s.handlePreview)
	mux.HandleFunc("GET /api/v1/reports/{id}/export.docx", s.handleExportDOCX)
	mux.HandleFunc("POST /api/v1/assets", s.handleUploadAsset)
	mux.HandleFunc("GET /api/v1/assets/{id}", s.handleGetAsset)
	return s.recoverer(s.corsMiddleware(mux))
}

// --- Middlewares ----------------------------------------------------------

func (s *Server) recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				log.Printf("api: pánico en %s %s: %v", r.Method, r.URL.Path, rec)
				writeError(w, http.StatusInternalServerError, "error interno del servidor", nil)
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func (s *Server) corsMiddleware(next http.Handler) http.Handler {
	allowAll := len(s.cors) == 0
	for _, o := range s.cors {
		if o == "*" {
			allowAll = true
		}
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if allowAll {
			w.Header().Set("Access-Control-Allow-Origin", "*")
		} else if origin != "" {
			for _, allowed := range s.cors {
				if strings.EqualFold(strings.TrimRight(allowed, "/"), strings.TrimRight(origin, "/")) {
					w.Header().Set("Access-Control-Allow-Origin", origin)
					w.Header().Add("Vary", "Origin")
					break
				}
			}
		}
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		w.Header().Set("Access-Control-Max-Age", "600")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// --- Handlers -------------------------------------------------------------

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status":  "ok",
		"service": "foliopress-server",
		"typst":   s.compiler != nil && s.compiler.Available(),
	})
}

func (s *Server) handleCreateReport(w http.ResponseWriter, r *http.Request) {
	doc, ok := s.decodeReport(w, r)
	if !ok {
		return
	}
	newID, err := id.New()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "no se pudo generar el identificador", nil)
		return
	}
	now := time.Now().UTC()
	s.mu.Lock()
	s.reports[newID] = &report{doc: doc, created: now, updated: now}
	s.mu.Unlock()

	w.Header().Set("Location", "/api/v1/reports/"+newID)
	writeJSON(w, http.StatusCreated, map[string]string{
		"id":         newID,
		"previewUrl": "/api/v1/reports/" + newID + "/preview.pdf",
	})
}

func (s *Server) handleGetReport(w http.ResponseWriter, r *http.Request) {
	rep, ok := s.lookup(w, r.PathValue("id"))
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, rep.doc)
}

func (s *Server) handleUpdateReport(w http.ResponseWriter, r *http.Request) {
	repID := r.PathValue("id")
	s.mu.RLock()
	_, exists := s.reports[repID]
	s.mu.RUnlock()
	if !exists {
		writeError(w, http.StatusNotFound, "informe no encontrado", nil)
		return
	}
	doc, ok := s.decodeReport(w, r)
	if !ok {
		return
	}
	s.mu.Lock()
	if current, still := s.reports[repID]; still {
		current.doc = doc
		current.updated = time.Now().UTC()
	}
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]string{"id": repID})
}

func (s *Server) handlePreview(w http.ResponseWriter, r *http.Request) {
	rep, ok := s.lookup(w, r.PathValue("id"))
	if !ok {
		return
	}
	if s.compiler == nil {
		writeError(w, http.StatusServiceUnavailable, "el compilador no está configurado", nil)
		return
	}
	result, err := s.compiler.Compile(r.Context(), rep.doc)
	if err != nil {
		s.writeCompileError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Length", strconv.Itoa(len(result.PDF)))
	w.Header().Set("Content-Disposition", `inline; filename="informe.pdf"`)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-FolioPress-Pages", strconv.Itoa(result.Pages))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(result.PDF)
}

func (s *Server) handleExportDOCX(w http.ResponseWriter, r *http.Request) {
	rep, ok := s.lookup(w, r.PathValue("id"))
	if !ok {
		return
	}
	if s.compiler == nil {
		writeError(w, http.StatusServiceUnavailable, "el compilador no está configurado", nil)
		return
	}
	data, err := s.compiler.ExportDOCX(rep.doc)
	if err != nil {
		s.writeCompileError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.wordprocessingml.document")
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	w.Header().Set("Content-Disposition", `attachment; filename="informe.docx"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (s *Server) handleUploadAsset(w http.ResponseWriter, r *http.Request) {
	if s.assets == nil {
		writeError(w, http.StatusServiceUnavailable, "el almacén de activos no está configurado", nil)
		return
	}
	limit := s.assets.MaxBytes() + (1 << 20) // margen para el resto del multipart
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	if err := r.ParseMultipartForm(s.assets.MaxBytes()); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			writeError(w, http.StatusRequestEntityTooLarge, "la imagen supera el tamaño máximo", nil)
			return
		}
		writeError(w, http.StatusBadRequest, "no se pudo leer el formulario multipart: "+err.Error(), nil)
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "falta el campo de archivo \"file\"", nil)
		return
	}
	defer file.Close()

	asset, err := s.assets.Put(header.Filename, file)
	if err != nil {
		switch {
		case errors.Is(err, assets.ErrTooLarge):
			writeError(w, http.StatusRequestEntityTooLarge, err.Error(), nil)
		case errors.Is(err, assets.ErrUnsupportedType):
			writeError(w, http.StatusUnsupportedMediaType, err.Error(), nil)
		case errors.Is(err, assets.ErrEmpty):
			writeError(w, http.StatusBadRequest, err.Error(), nil)
		default:
			writeError(w, http.StatusInternalServerError, "no se pudo guardar la imagen", nil)
		}
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"id":        asset.ID,
		"ext":       asset.Ext,
		"name":      asset.Name,
		"sizeBytes": asset.Size,
		"url":       "/api/v1/assets/" + asset.ID,
	})
}

func (s *Server) handleGetAsset(w http.ResponseWriter, r *http.Request) {
	if s.assets == nil {
		writeError(w, http.StatusServiceUnavailable, "el almacén de activos no está configurado", nil)
		return
	}
	rc, asset, err := s.assets.OpenAsset(r.PathValue("id"))
	if err != nil {
		// Un identificador inválido y uno desconocido reciben la misma
		// respuesta para no revelar información del almacén.
		writeError(w, http.StatusNotFound, "activo no encontrado", nil)
		return
	}
	defer rc.Close()
	w.Header().Set("Content-Type", asset.ContentType())
	w.Header().Set("Content-Length", strconv.FormatInt(asset.Size, 10))
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	w.Header().Set("ETag", `"`+asset.ID+`"`)
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, rc)
}

// --- Auxiliares -----------------------------------------------------------

func (s *Server) lookup(w http.ResponseWriter, reportID string) (*report, bool) {
	if !contract.ValidID(reportID) {
		writeError(w, http.StatusNotFound, "informe no encontrado", nil)
		return nil, false
	}
	s.mu.RLock()
	rep, ok := s.reports[reportID]
	s.mu.RUnlock()
	if !ok {
		writeError(w, http.StatusNotFound, "informe no encontrado", nil)
		return nil, false
	}
	return rep, true
}

func (s *Server) decodeReport(w http.ResponseWriter, r *http.Request) (*contract.Document, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, s.maxBody)
	data, err := io.ReadAll(r.Body)
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			writeError(w, http.StatusRequestEntityTooLarge, "el documento supera el tamaño máximo permitido", nil)
			return nil, false
		}
		writeError(w, http.StatusBadRequest, "no se pudo leer el cuerpo de la petición", nil)
		return nil, false
	}
	doc, err := contract.DecodeDocument(data)
	if err != nil {
		var ve *contract.ValidationError
		if errors.As(err, &ve) {
			writeJSON(w, http.StatusBadRequest, map[string]any{
				"error":  "documento inválido",
				"issues": ve.Issues,
			})
			return nil, false
		}
		writeError(w, http.StatusBadRequest, err.Error(), nil)
		return nil, false
	}
	return doc, true
}

func (s *Server) writeCompileError(w http.ResponseWriter, err error) {
	var ve *contract.ValidationError
	if errors.As(err, &ve) {
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"error":  "documento inválido",
			"issues": ve.Issues,
		})
		return
	}
	if errors.Is(err, compiler.ErrTypstNotFound) {
		writeError(w, http.StatusServiceUnavailable, err.Error(), nil)
		return
	}
	var ce *compiler.CompileError
	if errors.As(err, &ce) {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
			"error":  "no se pudo compilar el documento",
			"detail": ce.Error(),
		})
		return
	}
	var ae *compiler.AssetError
	if errors.As(err, &ae) {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
			"error":  "no se pudo resolver una imagen del documento",
			"detail": ae.Error(),
		})
		return
	}
	writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": "no se pudo generar el documento", "detail": err.Error()})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(payload)
}

func writeError(w http.ResponseWriter, status int, message string, issues []contract.Issue) {
	body := map[string]any{"error": message}
	if len(issues) > 0 {
		body["issues"] = issues
	}
	writeJSON(w, status, body)
}

// String permite depurar la configuración del servidor.
func (s *Server) String() string {
	return fmt.Sprintf("api(reports=%d)", len(s.reports))
}
