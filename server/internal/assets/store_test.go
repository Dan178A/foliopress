package assets

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Dan178A/foliopress/server/internal/contract"
)

func pngBytes(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 4, 3))
	for y := 0; y < 3; y++ {
		for x := 0; x < 4; x++ {
			img.Set(x, y, color.RGBA{R: uint8(x * 40), G: uint8(y * 60), B: 120, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("no se pudo generar el PNG de prueba: %v", err)
	}
	return buf.Bytes()
}

func newStore(t *testing.T) *Store {
	t.Helper()
	s, err := NewStore(t.TempDir(), 0)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	return s
}

func TestPutAndOpen(t *testing.T) {
	s := newStore(t)
	data := pngBytes(t)
	a, err := s.Put("foto de obra.png", bytes.NewReader(data))
	if err != nil {
		t.Fatalf("Put: %v", err)
	}
	if !contract.ValidID(a.ID) {
		t.Fatalf("el identificador %q no es un UUID v4", a.ID)
	}
	if a.Ext != ".png" || a.Size != int64(len(data)) {
		t.Fatalf("metadatos inesperados: %+v", a)
	}

	rc, got, err := s.OpenAsset(a.ID)
	if err != nil {
		t.Fatalf("OpenAsset: %v", err)
	}
	defer rc.Close()
	back, err := io.ReadAll(rc)
	if err != nil {
		t.Fatalf("leer activo: %v", err)
	}
	if !bytes.Equal(back, data) {
		t.Fatal("el contenido recuperado no coincide")
	}
	if got.ID != a.ID {
		t.Fatalf("id recuperado %q != %q", got.ID, a.ID)
	}

	// El archivo en disco lleva el UUID, nunca el nombre del cliente.
	if _, err := os.Stat(filepath.Join(s.Dir(), a.ID+".png")); err != nil {
		t.Fatalf("no existe el archivo con nombre seguro: %v", err)
	}
}

func TestOpenAssetRejectsTraversal(t *testing.T) {
	s := newStore(t)
	// Canario fuera del almacén: si el path traversal funcionara, se leería.
	parent := filepath.Dir(s.Dir())
	canary := filepath.Join(parent, "canario.png")
	if err := os.WriteFile(canary, []byte("secreto"), 0o600); err != nil {
		t.Fatalf("no se pudo crear el canario: %v", err)
	}
	t.Cleanup(func() { os.Remove(canary) })

	attacks := []string{
		"../canario.png",
		"../../canario.png",
		"..\\..\\canario.png",
		filepath.Join(parent, "canario.png"),
		canary,
		`C:\Windows\win.ini`,
		"/etc/passwd",
		"../" + "6f0c4a2e-1d9b-4c3a-8f27-9e5d4b1a7c02.png",
		"6f0c4a2e-1d9b-4c3a-8f27-9e5d4b1a7c02/../../canario.png",
		"",
	}
	for _, attack := range attacks {
		if rc, _, err := s.OpenAsset(attack); err == nil {
			rc.Close()
			t.Errorf("OpenAsset(%q) no debería permitir la lectura", attack)
		}
	}
}

func TestOpenAssetUnknown(t *testing.T) {
	s := newStore(t)
	_, _, err := s.OpenAsset("6f0c4a2e-1d9b-4c3a-8f27-9e5d4b1a7c02")
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("se esperaba ErrNotFound, se obtuvo %v", err)
	}
	if s.Has("6f0c4a2e-1d9b-4c3a-8f27-9e5d4b1a7c02") {
		t.Fatal("Has no debería encontrar un activo inexistente")
	}
}

func TestPutSanitizesFilename(t *testing.T) {
	s := newStore(t)
	a, err := s.Put("../../evil.png", bytes.NewReader(pngBytes(t)))
	if err != nil {
		t.Fatalf("Put: %v", err)
	}
	if strings.ContainsAny(a.Name, `/\`) || a.Name != "evil.png" {
		t.Fatalf("nombre saneado inesperado: %q", a.Name)
	}
	entries, err := os.ReadDir(s.Dir())
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.Name() == "evil.png" {
			t.Fatal("se usó el nombre original para el archivo en disco")
		}
		if !strings.HasPrefix(e.Name(), a.ID) {
			t.Fatalf("archivo inesperado en el almacén: %s", e.Name())
		}
	}
	// Nada se escribió fuera del directorio del almacén.
	if _, err := os.Stat(filepath.Join(filepath.Dir(filepath.Dir(s.Dir())), "evil.png")); err == nil {
		t.Fatal("el archivo escapó del almacén")
	}
}

func TestPutRejectsUnsupportedTypes(t *testing.T) {
	s := newStore(t)
	cases := map[string][]byte{
		"logo.svg":  []byte(`<svg xmlns="http://www.w3.org/2000/svg"></svg>`),
		"nota.png":  []byte("esto no es una imagen"),
		"foto.gif":  []byte("GIF89a"),
		"foto.webp": []byte("RIFF0000WEBP"),
		"sin_ext":   pngBytes(t),
	}
	for name, data := range cases {
		if _, err := s.Put(name, bytes.NewReader(data)); !errors.Is(err, ErrUnsupportedType) {
			t.Errorf("Put(%q) = %v; se esperaba ErrUnsupportedType", name, err)
		}
	}
}

func TestPutRejectsEmptyAndOversized(t *testing.T) {
	s, err := NewStore(t.TempDir(), 128)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Put("vacio.png", bytes.NewReader(nil)); !errors.Is(err, ErrEmpty) {
		t.Fatalf("se esperaba ErrEmpty, se obtuvo %v", err)
	}
	big := append(pngBytes(t), make([]byte, 512)...)
	if _, err := s.Put("grande.png", bytes.NewReader(big)); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("se esperaba ErrTooLarge, se obtuvo %v", err)
	}
}

func TestAssetContentType(t *testing.T) {
	cases := map[string]string{".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".webp": ""}
	for ext, want := range cases {
		if got := (Asset{Ext: ext}).ContentType(); got != want {
			t.Errorf("ContentType(%q) = %q; se esperaba %q", ext, got, want)
		}
	}
}

func TestNewStoreRequiresDir(t *testing.T) {
	if _, err := NewStore("", 0); err == nil {
		t.Fatal("se esperaba error con un directorio vacío")
	}
}
