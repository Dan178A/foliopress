package docx

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"image"
	"image/color"
	"image/png"
	"io"
	"strings"
	"testing"

	"github.com/Dan178A/foliopress/server/internal/assets"
	"github.com/Dan178A/foliopress/server/internal/contract"
)

func pngBytes(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 10, 5))
	for y := 0; y < 5; y++ {
		for x := 0; x < 10; x++ {
			img.Set(x, y, color.RGBA{R: 200, G: uint8(x * 20), B: 40, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("png: %v", err)
	}
	return buf.Bytes()
}

func newStore(t *testing.T) *assets.Store {
	t.Helper()
	s, err := assets.NewStore(t.TempDir(), 0)
	if err != nil {
		t.Fatalf("assets.NewStore: %v", err)
	}
	return s
}

func fullDocument(t *testing.T, assetID string) *contract.Document {
	t.Helper()
	yes := true
	return &contract.Document{
		Meta: contract.Meta{
			Title:     "Informe anual",
			Subtitle:  "Resumen ejecutivo",
			Author:    "María Solís",
			OrgName:   "Oficina Técnica",
			Date:      "2026-05-09",
			PageSize:  contract.PageSizeA4,
			MarginsMm: contract.Margins{Top: 20, Right: 18, Bottom: 20, Left: 18},
			Cover:     &yes,
			Toc:       &yes,
		},
		Blocks: []contract.Block{
			{Type: contract.BlockHeading, Level: 1, Text: "Introducción"},
			{Type: contract.BlockParagraph, Runs: []contract.Run{
				{Text: "Texto "},
				{Text: "en negrita", Bold: true},
				{Text: " y "},
				{Text: "cursiva", Italic: true},
			}},
			{Type: contract.BlockTable, Headers: []string{"Ítem", "Valor"}, Rows: [][]string{{"Célula & especial", "12"}, {"<etiqueta>", "34"}}},
			{Type: contract.BlockPageBreak},
			{Type: contract.BlockPhotoGrid, Columns: 2, Items: []contract.PhotoItem{
				{AssetID: assetID, Caption: "Vista general"},
			}},
		},
	}
}

func TestExportCreatesValidPackage(t *testing.T) {
	store := newStore(t)
	asset, err := store.Put("foto.png", bytes.NewReader(pngBytes(t)))
	if err != nil {
		t.Fatal(err)
	}
	doc := fullDocument(t, asset.ID)

	data, err := Export(doc, store)
	if err != nil {
		t.Fatalf("Export: %v", err)
	}
	if !bytes.HasPrefix(data, []byte("PK\x03\x04")) {
		t.Fatal("el .docx no empieza con la firma ZIP")
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("ZIP inválido: %v", err)
	}
	files := map[string][]byte{}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatalf("abrir %s: %v", f.Name, err)
		}
		content, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			t.Fatalf("leer %s: %v", f.Name, err)
		}
		files[f.Name] = content
	}
	required := []string{
		"[Content_Types].xml", "_rels/.rels", "word/document.xml",
		"word/styles.xml", "word/_rels/document.xml.rels",
		"docProps/core.xml", "docProps/app.xml", "word/media/image1.png",
	}
	for _, name := range required {
		if _, ok := files[name]; !ok {
			t.Errorf("falta la parte %s", name)
		}
	}
	for name, content := range files {
		if !strings.HasSuffix(name, ".xml") && !strings.HasSuffix(name, ".rels") {
			continue
		}
		var raw struct {
			XMLName xml.Name
		}
		if err := xml.Unmarshal(content, &raw); err != nil {
			t.Errorf("%s no es XML bien formado: %v", name, err)
		}
	}

	docXML := string(files["word/document.xml"])
	for _, want := range []string{
		`<w:tbl>`,                     // tabla
		`w:type="page"`,               // salto de página
		`Informe anual`,               // portada
		`Introducción`,                // encabezado
		`<w:b/>`,                      // run en negrita
		`<w:i/>`,                      // run en cursiva
		`Célula &amp; especial`,       // escape XML
		`&lt;etiqueta&gt;`,            // escape de < >
		`r:embed="rIdImg1"`,           // relación de imagen
		`Actualiza el índice en Word`, // campo TOC
		`Vista general`,               // pie de foto
	} {
		if !strings.Contains(docXML, want) {
			t.Errorf("document.xml no contiene %q", want)
		}
	}
	if !strings.Contains(string(files["docProps/core.xml"]), "María Solís") {
		t.Error("core.xml no contiene el autor")
	}
	if !strings.Contains(string(files["word/_rels/document.xml.rels"]), "media/image1.png") {
		t.Error("document.xml.rels no referencia la imagen")
	}
}

func TestExportIsDeterministic(t *testing.T) {
	store := newStore(t)
	asset, err := store.Put("foto.png", bytes.NewReader(pngBytes(t)))
	if err != nil {
		t.Fatal(err)
	}
	doc := fullDocument(t, asset.ID)
	first, err := Export(doc, store)
	if err != nil {
		t.Fatal(err)
	}
	second, err := Export(doc, store)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(first, second) {
		t.Fatalf("dos exportaciones difieren (%d y %d bytes)", len(first), len(second))
	}
}

func TestExportWithoutPhotosNeedsNoProvider(t *testing.T) {
	doc := &contract.Document{
		Meta: contract.Meta{
			Title: "Sin fotos", PageSize: contract.PageSizeLetter,
			MarginsMm: contract.Margins{Top: 15, Right: 15, Bottom: 15, Left: 15},
		},
		Blocks: []contract.Block{
			{Type: contract.BlockHeading, Level: 2, Text: "Solo texto"},
			{Type: contract.BlockParagraph, Text: "Línea uno\nLínea dos"},
		},
	}
	data, err := Export(doc, nil)
	if err != nil {
		t.Fatalf("Export: %v", err)
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	var docPart string
	for _, f := range zr.File {
		if f.Name == "word/document.xml" {
			rc, _ := f.Open()
			b, _ := io.ReadAll(rc)
			rc.Close()
			docPart = string(b)
		}
	}
	if !strings.Contains(docPart, "<w:br/>") {
		t.Error("el salto de línea interno no se convirtió en w:br")
	}
	if !strings.Contains(docPart, `w:w="12240"`) {
		t.Error("el tamaño letter no se aplicó a sectPr")
	}
}

func TestExportMissingAsset(t *testing.T) {
	store := newStore(t)
	doc := &contract.Document{
		Meta: contract.Meta{
			Title: "Con foto", PageSize: contract.PageSizeA4,
			MarginsMm: contract.Margins{Top: 20, Right: 20, Bottom: 20, Left: 20},
		},
		Blocks: []contract.Block{{
			Type: contract.BlockPhotoGrid, Columns: 2,
			Items: []contract.PhotoItem{{AssetID: "6f0c4a2e-1d9b-4c3a-8f27-9e5d4b1a7c02"}},
		}},
	}
	if _, err := Export(doc, store); err == nil {
		t.Fatal("se esperaba un error al faltar el activo")
	}
}

func TestExportRejectsInvalidDocument(t *testing.T) {
	doc := &contract.Document{Meta: contract.Meta{PageSize: "a4", MarginsMm: contract.Margins{Top: 20, Right: 20, Bottom: 20, Left: 20}}}
	_, err := Export(doc, nil)
	var ve *contract.ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("se esperaba *ValidationError, se obtuvo %v", err)
	}
}
