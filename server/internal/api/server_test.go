package api

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/Dan178A/foliopress/server/internal/assets"
	"github.com/Dan178A/foliopress/server/internal/compiler"
	"github.com/Dan178A/foliopress/server/internal/contract"
)

type testAPI struct {
	ts    *httptest.Server
	store *assets.Store
	srv   *Server
}

func newTestAPI(t *testing.T, maxBody int64) *testAPI {
	t.Helper()
	store, err := assets.NewStore(t.TempDir(), 0)
	if err != nil {
		t.Fatalf("assets: %v", err)
	}
	bin := ""
	if p, err := exec.LookPath("typst"); err == nil {
		bin = p
	}
	c, err := compiler.New(store, compiler.Options{TypstBin: bin})
	if err != nil {
		t.Fatalf("compiler: %v", err)
	}
	srv := New(c, store, Options{MaxBodyBytes: maxBody})
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	return &testAPI{ts: ts, store: store, srv: srv}
}

func boolPtr(b bool) *bool { return &b }

func testDocument(title string) *contract.Document {
	return &contract.Document{
		Meta: contract.Meta{
			Title:     title,
			Author:    "Autora",
			PageSize:  contract.PageSizeA4,
			MarginsMm: contract.Margins{Top: 20, Right: 18, Bottom: 20, Left: 18},
			Cover:     boolPtr(false),
			Toc:       boolPtr(false),
		},
		Blocks: []contract.Block{
			{Type: contract.BlockHeading, Level: 1, Text: "Sección"},
			{Type: contract.BlockParagraph, Text: "Contenido del informe."},
		},
	}
}

func postJSON(t *testing.T, ts *httptest.Server, method, path string, payload any) (*http.Response, []byte) {
	t.Helper()
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequest(method, ts.URL+path, bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := ts.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	return resp, data
}

func do(t *testing.T, ts *httptest.Server, method, path string) (*http.Response, []byte) {
	t.Helper()
	req, err := http.NewRequest(method, ts.URL+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := ts.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	return resp, data
}

func pngBytes(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 6, 4))
	for y := 0; y < 4; y++ {
		for x := 0; x < 6; x++ {
			img.Set(x, y, color.RGBA{R: 10, G: uint8(x * 30), B: 200, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func upload(t *testing.T, ts *httptest.Server, filename string, data []byte) (*http.Response, []byte) {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	part, err := mw.CreateFormFile("file", filename)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/assets", &body)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	resp, err := ts.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	out, _ := io.ReadAll(resp.Body)
	return resp, out
}

func TestHealth(t *testing.T) {
	api := newTestAPI(t, 0)
	resp, body := do(t, api.ts, http.MethodGet, "/health")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("estado %d: %s", resp.StatusCode, body)
	}
	if !strings.Contains(string(body), "foliopress-server") {
		t.Fatalf("respuesta inesperada: %s", body)
	}
}

func TestReportLifecycle(t *testing.T) {
	api := newTestAPI(t, 0)
	resp, body := postJSON(t, api.ts, http.MethodPost, "/api/v1/reports", testDocument("Primero"))
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("crear: %d %s", resp.StatusCode, body)
	}
	var created struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(body, &created); err != nil {
		t.Fatal(err)
	}
	if !contract.ValidID(created.ID) {
		t.Fatalf("id inválido: %q", created.ID)
	}
	if resp.Header.Get("Location") != "/api/v1/reports/"+created.ID {
		t.Errorf("Location inesperado: %q", resp.Header.Get("Location"))
	}

	resp, body = do(t, api.ts, http.MethodGet, "/api/v1/reports/"+created.ID)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("obtener: %d %s", resp.StatusCode, body)
	}
	var got contract.Document
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatal(err)
	}
	if got.Meta.Title != "Primero" {
		t.Fatalf("título inesperado: %q", got.Meta.Title)
	}

	resp, body = postJSON(t, api.ts, http.MethodPut, "/api/v1/reports/"+created.ID, testDocument("Segundo"))
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("actualizar: %d %s", resp.StatusCode, body)
	}
	_, body = do(t, api.ts, http.MethodGet, "/api/v1/reports/"+created.ID)
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatal(err)
	}
	if got.Meta.Title != "Segundo" {
		t.Fatalf("la actualización no se guardó: %q", got.Meta.Title)
	}

	resp, _ = do(t, api.ts, http.MethodGet, "/api/v1/reports/6f0c4a2e-1d9b-4c3a-8f27-9e5d4b1a7c02")
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("informe inexistente: %d", resp.StatusCode)
	}
	resp, _ = do(t, api.ts, http.MethodGet, "/api/v1/reports/no-es-uuid")
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("id inválido: %d", resp.StatusCode)
	}
}

