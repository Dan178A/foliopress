package compiler

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Dan178A/foliopress/server/internal/assets"
	"github.com/Dan178A/foliopress/server/internal/contract"
	"github.com/Dan178A/foliopress/server/internal/pdfread"
)

// testEnv crea un compilador con almacén temporal y salta el test si Typst no
// está disponible en la máquina.
func testEnv(t *testing.T) (*Compiler, *assets.Store) {
	t.Helper()
	store, err := assets.NewStore(t.TempDir(), 0)
	if err != nil {
		t.Fatalf("almacén: %v", err)
	}
	bin := os.Getenv("TYPST_BIN")
	if bin == "" {
		if p, err := exec.LookPath("typst"); err == nil {
			bin = p
		}
	}
	if bin == "" {
		t.Skip("Typst no disponible: define TYPST_BIN o añade typst al PATH")
	}
	c, err := New(store, Options{TypstBin: bin, Timeout: 60 * time.Second})
	if err != nil {
		t.Fatalf("compilador: %v", err)
	}
	if !c.Available() {
		t.Skipf("Typst no disponible en %q: %v", bin, c.typstErr)
	}
	return c, store
}

func boolPtr(b bool) *bool { return &b }

func baseDoc(blocks ...contract.Block) *contract.Document {
	return &contract.Document{
		Meta: contract.Meta{
			Title:     "Informe de prueba",
			Author:    "Equipo de auditoría",
			PageSize:  contract.PageSizeA4,
			MarginsMm: contract.Margins{Top: 20, Right: 18, Bottom: 20, Left: 18},
			Cover:     boolPtr(false),
			Toc:       boolPtr(false),
		},
		Blocks: blocks,
	}
}

func mustCompile(t *testing.T, c *Compiler, doc *contract.Document) (*Result, *pdfread.PDF) {
	t.Helper()
	res, err := c.Compile(context.Background(), doc)
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	parsed, err := pdfread.Open(res.PDF)
	if err != nil {
		t.Fatalf("el PDF no se pudo interpretar: %v", err)
	}
	if parsed.PageCount() != res.Pages {
		t.Fatalf("Pages=%d y el PDF tiene %d", res.Pages, parsed.PageCount())
	}
	return res, parsed
}

func allText(t *testing.T, pdf *pdfread.PDF) string {
	t.Helper()
	var sb strings.Builder
	for i := 0; i < pdf.PageCount(); i++ {
		txt, err := pdf.PageText(i)
		if err != nil {
			t.Fatalf("texto de la página %d: %v", i+1, err)
		}
		sb.WriteString(txt)
		sb.WriteString("\n")
	}
	return sb.String()
}

