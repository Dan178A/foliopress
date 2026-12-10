package contract

import (
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"
)

// Issue describe un problema de validación localizado en una ruta del JSON.
type Issue struct {
	Path    string `json:"path"`
	Message string `json:"message"`
}

// ValidationError agrupa todos los problemas detectados en un documento.
type ValidationError struct {
	Issues []Issue
}

func (e *ValidationError) Error() string {
	if len(e.Issues) == 0 {
		return "documento inválido"
	}
	var sb strings.Builder
	sb.WriteString("documento inválido: ")
	for i, is := range e.Issues {
		if i > 0 {
			sb.WriteString("; ")
		}
		sb.WriteString(is.Path)
		sb.WriteString(": ")
		sb.WriteString(is.Message)
		if i == 7 && len(e.Issues) > 8 {
			fmt.Fprintf(&sb, "; y %d problemas más", len(e.Issues)-8)
			break
		}
	}
	return sb.String()
}

type validator struct {
	issues []Issue
}

func (v *validator) add(path, format string, args ...any) {
	v.issues = append(v.issues, Issue{Path: path, Message: fmt.Sprintf(format, args...)})
}

// DecodeDocument interpreta y valida un documento JSON. Rechaza JSON
// malformado y contenido adicional tras el objeto raíz.
func DecodeDocument(data []byte) (*Document, error) {
	var doc Document
	dec := json.NewDecoder(strings.NewReader(string(data)))
	if err := dec.Decode(&doc); err != nil {
		return nil, fmt.Errorf("JSON inválido: %w", err)
	}
	var extra any
	if err := dec.Decode(&extra); err == nil {
		return nil, fmt.Errorf("JSON inválido: hay contenido después del objeto raíz")
	}
	if err := doc.Validate(); err != nil {
		return nil, err
	}
	return &doc, nil
}

// Validate comprueba el contrato completo y devuelve un *ValidationError con
// todos los problemas encontrados.
func (d *Document) Validate() error {
	v := &validator{}
	if d == nil {
		return &ValidationError{Issues: []Issue{{Path: "documento", Message: "no puede ser nulo"}}}
	}
	validateMeta(v, d.Meta)
	if len(d.Blocks) > MaxBlocks {
		v.add("blocks", "no puede haber más de %d bloques", MaxBlocks)
	}
	for i := range d.Blocks {
		validateBlock(v, fmt.Sprintf("blocks[%d]", i), &d.Blocks[i])
	}
	if len(v.issues) > 0 {
		return &ValidationError{Issues: v.issues}
	}
	return nil
}

func validateMeta(v *validator, m Meta) {
	checkLen(v, "meta.title", m.Title, MaxHeadingRunes, false)
	if strings.TrimSpace(m.Title) == "" {
		v.add("meta.title", "es obligatorio")
	}
	checkLen(v, "meta.subtitle", m.Subtitle, MaxHeadingRunes, false)
	checkLen(v, "meta.author", m.Author, MaxHeadingRunes, false)
	checkLen(v, "meta.orgName", m.OrgName, MaxHeadingRunes, false)

	if m.Date != "" {
		if _, ok := LongDate(m.Date); !ok {
			v.add("meta.date", "debe tener el formato YYYY-MM-DD")
		}
	}
	if _, ok := PageSize(m.PageSize); !ok {
		v.add("meta.pageSize", "debe ser %q o %q", PageSizeA4, PageSizeLetter)
	}
	checkMargin(v, "meta.marginsMm.top", m.MarginsMm.Top)
	checkMargin(v, "meta.marginsMm.right", m.MarginsMm.Right)
	checkMargin(v, "meta.marginsMm.bottom", m.MarginsMm.Bottom)
	checkMargin(v, "meta.marginsMm.left", m.MarginsMm.Left)

	if _, ok := PageSize(m.PageSize); ok {
		if w := m.ContentWidthMm(); w < MinContentWidth {
			v.add("meta.marginsMm", "el ancho útil es %.1f mm; se requieren al menos %.0f mm", w, MinContentWidth)
		}
		if h := m.ContentHeightMm(); h < MinContentHeight {
			v.add("meta.marginsMm", "el alto útil es %.1f mm; se requieren al menos %.0f mm", h, MinContentHeight)
		}
	}
	if m.PhotoGapMm != nil {
		if *m.PhotoGapMm < 0 || *m.PhotoGapMm > 20 {
			v.add("meta.photoGapMm", "debe estar entre 0 y 20 mm")
		}
	}
}

func checkMargin(v *validator, path string, mm float64) {
	if mm < 0 || mm > MaxMarginMm {
		v.add(path, "debe estar entre 0 y %.0f mm", MaxMarginMm)
	}
}