func TestCreateRejectsInvalidDocument(t *testing.T) {
	api := newTestAPI(t, 0)
	doc := testDocument("")
	resp, body := postJSON(t, api.ts, http.MethodPost, "/api/v1/reports", doc)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("estado %d: %s", resp.StatusCode, body)
	}
	var errBody struct {
		Error  string           `json:"error"`
		Issues []contract.Issue `json:"issues"`
	}
	if err := json.Unmarshal(body, &errBody); err != nil {
		t.Fatal(err)
	}
	if errBody.Error == "" || len(errBody.Issues) == 0 {
		t.Fatalf("respuesta de validación incompleta: %s", body)
	}

	req, _ := http.NewRequest(http.MethodPost, api.ts.URL+"/api/v1/reports", strings.NewReader("{roto"))
	req.Header.Set("Content-Type", "application/json")
	resp2, err := api.ts.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp2.Body.Close()
	if resp2.StatusCode != http.StatusBadRequest {
		t.Fatalf("JSON malformado: %d", resp2.StatusCode)
	}
}

func TestBodyLimit(t *testing.T) {
	api := newTestAPI(t, 128)
	resp, body := postJSON(t, api.ts, http.MethodPost, "/api/v1/reports", testDocument("Demasiado grande"))
	if resp.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("estado %d: %s", resp.StatusCode, body)
	}
}

func TestAssetUploadAndFetch(t *testing.T) {
	api := newTestAPI(t, 0)
	data := pngBytes(t)
	resp, body := upload(t, api.ts, "foto.png", data)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("subir: %d %s", resp.StatusCode, body)
	}
	var created struct {
		ID   string `json:"id"`
		Ext  string `json:"ext"`
		Size int64  `json:"sizeBytes"`
	}
	if err := json.Unmarshal(body, &created); err != nil {
		t.Fatal(err)
	}
	if !contract.ValidID(created.ID) || created.Ext != ".png" || created.Size != int64(len(data)) {
		t.Fatalf("metadatos inesperados: %+v", created)
	}

	resp, fetched := do(t, api.ts, http.MethodGet, "/api/v1/assets/"+created.ID)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("obtener activo: %d", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); ct != "image/png" {
		t.Fatalf("Content-Type inesperado: %q", ct)
	}
	if !bytes.Equal(fetched, data) {
		t.Fatal("la imagen devuelta no coincide")
	}

	for _, path := range []string{
		"/api/v1/assets/6f0c4a2e-1d9b-4c3a-8f27-9e5d4b1a7c02",
		"/api/v1/assets/..%2F..%2Fetc%2Fpasswd",
		"/api/v1/assets/%2E%2E%2Fwin.ini",
	} {
		resp, _ = do(t, api.ts, http.MethodGet, path)
		if resp.StatusCode != http.StatusNotFound {
			t.Errorf("%s devolvió %d; se esperaba 404", path, resp.StatusCode)
		}
	}
}

func TestAssetUploadRejections(t *testing.T) {
	api := newTestAPI(t, 0)
	if resp, body := upload(t, api.ts, "nota.txt", []byte("texto")); resp.StatusCode != http.StatusUnsupportedMediaType {
		t.Fatalf("txt: %d %s", resp.StatusCode, body)
	}
	if resp, body := upload(t, api.ts, "falsa.png", []byte("no es una imagen")); resp.StatusCode != http.StatusUnsupportedMediaType {
		t.Fatalf("png falso: %d %s", resp.StatusCode, body)
	}
	if resp, body := upload(t, api.ts, "vacia.png", nil); resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("vacía: %d %s", resp.StatusCode, body)
	}

	resp, err := api.ts.Client().Post(api.ts.URL+"/api/v1/assets", "multipart/form-data", strings.NewReader("nada"))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("sin archivo: %d", resp.StatusCode)
	}
}

func requireTypst(t *testing.T) {
	t.Helper()
	if os.Getenv("TYPST_BIN") != "" {
		return
	}
	if _, err := exec.LookPath("typst"); err != nil {
		t.Skip("Typst no disponible para pruebas de compilación: define TYPST_BIN o añade typst al PATH")
	}
}

