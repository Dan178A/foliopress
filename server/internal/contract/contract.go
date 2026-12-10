// Package contract define el modelo de documento JSON que comparten el editor
// web y el compilador. Todas las medidas físicas se expresan en milímetros
// (mm); no existe ninguna otra unidad en el contrato.
//
// El contrato es deliberadamente plano y validable sin acceso a disco ni a
// Typst, de modo que el frontend pueda aplicar exactamente las mismas reglas
// antes de enviar un documento.
package contract

import "time"

// Tamaños de página admitidos, en milímetros.
const (
	PageSizeA4     = "a4"
	PageSizeLetter = "letter"
)

// Límites compartidos por la validación y el serializador.
const (
	MaxBlocks        = 2000
	MaxTextRunes     = 20000
	MaxHeadingRunes  = 300
	MaxCaptionRunes  = 600
	MaxTableCell     = 1000
	MaxTableRows     = 500
	MaxTableColumns  = 8
	MaxGridItems     = 60
	MaxRuns          = 400
	MaxMarginMm      = 80.0
	MinContentWidth  = 60.0
	MinContentHeight = 40.0
	DefaultPhotoGap  = 4.0
)

// Document es la raíz del contrato.
type Document struct {
	Meta   Meta    `json:"meta"`
	Blocks []Block `json:"blocks"`
}

// Meta contiene los datos de identidad y de página. Los campos opcionales
// tienen valores por defecto aplicados por el compilador.
type Meta struct {
	Title      string   `json:"title"`
	Subtitle   string   `json:"subtitle,omitempty"`
	Author     string   `json:"author,omitempty"`
	OrgName    string   `json:"orgName,omitempty"`
	Date       string   `json:"date,omitempty"` // formato YYYY-MM-DD
	PageSize   string   `json:"pageSize"`       // "a4" | "letter"
	MarginsMm  Margins  `json:"marginsMm"`
	Cover      *bool    `json:"cover,omitempty"`      // por defecto true
	Toc        *bool    `json:"toc,omitempty"`        // por defecto true
	PhotoGapMm *float64 `json:"photoGapMm,omitempty"` // por defecto 4 mm
}

// Margins es el margen de página en milímetros.
type Margins struct {
	Top    float64 `json:"top"`
	Right  float64 `json:"right"`
	Bottom float64 `json:"bottom"`
	Left   float64 `json:"left"`
}

// Tipos de bloque admitidos.
const (
	BlockHeading   = "heading"
	BlockParagraph = "paragraph"
	BlockTable     = "table"
	BlockPhotoGrid = "photo_grid"
	BlockPageBreak = "page_break"
)

// Block es un bloque de contenido. Solo los campos relevantes para Type están
// definidos; el resto se omite al serializar.
type Block struct {
	Type    string      `json:"type"`
	Level   int         `json:"level,omitempty"`   // heading: 1..3
	Text    string      `json:"text,omitempty"`    // heading, paragraph
	Runs    []Run       `json:"runs,omitempty"`    // paragraph (texto enriquecido)
	Headers []string    `json:"headers,omitempty"` // table
	Rows    [][]string  `json:"rows,omitempty"`    // table
	Columns int         `json:"columns,omitempty"` // photo_grid: 2 | 3
	Items   []PhotoItem `json:"items,omitempty"`   // photo_grid
}

// Run es un fragmento de texto con estilo dentro de un párrafo. Si un párrafo
// define runs, Text se ignora al generar el PDF y el DOCX.
type Run struct {
	Text   string `json:"text"`
	Bold   bool   `json:"bold,omitempty"`
	Italic bool   `json:"italic,omitempty"`
	Strike bool   `json:"strike,omitempty"`
}

// PhotoItem referencia un activo del almacén y su pie de foto.
type PhotoItem struct {
	AssetID string `json:"assetId"`
	Caption string `json:"caption,omitempty"`
}

// SizeMM es el tamaño físico de una página.
type SizeMM struct {
	Width  float64
	Height float64
}

// PageSizesMM mapea los tamaños del contrato a sus dimensiones físicas.
var PageSizesMM = map[string]SizeMM{
	PageSizeA4:     {Width: 210, Height: 297},
	PageSizeLetter: {Width: 215.9, Height: 279.4},
}

// PageSize devuelve las dimensiones de un tamaño de página del contrato.
func PageSize(name string) (SizeMM, bool) {
	s, ok := PageSizesMM[name]
	return s, ok
}

// CoverEnabled indica si la portada está activa (por defecto sí).
func (m Meta) CoverEnabled() bool {
	if m.Cover == nil {
		return true
	}
	return *m.Cover
}

// TocEnabled indica si el índice está activo (por defecto sí).
func (m Meta) TocEnabled() bool {
	if m.Toc == nil {
		return true
	}
	return *m.Toc
}

// PhotoGap devuelve la separación de la grilla de fotos en mm.
func (m Meta) PhotoGap() float64 {
	if m.PhotoGapMm == nil {
		return DefaultPhotoGap
	}
	return *m.PhotoGapMm
}

// ContentWidthMm es el ancho útil de la página en milímetros.
func (m Meta) ContentWidthMm() float64 {
	size, ok := PageSize(m.PageSize)
	if !ok {
		return 0
	}
	return size.Width - m.MarginsMm.Left - m.MarginsMm.Right
}

// ContentHeightMm es el alto útil de la página en milímetros.
func (m Meta) ContentHeightMm() float64 {
	size, ok := PageSize(m.PageSize)
	if !ok {
		return 0
	}
	return size.Height - m.MarginsMm.Top - m.MarginsMm.Bottom
}

// PhotoCellWidthMm calcula el ancho de cada celda de una grilla de fotos a
// partir del mismo contrato que usa el compilador.
func (m Meta) PhotoCellWidthMm(columns int) float64 {
	if columns <= 0 {
		return 0
	}
	content := m.ContentWidthMm()
	return (content - m.PhotoGap()*float64(columns-1)) / float64(columns)
}

// monthNames son los meses en español usados en la portada.
var monthNames = [...]string{
	"enero", "febrero", "marzo", "abril", "mayo", "junio",
	"julio", "agosto", "septiembre", "octubre", "noviembre", "diciembre",
}

// LongDate convierte una fecha ISO (YYYY-MM-DD) en su forma larga en español.
// Devuelve ok=false si la fecha está vacía o no es válida.
func LongDate(iso string) (string, bool) {
	if iso == "" {
		return "", false
	}
	t, err := time.Parse("2006-01-02", iso)
	if err != nil {
		return "", false
	}
	return itoa(t.Day()) + " de " + monthNames[int(t.Month())-1] + " de " + itoa(t.Year()), true
}

// itoa evita arrastrar strconv solo para tres números.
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
