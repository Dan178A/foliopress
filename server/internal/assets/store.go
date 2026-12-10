// Package assets implementa el almacén de imágenes del servidor.
//
// Los activos se guardan en disco con un nombre derivado de un UUID generado
// por el servidor; el nombre original que envía el cliente nunca se usa como
// ruta. Además, toda lectura pasa por el índice interno, de modo que un
// identificador como "../../etc/passwd" no puede alcanzar el sistema de
// archivos: simplemente no existe en el índice.
package assets

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/Dan178A/foliopress/server/internal/contract"
	"github.com/Dan178A/foliopress/server/internal/id"
)

// DefaultMaxBytes es el tamaño máximo por defecto de una imagen: 8 MiB.
const DefaultMaxBytes int64 = 8 << 20

// Errores públicos del almacén.
var (
	ErrNotFound        = errors.New("activo no encontrado")
	ErrInvalidID       = errors.New("identificador de activo inválido")
	ErrEmpty           = errors.New("el archivo está vacío")
	ErrTooLarge        = errors.New("el archivo supera el tamaño máximo")
	ErrUnsupportedType = errors.New("tipo de imagen no admitido")
)

// Asset describe una imagen almacenada.
type Asset struct {
	ID   string `json:"id"`
	Ext  string `json:"ext"`       // ".png" o ".jpg"
	Name string `json:"name"`      // nombre original saneado, solo informativo
	Size int64  `json:"sizeBytes"` // tamaño en bytes
}

type entry struct {
	Asset
	path string
}

// Store es un almacén de imágenes seguro para uso concurrente.
type Store struct {
	dir      string
	maxBytes int64

	mu    sync.RWMutex
	index map[string]entry
}

// NewStore crea el directorio de almacenamiento si no existe. maxBytes<=0 usa
// DefaultMaxBytes.
func NewStore(dir string, maxBytes int64) (*Store, error) {
	if dir == "" {
		return nil, errors.New("assets: el directorio no puede estar vacío")
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, fmt.Errorf("assets: ruta inválida: %w", err)
	}
	if err := os.MkdirAll(abs, 0o750); err != nil {
		return nil, fmt.Errorf("assets: no se pudo crear el directorio: %w", err)
	}
	if maxBytes <= 0 {
		maxBytes = DefaultMaxBytes
	}
	return &Store{dir: abs, maxBytes: maxBytes, index: map[string]entry{}}, nil
}

// Dir devuelve el directorio absoluto del almacén.
func (s *Store) Dir() string { return s.dir }

// MaxBytes devuelve el límite de tamaño configurado.
func (s *Store) MaxBytes() int64 { return s.maxBytes }

// Put valida y guarda una imagen. El nombre de archivo se usa solo para
// deducir la extensión; la ruta final se compone con un UUID del servidor.
func (s *Store) Put(filename string, r io.Reader) (Asset, error) {
	ext := strings.ToLower(filepath.Ext(filepath.Base(filename)))
	contentType, ok := contentTypeForExt(ext)
	if !ok {
		return Asset{}, fmt.Errorf("%w: extensión %q (se admite .png, .jpg y .jpeg)", ErrUnsupportedType, ext)
	}

	data, err := io.ReadAll(io.LimitReader(r, s.maxBytes+1))
	if err != nil {
		return Asset{}, fmt.Errorf("assets: no se pudo leer el archivo: %w", err)
	}
	if len(data) == 0 {
		return Asset{}, ErrEmpty
	}
	if int64(len(data)) > s.maxBytes {
		return Asset{}, fmt.Errorf("%w: máximo %d bytes", ErrTooLarge, s.maxBytes)
	}
	if detected := http.DetectContentType(data); detected != contentType {
		return Asset{}, fmt.Errorf("%w: el contenido es %q y la extensión indica %q", ErrUnsupportedType, detected, contentType)
	}

	newID, err := id.New()
	if err != nil {
		return Asset{}, fmt.Errorf("assets: no se pudo generar el identificador: %w", err)
	}
	path := filepath.Join(s.dir, newID+ext)

	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return Asset{}, fmt.Errorf("assets: no se pudo crear el archivo: %w", err)
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		os.Remove(path)
		return Asset{}, fmt.Errorf("assets: no se pudo escribir el archivo: %w", err)
	}
	if err := f.Close(); err != nil {
		os.Remove(path)
		return Asset{}, fmt.Errorf("assets: no se pudo cerrar el archivo: %w", err)
	}

	a := Asset{ID: newID, Ext: ext, Name: sanitizeName(filepath.Base(filename)), Size: int64(len(data))}
	s.mu.Lock()
	s.index[newID] = entry{Asset: a, path: path}
	s.mu.Unlock()
	return a, nil
}

// OpenAsset abre un activo por identificador. Nunca construye una ruta a
// partir de la entrada del usuario.
func (s *Store) OpenAsset(assetID string) (io.ReadCloser, Asset, error) {
	if !contract.ValidID(assetID) {
		return nil, Asset{}, ErrInvalidID
	}
	s.mu.RLock()
	e, ok := s.index[assetID]
	s.mu.RUnlock()
	if !ok {
		return nil, Asset{}, ErrNotFound
	}
	f, err := os.Open(e.path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, Asset{}, ErrNotFound
		}
		return nil, Asset{}, fmt.Errorf("assets: no se pudo abrir el activo: %w", err)
	}
	return f, e.Asset, nil
}

// Has indica si un activo existe en el índice.
func (s *Store) Has(assetID string) bool {
	if !contract.ValidID(assetID) {
		return false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	_, ok := s.index[assetID]
	return ok
}

// ContentType devuelve el tipo MIME de un activo.
func (a Asset) ContentType() string {
	ct, _ := contentTypeForExt(a.Ext)
	return ct
}

func contentTypeForExt(ext string) (string, bool) {
	switch ext {
	case ".png":
		return "image/png", true
	case ".jpg", ".jpeg":
		return "image/jpeg", true
	}
	return "", false
}

// sanitizeName elimina componentes de ruta y caracteres de control del nombre
// original, que es meramente informativo.
func sanitizeName(name string) string {
	name = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f || r == '/' || r == '\\' {
			return -1
		}
		return r
	}, name)
	name = strings.TrimSpace(name)
	if name == "" {
		return "imagen"
	}
	runes := []rune(name)
	if len(runes) > 120 {
		return string(runes[:120])
	}
	return name
}