func pngForTest(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 8, 6))
	for y := 0; y < 6; y++ {
		for x := 0; x < 8; x++ {
			img.Set(x, y, color.RGBA{R: uint8(x * 20), G: uint8(y * 30), B: 90, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("png: %v", err)
	}
	return buf.Bytes()
}

func TestEmbeddedTemplateInSync(t *testing.T) {
	embedded, err := os.ReadFile("template/report.typ")
	if err != nil {
		t.Fatalf("no se pudo leer la plantilla embebida: %v", err)
	}
	repoPath := filepath.Join("..", "..", "..", "templates", "typst", "report.typ")
	repo, err := os.ReadFile(repoPath)
	if err != nil {
		t.Skipf("no se encontró la copia canónica en %s: %v", repoPath, err)
	}
	if !bytes.Equal(embedded, repo) {
		t.Fatalf("la plantilla embebida y %s han divergido; copia de nuevo el archivo", repoPath)
	}
}

func TestCompileProducesValidPDF(t *testing.T) {
	c, _ := testEnv(t)
	doc := baseDoc(
		contract.Block{Type: contract.BlockHeading, Level: 1, Text: "Introducción"},
		contract.Block{Type: contract.BlockParagraph, Text: "Este informe describe el estado de la obra."},
		contract.Block{Type: contract.BlockTable, Headers: []string{"Ítem", "Estado"}, Rows: [][]string{{"Cimientos", "Completo"}, {"Cubierta", "En curso"}}},
		contract.Block{Type: contract.BlockPageBreak},
		contract.Block{Type: contract.BlockHeading, Level: 2, Text: "Evidencia"},
		contract.Block{Type: contract.BlockParagraph, Text: "Fotografías y mediciones del relevamiento."},
	)
	res, pdf := mustCompile(t, c, doc)

	if !bytes.HasPrefix(res.PDF, []byte("%PDF-")) {
		t.Fatal("falta la cabecera del PDF")
	}
	if !bytes.HasSuffix(bytes.TrimSpace(res.PDF), []byte("%%EOF")) {
		t.Fatal("falta el marcador final del PDF")
	}
	if pdf.Version() != "1.7" {
		t.Fatalf("versión inesperada: %s", pdf.Version())
	}
	if pdf.PageCount() != 2 {
		t.Fatalf("se esperaban 2 páginas, hay %d", pdf.PageCount())
	}
	w, h, err := pdf.PageSizePt(0)
	if err != nil {
		t.Fatal(err)
	}
	if diff(w, 595.28) > 0.5 || diff(h, 841.89) > 0.5 {
		t.Fatalf("tamaño A4 inesperado: %.2f x %.2f pt", w, h)
	}
	if info := pdf.Info(); info["Title"] != "Informe de prueba" {
		t.Fatalf("título de metadatos inesperado: %q", info["Title"])
	}
	text := allText(t, pdf)
	for _, want := range []string{"Introducción", "Cimientos", "Evidencia"} {
		if !strings.Contains(text, want) {
			t.Errorf("el texto extraído no contiene %q", want)
		}
	}
}

func TestPageBreaksProduceOneExtraPageEach(t *testing.T) {
	c, _ := testEnv(t)
	t.Run("sin saltos", func(t *testing.T) {
		doc := baseDoc(contract.Block{Type: contract.BlockHeading, Level: 1, Text: "Uno"})
		_, pdf := mustCompile(t, c, doc)
		if pdf.PageCount() != 1 {
			t.Fatalf("0 saltos: %d páginas", pdf.PageCount())
		}
	})
	for breaks := 1; breaks <= 3; breaks++ {
		breaks := breaks
		t.Run("con "+itoa(breaks)+" saltos", func(t *testing.T) {
			var blocks []contract.Block
			for i := 0; i < breaks; i++ {
				blocks = append(blocks,
					contract.Block{Type: contract.BlockParagraph, Text: "Sección de prueba número " + itoa(i+1)},
					contract.Block{Type: contract.BlockPageBreak},
				)
			}
			blocks = append(blocks, contract.Block{Type: contract.BlockParagraph, Text: "Cierre del documento."})
			_, pdf := mustCompile(t, c, baseDoc(blocks...))
			if want := breaks + 1; pdf.PageCount() != want {
				t.Fatalf("%d saltos: %d páginas, se esperaban %d", breaks, pdf.PageCount(), want)
			}
		})
	}
}

func TestConsecutiveBreaksDoNotCreateBlankPages(t *testing.T) {
	c, _ := testEnv(t)
	doc := baseDoc(
		contract.Block{Type: contract.BlockHeading, Level: 1, Text: "Inicio"},
		contract.Block{Type: contract.BlockPageBreak},
		contract.Block{Type: contract.BlockPageBreak},
		contract.Block{Type: contract.BlockParagraph, Text: "Contenido tras los saltos."},
	)
	_, pdf := mustCompile(t, c, doc)
	if pdf.PageCount() != 2 {
		t.Fatalf("dos saltos consecutivos produjeron %d páginas", pdf.PageCount())
	}
	second, err := pdf.PageText(1)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(pdfread.Compact(second), "Contenidotraslossaltos") {
		t.Fatalf("la segunda página no contiene el texto esperado: %q", pdfread.Compact(second))
	}
}

func TestBreaksAtEdgesDoNotCreatePages(t *testing.T) {
	c, _ := testEnv(t)
	for name, blocks := range map[string][]contract.Block{
		"salto al inicio": {{Type: contract.BlockPageBreak}, {Type: contract.BlockHeading, Level: 1, Text: "Inicio"}},
		"salto al final":  {{Type: contract.BlockHeading, Level: 1, Text: "Inicio"}, {Type: contract.BlockPageBreak}},
	} {
		t.Run(name, func(t *testing.T) {
			_, pdf := mustCompile(t, c, baseDoc(blocks...))
			if pdf.PageCount() != 1 {
				t.Fatalf("%s produjo %d páginas", name, pdf.PageCount())
			}
		})
	}
}

func TestLongDocumentPaginates(t *testing.T) {
	c, _ := testEnv(t)
	blocks := []contract.Block{{Type: contract.BlockHeading, Level: 1, Text: "Memoria técnica"}}
	for i := 0; i < 120; i++ {
		blocks = append(blocks, contract.Block{
			Type: contract.BlockParagraph,
			Text: "Párrafo " + itoa(i+1) + ": el relevamiento de la fachada norte incluye mediciones de humedad, " +
				"fisuras y asentamientos diferenciales registrados durante la inspección del inmueble.",
		})
	}
	_, pdf := mustCompile(t, c, baseDoc(blocks...))
	if pdf.PageCount() < 3 {
		t.Fatalf("un documento largo debe paginar; páginas: %d", pdf.PageCount())
	}
	last, err := pdf.PageText(pdf.PageCount() - 1)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(pdfread.Compact(last), "Párrafo120") {
		t.Fatalf("la última página no contiene el cierre del documento: %q", pdfread.Compact(last))
	}
}

func TestLetterPageSize(t *testing.T) {
	c, _ := testEnv(t)
	doc := baseDoc(contract.Block{Type: contract.BlockParagraph, Text: "Carta."})
	doc.Meta.PageSize = contract.PageSizeLetter
	_, pdf := mustCompile(t, c, doc)
	w, h, err := pdf.PageSizePt(0)
	if err != nil {
		t.Fatal(err)
	}
	if diff(w, 612.28) > 0.6 || diff(h, 792.0) > 0.6 {
		t.Fatalf("tamaño letter inesperado: %.2f x %.2f pt", w, h)
	}
}

func TestTableOfContentsListsHeadings(t *testing.T) {
	c, _ := testEnv(t)
	doc := baseDoc(
		contract.Block{Type: contract.BlockHeading, Level: 1, Text: "Introducción"},
		contract.Block{Type: contract.BlockParagraph, Text: "Texto de introducción."},
		contract.Block{Type: contract.BlockHeading, Level: 2, Text: "Metodología"},
		contract.Block{Type: contract.BlockParagraph, Text: "Texto de metodología."},
	)
	doc.Meta.Toc = boolPtr(true)
	_, pdf := mustCompile(t, c, doc)
	if pdf.PageCount() < 2 {
		t.Fatalf("el índice debe ocupar una página propia; páginas: %d", pdf.PageCount())
	}
	first, err := pdf.PageText(0)
	if err != nil {
		t.Fatal(err)
	}
	compact := pdfread.Compact(first)
	for _, want := range []string{"Índice", "Introducción", "Metodología"} {
		if !strings.Contains(compact, want) {
			t.Errorf("el índice no contiene %q: %q", want, compact)
		}
	}
	second, err := pdf.PageText(1)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(pdfread.Compact(second), "Textodeintroducción") {
		t.Errorf("la página de contenido no empieza tras el índice: %q", pdfread.Compact(second))
	}
}

func TestCompileIsDeterministic(t *testing.T) {
	c, _ := testEnv(t)
	doc := baseDoc(
		contract.Block{Type: contract.BlockHeading, Level: 1, Text: "Reproducibilidad"},
		contract.Block{Type: contract.BlockParagraph, Text: "El mismo JSON debe producir el mismo PDF."},
		contract.Block{Type: contract.BlockTable, Headers: []string{"A", "B"}, Rows: [][]string{{"1", "2"}}},
	)
	doc.Meta.Cover = boolPtr(true)
	doc.Meta.Toc = boolPtr(true)
	doc.Meta.Date = "2026-03-04"
	first, _ := mustCompile(t, c, doc)
	second, _ := mustCompile(t, c, doc)
	if !bytes.Equal(first.PDF, second.PDF) {
		t.Fatalf("dos compilaciones del mismo documento difieren (%d y %d bytes)", len(first.PDF), len(second.PDF))
	}
}

func TestDocumentTextIsNeverExecuted(t *testing.T) {
	c, _ := testEnv(t)
	injection := "#set page(width: 1mm)\n#import \"@preview/falso:1.0.0\": *\n$ x^2 $\n*negrita* [corchete] <etiqueta> `codigo`"
	doc := baseDoc(
		contract.Block{Type: contract.BlockHeading, Level: 1, Text: "#set text(size: 40pt)"},
		contract.Block{Type: contract.BlockParagraph, Text: injection},
		contract.Block{Type: contract.BlockTable, Headers: []string{"#read(\"x\")", "A & B"}, Rows: [][]string{{"<script>", "2"}}},
	)
	doc.Meta.Title = "#set page(paper: \"a5\")"
	doc.Meta.Subtitle = "$ 1 + 1 $"
	_, pdf := mustCompile(t, c, doc)

	w, h, err := pdf.PageSizePt(0)
	if err != nil {
		t.Fatal(err)
	}
	if diff(w, 595.28) > 0.5 || diff(h, 841.89) > 0.5 {
		t.Fatalf("el texto del JSON alteró el tamaño de página: %.2f x %.2f", w, h)
	}
	text := pdfread.Compact(allText(t, pdf))
	for _, want := range []string{
		"#setpage(width:1mm)",
		"#import\"@preview/falso:1.0.0\":*",
		"$x^2$",
		"*negrita*",
		"[corchete]",
		"<etiqueta>",
		"`codigo`",
		"#read(\"x\")",
		"A&B",
		"<script>",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("el texto literal %q no aparece en el PDF", want)
		}
	}
}

func TestCompileRejectsInvalidDocument(t *testing.T) {
	c, _ := testEnv(t)
	doc := baseDoc()
	doc.Meta.Title = ""
	_, err := c.Compile(context.Background(), doc)
	var ve *contract.ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("se esperaba *ValidationError, se obtuvo %v", err)
	}
}

