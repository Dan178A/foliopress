package contract

import (
	"errors"
	"strings"
	"testing"
)

func validDocument() *Document {
	return &Document{
		Meta: Meta{
			Title:     "Informe de avance",
			Subtitle:  "Obra norte",
			Author:    "Ana Pérez",
			OrgName:   "Estudio Norte",
			Date:      "2026-03-04",
			PageSize:  PageSizeA4,
			MarginsMm: Margins{Top: 20, Right: 18, Bottom: 20, Left: 18},
		},
		Blocks: []Block{
			{Type: BlockHeading, Level: 1, Text: "Introducción"},
			{Type: BlockParagraph, Text: "Primer párrafo del informe."},
			{Type: BlockTable, Headers: []string{"Ítem", "Estado"}, Rows: [][]string{{"Cimientos", "OK"}}},
			{Type: BlockPageBreak},
			{Type: BlockPhotoGrid, Columns: 2, Items: []PhotoItem{{AssetID: "6f0c4a2e-1d9b-4c3a-8f27-9e5d4b1a7c02", Caption: "Fachada"}}},
		},
	}
}

func TestValidateValidDocument(t *testing.T) {
	if err := validDocument().Validate(); err != nil {
		t.Fatalf("se esperaba un documento válido, se obtuvo: %v", err)
	}
}

func assertIssue(t *testing.T, err error, path string) {
	t.Helper()
	var ve *ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("se esperaba *ValidationError, se obtuvo %T (%v)", err, err)
	}
	for _, is := range ve.Issues {
		if is.Path == path {
			return
		}
	}
	t.Fatalf("no hay problema en %q; problemas: %+v", path, ve.Issues)
}

func TestValidateMeta(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*Document)
		path   string
	}{
		{"título vacío", func(d *Document) { d.Meta.Title = "   " }, "meta.title"},
		{"tamaño desconocido", func(d *Document) { d.Meta.PageSize = "tabloide" }, "meta.pageSize"},
		{"fecha inválida", func(d *Document) { d.Meta.Date = "04/03/2026" }, "meta.date"},
		{"margen negativo", func(d *Document) { d.Meta.MarginsMm.Left = -2 }, "meta.marginsMm.left"},
		{"margen excesivo", func(d *Document) { d.Meta.MarginsMm.Right = 90 }, "meta.marginsMm.right"},
		{"página sin ancho útil", func(d *Document) {
			d.Meta.MarginsMm.Left = 80
			d.Meta.MarginsMm.Right = 80
		}, "meta.marginsMm"},
		{"separación de fotos fuera de rango", func(d *Document) {
			g := 25.0
			d.Meta.PhotoGapMm = &g
		}, "meta.photoGapMm"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			doc := validDocument()
			tc.mutate(doc)
			assertIssue(t, doc.Validate(), tc.path)
		})
	}
}

func TestValidateBlocks(t *testing.T) {
	cases := []struct {
		name  string
		block Block
		path  string
	}{
		{"tipo desconocido", Block{Type: "video"}, "blocks[0].type"},
		{"tipo vacío", Block{}, "blocks[0].type"},
		{"nivel fuera de rango", Block{Type: BlockHeading, Level: 4, Text: "H"}, "blocks[0].level"},
		{"encabezado vacío", Block{Type: BlockHeading, Level: 1}, "blocks[0].text"},
		{"encabezado con runs", Block{Type: BlockHeading, Level: 1, Text: "H", Runs: []Run{{Text: "H"}}}, "blocks[0].runs"},
		{"tabla sin columnas", Block{Type: BlockTable}, "blocks[0].headers"},
		{"tabla con demasiadas columnas", Block{Type: BlockTable, Headers: make([]string, 9)}, "blocks[0].headers"},
		{"tabla con fila desalineada", Block{Type: BlockTable, Headers: []string{"a", "b"}, Rows: [][]string{{"x"}}}, "blocks[0].rows[0]"},
		{"grilla de 4 columnas", Block{Type: BlockPhotoGrid, Columns: 4}, "blocks[0].columns"},
		{"grilla con id inválido", Block{Type: BlockPhotoGrid, Columns: 2, Items: []PhotoItem{{AssetID: "../../etc/passwd"}}}, "blocks[0].items[0].assetId"},
		{"texto de control", Block{Type: BlockParagraph, Text: "hola\x00mundo"}, "blocks[0].text"},
		{"salto de línea en título de tabla", Block{Type: BlockTable, Headers: []string{"a\nb"}}, "blocks[0].headers[0]"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			doc := validDocument()
			doc.Blocks = []Block{tc.block}
			assertIssue(t, doc.Validate(), tc.path)
		})
	}
}

func TestValidateCollectsMultipleIssues(t *testing.T) {
	doc := &Document{
		Meta:   Meta{PageSize: "a5"},
		Blocks: []Block{{Type: "nope"}, {Type: BlockHeading, Level: 9}},
	}
	err := doc.Validate()
	var ve *ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("se esperaba *ValidationError, se obtuvo %v", err)
	}
	if len(ve.Issues) < 4 {
		t.Fatalf("se esperaban al menos 4 problemas, hay %d: %+v", len(ve.Issues), ve.Issues)
	}
}