func validateBlock(v *validator, path string, b *Block) {
	switch b.Type {
	case BlockHeading:
		if b.Level < 1 || b.Level > 3 {
			v.add(path+".level", "debe estar entre 1 y 3")
		}
		if strings.TrimSpace(b.Text) == "" {
			v.add(path+".text", "es obligatorio en un encabezado")
		}
		checkLen(v, path+".text", b.Text, MaxHeadingRunes, false)
		if len(b.Runs) > 0 {
			v.add(path+".runs", "no se admiten runs en un encabezado")
		}
	case BlockParagraph:
		validateText(v, path, b)
	case BlockTable:
		validateTable(v, path, b)
	case BlockPhotoGrid:
		validatePhotoGrid(v, path, b)
	case BlockPageBreak:
		// Sin campos propios.
	case "":
		v.add(path+".type", "es obligatorio")
	default:
		v.add(path+".type", "tipo de bloque desconocido %q", b.Type)
	}
}

func validateText(v *validator, path string, b *Block) {
	total := 0
	if len(b.Runs) > MaxRuns {
		v.add(path+".runs", "no puede haber más de %d fragmentos", MaxRuns)
	}
	for i, r := range b.Runs {
		rp := fmt.Sprintf("%s.runs[%d]", path, i)
		checkLen(v, rp+".text", r.Text, MaxTextRunes, true)
		total += utf8.RuneCountInString(r.Text)
	}
	if len(b.Runs) == 0 {
		checkLen(v, path+".text", b.Text, MaxTextRunes, true)
	} else if total > MaxTextRunes {
		v.add(path+".runs", "el texto total supera %d caracteres", MaxTextRunes)
	}
}

func validateTable(v *validator, path string, b *Block) {
	if len(b.Headers) == 0 {
		v.add(path+".headers", "la tabla necesita al menos una columna")
	}
	if len(b.Headers) > MaxTableColumns {
		v.add(path+".headers", "no puede haber más de %d columnas", MaxTableColumns)
	}
	for i, h := range b.Headers {
		checkLen(v, fmt.Sprintf("%s.headers[%d]", path, i), h, MaxTableCell, false)
	}
	if len(b.Rows) > MaxTableRows {
		v.add(path+".rows", "no puede haber más de %d filas", MaxTableRows)
	}
	for i, row := range b.Rows {
		rp := fmt.Sprintf("%s.rows[%d]", path, i)
		if len(row) != len(b.Headers) {
			v.add(rp, "tiene %d celdas y la tabla define %d columnas", len(row), len(b.Headers))
		}
		for j, cell := range row {
			checkLen(v, fmt.Sprintf("%s[%d]", rp, j), cell, MaxTableCell, true)
		}
	}
}

func validatePhotoGrid(v *validator, path string, b *Block) {
	if b.Columns != 2 && b.Columns != 3 {
		v.add(path+".columns", "debe ser 2 o 3")
	}
	if len(b.Items) > MaxGridItems {
		v.add(path+".items", "no puede haber más de %d fotos", MaxGridItems)
	}
	for i, item := range b.Items {
		ip := fmt.Sprintf("%s.items[%d]", path, i)
		if !ValidID(item.AssetID) {
			v.add(ip+".assetId", "debe ser un identificador UUID válido")
		}
		checkLen(v, ip+".caption", item.Caption, MaxCaptionRunes, true)
	}
}

// checkLen valida longitud y caracteres de control de un texto.
func checkLen(v *validator, path, s string, max int, multiline bool) {
	if utf8.RuneCountInString(s) > max {
		v.add(path, "supera el máximo de %d caracteres", max)
	}
	for _, r := range s {
		switch {
		case r == '\n' || r == '\t' || r == '\r':
			if !multiline && r != '\t' {
				v.add(path, "no admite saltos de línea")
			}
		case r < 0x20 || r == 0x7f:
			v.add(path, "contiene caracteres de control no permitidos")
		}
	}
	if !utf8.ValidString(s) {
		v.add(path, "no es texto UTF-8 válido")
	}
}

// ValidID comprueba que s es un UUID versión 4 en minúsculas.
func ValidID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if i == 8 || i == 13 || i == 18 || i == 23 {
			if c != '-' {
				return false
			}
			continue
		}
		if c >= '0' && c <= '9' {
			continue
		}
		if c >= 'a' && c <= 'f' {
			continue
		}
		return false
	}
	if s[14] != '4' {
		return false
	}
	switch s[19] {
	case '8', '9', 'a', 'b':
		return true
	}
	return false
}