func TestCompileUnknownAsset(t *testing.T) {
	c, _ := testEnv(t)
	doc := baseDoc(contract.Block{
		Type: contract.BlockPhotoGrid, Columns: 2,
		Items: []contract.PhotoItem{{AssetID: "6f0c4a2e-1d9b-4c3a-8f27-9e5d4b1a7c02", Caption: "Fachada"}},
	})
	_, err := c.Compile(context.Background(), doc)
	var ae *AssetError
	if !errors.As(err, &ae) {
		t.Fatalf("se esperaba *AssetError, se obtuvo %v", err)
	}
	if !errors.Is(err, assets.ErrNotFound) {
		t.Fatalf("el error debería envolver ErrNotFound: %v", err)
	}
}

func TestMissingTypstIsReported(t *testing.T) {
	store, err := assets.NewStore(t.TempDir(), 0)
	if err != nil {
		t.Fatal(err)
	}
	c, err := New(store, Options{TypstBin: filepath.Join(t.TempDir(), "typst-inexistente")})
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.Compile(context.Background(), baseDoc(contract.Block{Type: contract.BlockParagraph, Text: "Hola"}))
	if !errors.Is(err, ErrTypstNotFound) {
		t.Fatalf("se esperaba ErrTypstNotFound, se obtuvo %v", err)
	}
}