func createReport(t *testing.T, api *testAPI, doc *contract.Document) string {
	t.Helper()
	resp, body := postJSON(t, api.ts, http.MethodPost, "/api/v1/reports", doc)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("crear: %d %s", resp.StatusCode, body)
	}
	var created struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(body, &created); err != nil {
		t.Fatal(err)
	}
	return created.ID
}

func TestPreviewPDF(t *testing.T) {
	requireTypst(t)
	api := newTestAPI(t, 0)
	id := createReport(t, api, testDocument("Vista previa"))

	resp, body := do(t, api.ts, http.MethodGet, "/api/v1/reports/"+id+"/preview.pdf")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("preview: %d %s", resp.StatusCode, body)
	}
	if ct := resp.Header.Get("Content-Type"); ct != "application/pdf" {
		t.Fatalf("Content-Type inesperado: %q", ct)
	}
	if !bytes.HasPrefix(body, []byte("%PDF-")) {
		t.Fatal("el cuerpo no es un PDF")
	}
	if resp.Header.Get("X-FolioPress-Pages") != "1" {
		t.Fatalf("páginas inesperadas: %q", resp.Header.Get("X-FolioPress-Pages"))
	}
	if !strings.Contains(resp.Header.Get("Content-Disposition"), "inline") {
		t.Errorf("Content-Disposition inesperado: %q", resp.Header.Get("Content-Disposition"))
	}
}

func TestPreviewUnknownReport(t *testing.T) {
	api := newTestAPI(t, 0)
	resp, _ := do(t, api.ts, http.MethodGet, "/api/v1/reports/6f0c4a2e-1d9b-4c3a-8f27-9e5d4b1a7c02/preview.pdf")
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("estado %d", resp.StatusCode)
	}
}

func TestPreviewMissingAssetIsUnprocessable(t *testing.T) {
	requireTypst(t)
	api := newTestAPI(t, 0)
	doc := testDocument("Con foto perdida")
	doc.Blocks = append(doc.Blocks, contract.Block{
		Type: contract.BlockPhotoGrid, Columns: 2,
		Items: []contract.PhotoItem{{AssetID: "6f0c4a2e-1d9b-4c3a-8f27-9e5d4b1a7c02", Caption: "Nada"}},
	})
	id := createReport(t, api, doc)
	resp, body := do(t, api.ts, http.MethodGet, "/api/v1/reports/"+id+"/preview.pdf")
	if resp.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("estado %d: %s", resp.StatusCode, body)
	}
	if !strings.Contains(string(body), "imagen") {
		t.Errorf("el error no explica el problema: %s", body)
	}
}

func TestExportDOCX(t *testing.T) {
	api := newTestAPI(t, 0)
	id := createReport(t, api, testDocument("Exportación"))
	resp, body := do(t, api.ts, http.MethodGet, "/api/v1/reports/"+id+"/export.docx")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("docx: %d %s", resp.StatusCode, body)
	}
	if !strings.HasPrefix(resp.Header.Get("Content-Type"), "application/vnd.openxmlformats") {
		t.Fatalf("Content-Type inesperado: %q", resp.Header.Get("Content-Type"))
	}
	if !bytes.HasPrefix(body, []byte("PK\x03\x04")) {
		t.Fatal("el cuerpo no es un ZIP OOXML")
	}
	if resp.Header.Get("Content-Disposition") != `attachment; filename="informe.docx"` {
		t.Errorf("Content-Disposition inesperado: %q", resp.Header.Get("Content-Disposition"))
	}
}

func TestCORS(t *testing.T) {
	api := newTestAPI(t, 0)
	req, _ := http.NewRequest(http.MethodOptions, api.ts.URL+"/api/v1/reports", nil)
	req.Header.Set("Origin", "http://localhost:3104")
	req.Header.Set("Access-Control-Request-Method", "POST")
	resp, err := api.ts.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("preflight: %d", resp.StatusCode)
	}
	if resp.Header.Get("Access-Control-Allow-Origin") != "*" {
		t.Fatalf("CORS inesperado: %q", resp.Header.Get("Access-Control-Allow-Origin"))
	}
	if !strings.Contains(resp.Header.Get("Access-Control-Allow-Methods"), "POST") {
		t.Fatalf("métodos CORS inesperados: %q", resp.Header.Get("Access-Control-Allow-Methods"))
	}
}