func TestValidateNilDocument(t *testing.T) {
	var doc *Document
	if err := doc.Validate(); err == nil {
		t.Fatal("un documento nulo debe ser inválido")
	}
}

func TestDecodeDocument(t *testing.T) {
	valid := []byte(`{"meta":{"title":"T","pageSize":"a4","marginsMm":{"top":20,"right":20,"bottom":20,"left":20}},"blocks":[]}`)
	if _, err := DecodeDocument(valid); err != nil {
		t.Fatalf("documento mínimo inesperadamente inválido: %v", err)
	}
	if _, err := DecodeDocument([]byte(`{"meta":`)); err == nil {
		t.Fatal("se esperaba error de JSON malformado")
	}
	if _, err := DecodeDocument(append(valid, []byte(`{"extra":true}`)...)); err == nil {
		t.Fatal("se esperaba error por contenido después del objeto raíz")
	}
	if _, err := DecodeDocument([]byte(`{"meta":{"title":"","pageSize":"a4"}}`)); err == nil {
		t.Fatal("se esperaba error de validación")
	}
}

func TestLongDate(t *testing.T) {
	cases := map[string]string{
		"2026-03-04": "4 de marzo de 2026",
		"2025-12-31": "31 de diciembre de 2025",
		"2024-01-01": "1 de enero de 2024",
	}
	for in, want := range cases {
		got, ok := LongDate(in)
		if !ok || got != want {
			t.Errorf("LongDate(%q) = %q, %v; se esperaba %q", in, got, ok, want)
		}
	}
	for _, bad := range []string{"", "2026-13-01", "04/03/2026", "2026-3-4"} {
		if _, ok := LongDate(bad); ok {
			t.Errorf("LongDate(%q) debería fallar", bad)
		}
	}
}

func TestPageGeometry(t *testing.T) {
	m := Meta{PageSize: PageSizeA4, MarginsMm: Margins{Top: 20, Right: 18, Bottom: 20, Left: 18}}
	if got := m.ContentWidthMm(); got != 174 {
		t.Fatalf("ancho útil = %v, se esperaba 174", got)
	}
	if got := m.ContentHeightMm(); got != 257 {
		t.Fatalf("alto útil = %v, se esperaba 257", got)
	}
	if got := m.PhotoCellWidthMm(2); got != 85 {
		t.Fatalf("celda de 2 columnas = %v, se esperaba 85", got)
	}
	if got := m.PhotoCellWidthMm(3); got < 55 || got > 56 {
		t.Fatalf("celda de 3 columnas = %v, se esperaba ~55.33", got)
	}
	if got := m.PhotoCellWidthMm(0); got != 0 {
		t.Fatalf("celda con 0 columnas = %v, se esperaba 0", got)
	}
	letter, ok := PageSize(PageSizeLetter)
	if !ok || letter.Width != 215.9 || letter.Height != 279.4 {
		t.Fatalf("tamaño letter incorrecto: %+v", letter)
	}
}

func TestDefaults(t *testing.T) {
	m := Meta{}
	if !m.CoverEnabled() || !m.TocEnabled() {
		t.Fatal("portada e índice deben estar activos por defecto")
	}
	if m.PhotoGap() != DefaultPhotoGap {
		t.Fatalf("separación por defecto = %v", m.PhotoGap())
	}
	no := false
	m.Cover = &no
	m.Toc = &no
	gap := 6.0
	m.PhotoGapMm = &gap
	if m.CoverEnabled() || m.TocEnabled() || m.PhotoGap() != 6 {
		t.Fatal("los valores explícitos no se respetan")
	}
}

func TestValidID(t *testing.T) {
	good := []string{
		"6f0c4a2e-1d9b-4c3a-8f27-9e5d4b1a7c02",
		"00000000-0000-4000-8000-000000000000",
	}
	for _, s := range good {
		if !ValidID(s) {
			t.Errorf("ValidID(%q) debería ser true", s)
		}
	}
	bad := []string{
		"", "../etc/passwd", "C:\\Windows\\win.ini",
		"6F0C4A2E-1D9B-4C3A-8F27-9E5D4B1A7C02", // mayúsculas
		"6f0c4a2e1d9b4c3a8f279e5d4b1a7c02",     // sin guiones
		"6f0c4a2e-1d9b-1c3a-8f27-9e5d4b1a7c02", // versión 1
		"6f0c4a2e-1d9b-4c3a-0f27-9e5d4b1a7c02", // variante inválida
		"6f0c4a2e-1d9b-4c3a-8f279-e5d4b1a7c02",
	}
	for _, s := range bad {
		if ValidID(s) {
			t.Errorf("ValidID(%q) debería ser false", s)
		}
	}
}

func TestValidationErrorMentionsPath(t *testing.T) {
	doc := validDocument()
	doc.Meta.PageSize = "a5"
	msg := doc.Validate().Error()
	if !strings.Contains(msg, "meta.pageSize") {
		t.Fatalf("el mensaje no menciona la ruta: %s", msg)
	}
}