func TestPhotoGridCompilesWithCaptions(t *testing.T) {
	c, store := testEnv(t)
	asset, err := store.Put("fachada.png", bytes.NewReader(pngForTest(t)))
	if err != nil {
		t.Fatal(err)
	}
	doc := baseDoc(
		contract.Block{Type: contract.BlockHeading, Level: 1, Text: "Evidencia fotográfica"},
		contract.Block{Type: contract.BlockPhotoGrid, Columns: 2, Items: []contract.PhotoItem{
			{AssetID: asset.ID, Caption: "Fachada norte"},
			{AssetID: asset.ID, Caption: "Detalle de fisura"},
		}},
	)
	_, pdf := mustCompile(t, c, doc)
	text := pdfread.Compact(allText(t, pdf))
	for _, want := range []string{"Fachadanorte", "Detalledefisura"} {
		if !strings.Contains(text, want) {
			t.Errorf("el pie de foto %q no aparece", want)
		}
	}
}

func TestPhotoWidthsComeFromContract(t *testing.T) {
	c, store := testEnv(t)
	asset, err := store.Put("fachada.png", bytes.NewReader(pngForTest(t)))
	if err != nil {
		t.Fatal(err)
	}
	doc := baseDoc(contract.Block{Type: contract.BlockPhotoGrid, Columns: 2, Items: []contract.PhotoItem{
		{AssetID: asset.ID, Caption: "A"},
		{AssetID: asset.ID, Caption: "B"},
	}})
	dir := t.TempDir()
	rendered, err := c.renderDocument(doc, dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(rendered.Blocks) != 1 {
		t.Fatalf("bloques renderizados: %d", len(rendered.Blocks))
	}
	grid, ok := rendered.Blocks[0].(renderPhotoGrid)
	if !ok {
		t.Fatalf("tipo inesperado: %T", rendered.Blocks[0])
	}
	if grid.Items[0].WidthMm != 85 {
		t.Fatalf("ancho de celda = %v mm; se esperaban 85 mm", grid.Items[0].WidthMm)
	}
	if grid.Items[0].Path != "assets/"+asset.ID+".png" {
		t.Fatalf("ruta de activo inesperada: %q", grid.Items[0].Path)
	}
	if _, err := os.Stat(filepath.Join(dir, asset.ID+".png")); err != nil {
		t.Fatalf("no se copió el activo: %v", err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("se esperaba una sola copia, hay %d", len(entries))
	}
}

func diff(a, b float64) float64 {
	if a > b {
		return a - b
	}
	return b - a
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}
