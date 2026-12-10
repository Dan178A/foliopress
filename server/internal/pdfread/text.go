package pdfread

import (
	"bytes"
	"compress/zlib"
	"fmt"
	"io"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// ---------------------------------------------------------------------------
// Árbol de páginas
// ---------------------------------------------------------------------------

// loadPages recorre el árbol de páginas desde el catálogo y prepara cada
// página: contenido descodificado y fuentes con su mapa Unicode.
func (p *PDF) loadPages() error {
	var root any
	if p.trailer != nil {
		root = p.trailer["Root"]
	}
	if root == nil {
		for _, obj := range p.objs {
			if d, ok := obj.val.(dict); ok && d["Type"] == name("Catalog") {
				root = d
				break
			}
		}
	}
	catalog, ok := p.resolveDict(root)
	if !ok {
		return fmt.Errorf("%w: falta el catálogo del documento", ErrSyntax)
	}

	visited := map[int]bool{}
	var walk func(v any, depth int) error
	walk = func(v any, depth int) error {
		if depth > 64 {
			return fmt.Errorf("%w: árbol de páginas demasiado profundo", ErrSyntax)
		}
		if r, ok := v.(ref); ok {
			if visited[r.num] {
				return fmt.Errorf("%w: referencia circular en el árbol de páginas", ErrSyntax)
			}
			visited[r.num] = true
		}
		d, ok := p.resolveDict(v)
		if !ok {
			return fmt.Errorf("%w: nodo del árbol de páginas inválido", ErrSyntax)
		}
		switch typ, _ := d["Type"].(name); typ {
		case "Pages":
			kids, _ := d["Kids"].([]any)
			for _, kid := range kids {
				if err := walk(kid, depth+1); err != nil {
					return err
				}
			}
		case "Page":
			p.pages = append(p.pages, &pageInfo{dict: d})
		default:
			return fmt.Errorf("%w: nodo del árbol de páginas con tipo %q", ErrSyntax, string(typ))
		}
		return nil
	}
	if err := walk(catalog["Pages"], 0); err != nil {
		return err
	}
	if len(p.pages) == 0 {
		return fmt.Errorf("%w: el documento no tiene páginas", ErrSyntax)
	}
	for _, pg := range p.pages {
		if err := p.loadPage(pg); err != nil {
			return err
		}
	}
	return nil
}

// inherited busca una clave en la página y, si no está, en sus antecesores hasta la raíz del árbol de páginas.
func (p *PDF) inherited(d dict, key string) any {
	for i := 0; i <= 64 && d != nil; i++ {
		if v, ok := d[key]; ok && v != nil {
			return p.resolve(v)
		}
		parent, ok := p.resolveDict(d["Parent"])
		if !ok {
			break
		}
		d = parent
	}
	return nil
}

func (p *PDF) loadPage(pg *pageInfo) error {
	var body []byte
	switch c := pg.dict["Contents"].(type) {
	case nil:
	case []any:
		for _, part := range c {
			b, err := p.stream(part)
			if err != nil {
				return err
			}
			body = append(body, b...)
		}
	default:
		b, err := p.stream(c)
		if err != nil {
			return err
		}
		body = b
	}
	pg.contents = body

	pg.fonts = map[string]*cmap{}
	resources, ok := p.inherited(pg.dict, "Resources").(dict)
	if !ok {
		return nil
	}
	fonts, ok := p.resolveDict(resources["Font"])
	if !ok {
		return nil
	}
	for resName, fontVal := range fonts {
		font, ok := p.resolveDict(fontVal)
		if !ok || font["ToUnicode"] == nil {
			continue
		}
		data, err := p.stream(font["ToUnicode"])
		if err != nil {
			return err
		}
		cm, err := parseCMap(data)
		if err != nil {
			return err
		}
		pg.fonts[resName] = cm
	}
	return nil
}

// ---------------------------------------------------------------------------
// Consultas
// ---------------------------------------------------------------------------

// PageCount devuelve el número de páginas del documento.
func (p *PDF) PageCount() int { return len(p.pages) }

// PageText devuelve el texto dibujado en la página i (desde cero), con un
// salto de línea por cada línea de texto detectada.
func (p *PDF) PageText(i int) (string, error) {
	if i < 0 || i >= len(p.pages) {
		return "", fmt.Errorf("pdf: no existe la página %d (el documento tiene %d)", i, len(p.pages))
	}
	pg := p.pages[i]
	return extractText(pg.contents, pg.fonts), nil
}

// PageSizePt devuelve el ancho y el alto de la página i en puntos
// (72 pt = 1 pulgada = 25.4 mm).
func (p *PDF) PageSizePt(i int) (width, height float64, err error) {
	if i < 0 || i >= len(p.pages) {
		return 0, 0, fmt.Errorf("pdf: no existe la página %d (el documento tiene %d)", i, len(p.pages))
	}
	box, ok := p.inherited(p.pages[i].dict, "MediaBox").([]any)
	if !ok || len(box) != 4 {
		return 0, 0, fmt.Errorf("%w: la página %d no tiene un MediaBox válido", ErrSyntax, i)
	}
	var v [4]float64
	for k, e := range box {
		switch n := e.(type) {
		case int:
			v[k] = float64(n)
		case float64:
			v[k] = n
		default:
			return 0, 0, fmt.Errorf("%w: MediaBox inválido en la página %d", ErrSyntax, i)
		}
	}
	return v[2] - v[0], v[3] - v[1], nil
}

// ---------------------------------------------------------------------------
// Extracción de texto
// ---------------------------------------------------------------------------

func extractText(content []byte, fonts map[string]*cmap) string {
	l := lexer{data: content}
	var out strings.Builder
	font := ""
	wrote := false // se ha escrito texto desde el último salto de línea
	newLine := func() {
		if wrote {
			out.WriteByte('\n')
			wrote = false
		}
	}
	show := func(b []byte) {
		if len(b) == 0 {
			return
		}
		var s string
		if cm := fonts[font]; cm != nil {
			s = cm.decode(b)
		} else if isASCII(b) {
			s = string(b)
		}
		if s != "" {
			out.WriteString(s)
			wrote = true
		}
	}

	ops := make([]any, 0, 16)
	for {
		t, err := l.next()
		if err != nil || t.kind == tokEOF {
			break
		}
		switch t.kind {
		case tokArrayOpen, tokDictOpen:
			pp := parser{lex: l}
			v, err := pp.valueFrom(t)
			if err != nil {
				break
			}
			l = pp.lex
			if t.kind == tokArrayOpen {
				ops = append(ops, v)
			}
		case tokString:
			ops = append(ops, []byte(t.text))
		case tokName:
			ops = append(ops, name(t.text))
		case tokInt, tokReal:
			ops = append(ops, t.num)
		case tokKeyword:
			switch t.text {
			case "BT", "ET", "Td", "TD", "T*", "Tm":
				newLine()
			case "Tf":
				for k := len(ops) - 1; k >= 0; k-- {
					if n, ok := ops[k].(name); ok {
						font = string(n)
						break
					}
				}
			case "Tj", "'", `"`:
				for k := len(ops) - 1; k >= 0; k-- {
					if b, ok := ops[k].([]byte); ok {
						show(b)
						break
					}
				}
			case "TJ":
				for k := len(ops) - 1; k >= 0; k-- {
					arr, ok := ops[k].([]any)
					if !ok {
						continue
					}
					for _, e := range arr {
						if b, ok := e.([]byte); ok {
							show(b)
						}
					}
					break
				}
			}
			ops = ops[:0]
		}
	}
	return out.String()
}

func isASCII(b []byte) bool {
	for _, c := range b {
		if c < 0x20 || c > 0x7e {
			return false
		}
	}
	return true
}

// ---------------------------------------------------------------------------
// Mapas Unicode (ToUnicode)
// ---------------------------------------------------------------------------

type cmap struct {
	codeLen int
	codes   map[uint32]string
}

func (cm *cmap) decode(b []byte) string {
	var sb strings.Builder
	for i := 0; i+cm.codeLen <= len(b); i += cm.codeLen {
		var code uint32
		for _, c := range b[i : i+cm.codeLen] {
			code = code<<8 | uint32(c)
		}
		if s, ok := cm.codes[code]; ok {
			sb.WriteString(s)
		}
	}
	return sb.String()
}

// parseCMap interpreta un stream CMap con secciones codespacerange, bfchar y
// bfrange.
func parseCMap(data []byte) (*cmap, error) {
	l := lexer{data: data}
	cm := &cmap{codeLen: 2, codes: map[uint32]string{}}
	nextString := func(what string) ([]byte, error) {
		t, err := l.next()
		if err != nil {
			return nil, err
		}
		if t.kind != tokString {
			return nil, fmt.Errorf("%w: se esperaba %s en el CMap", ErrSyntax, what)
		}
		return []byte(t.text), nil
	}
	for {
		t, err := l.next()
		if err != nil {
			return nil, err
		}
		if t.kind == tokEOF {
			return cm, nil
		}
		switch {
		case t.kind == tokKeyword && t.text == "begincodespacerange":
			lo, err := nextString("un código inicial")
			if err != nil {
				return nil, err
			}
			if len(lo) > 0 {
				cm.codeLen = len(lo)
			}
		case t.kind == tokKeyword && t.text == "beginbfchar":
			// Parejas "<origen> <destino>" repetidas hasta endbfchar.
			for {
				src, ok, err := rangeOperand(&l, "endbfchar", "un código")
				if err != nil {
					return nil, err
				}
				if !ok {
					break
				}
				dst, err := nextString("un destino")
				if err != nil {
					return nil, err
				}
				cm.codes[codeOf(src, cm.codeLen)] = decodeTextString(dst)
			}
		case t.kind == tokKeyword && t.text == "beginbfrange":
			// Ternas "<inicio> <fin> <destino | [destinos]>" hasta endbfrange.
			for {
				lo, ok, err := rangeOperand(&l, "endbfrange", "el inicio de un rango")
				if err != nil {
					return nil, err
				}
				if !ok {
					break
				}
				hi, err := nextString("el fin de un rango")
				if err != nil {
					return nil, err
				}
				t, err := l.next()
				if err != nil {
					return nil, err
				}
				start, last := codeOf(lo, cm.codeLen), codeOf(hi, cm.codeLen)
				if last < start || last-start > 0xFFFF {
					return nil, fmt.Errorf("%w: bfrange fuera de rango", ErrSyntax)
				}
				switch t.kind {
				case tokString:
					base := []rune(decodeTextString([]byte(t.text)))
					if len(base) == 0 {
						return nil, fmt.Errorf("%w: bfrange sin destino", ErrSyntax)
					}
					prefix := append([]rune(nil), base[:len(base)-1]...)
					for c := start; c <= last; c++ {
						cm.codes[c] = string(append(prefix, base[len(base)-1]+rune(c-start)))
					}
				case tokArrayOpen:
					pp := parser{lex: l}
					v, err := pp.valueFrom(t)
					if err != nil {
						return nil, err
					}
					l = pp.lex
					items, _ := v.([]any)
					if uint32(len(items)) != last-start+1 {
						return nil, fmt.Errorf("%w: bfrange con número de destinos incorrecto", ErrSyntax)
					}
					for k, e := range items {
						b, ok := e.([]byte)
						if !ok {
							return nil, fmt.Errorf("%w: destino de bfrange inválido", ErrSyntax)
						}
						cm.codes[start+uint32(k)] = decodeTextString(b)
					}
				default:
					return nil, fmt.Errorf("%w: bfrange inválido", ErrSyntax)
				}
			}
		case t.kind == tokDictOpen || t.kind == tokArrayOpen:
			pp := parser{lex: l}
			if _, err := pp.valueFrom(t); err != nil {
				return nil, err
			}
			l = pp.lex
		}
	}
}

// rangeOperand lee el siguiente operando de una sección del CMap. Devuelve
// ok=false si aparece la palabra clave de cierre de la sección.
func rangeOperand(l *lexer, endKeyword, what string) ([]byte, bool, error) {
	t, err := l.next()
	if err != nil {
		return nil, false, err
	}
	if t.kind == tokKeyword && t.text == endKeyword {
		return nil, false, nil
	}
	if t.kind != tokString {
		return nil, false, fmt.Errorf("%w: se esperaba %s en el CMap", ErrSyntax, what)
	}
	return []byte(t.text), true, nil
}

func codeOf(b []byte, codeLen int) uint32 {
	var code uint32
	for i := 0; i < codeLen; i++ {
		var c byte
		if i < len(b) {
			c = b[i]
		}
		code = code<<8 | uint32(c)
	}
	return code
}

// decodeTextString interpreta una cadena de texto PDF: detecta las marcas de
// orden Unicode y cae a Latin-1 si no hay más pistas.
func decodeTextString(b []byte) string {
	switch {
	case bytes.HasPrefix(b, []byte{0xFE, 0xFF}):
		return decodeUTF16BE(b[2:])
	case bytes.HasPrefix(b, []byte{0xFF, 0xFE}):
		return decodeUTF16BE(swapBytes(b[2:]))
	case bytes.HasPrefix(b, []byte{0xEF, 0xBB, 0xBF}):
		return string(b[3:])
	case utf8.Valid(b) && !isMostlyNUL(b):
		return string(b)
	case len(b)%2 == 0:
		return decodeUTF16BE(b)
	}
	var sb strings.Builder
	for _, c := range b {
		sb.WriteRune(rune(c))
	}
	return sb.String()
}

func isMostlyNUL(b []byte) bool {
	if len(b) < 2 {
		return false
	}
	zeros := 0
	for _, c := range b {
		if c == 0 {
			zeros++
		}
	}
	return zeros > len(b)/4
}

func decodeUTF16BE(b []byte) string {
	units := make([]uint16, 0, len(b)/2)
	for i := 0; i+1 < len(b); i += 2 {
		units = append(units, uint16(b[i])<<8|uint16(b[i+1]))
	}
	if len(units) == 0 {
		return ""
	}
	return string(utf16.Decode(units))
}

func swapBytes(b []byte) []byte {
	out := append([]byte(nil), b...)
	for i := 0; i+1 < len(out); i += 2 {
		out[i], out[i+1] = out[i+1], out[i]
	}
	return out
}

// Compact elimina todos los espacios en blanco de s. Sirve para comparar
// texto extraído de un PDF sin depender de cómo se partieron las líneas.
func Compact(s string) string {
	var sb strings.Builder
	for _, r := range s {
		if !isSpaceRune(r) {
			sb.WriteRune(r)
		}
	}
	return sb.String()
}

func isSpaceRune(r rune) bool {
	switch r {
	case ' ', '\t', '\n', '\r', '\f', '\v', 0x85, 0xa0, 0x2028, 0x2029, 0x200b, 0xfe0b, 0x0000:
		return true
	}
	return false
}

func inflate(raw []byte) ([]byte, error) {
	r, err := zlib.NewReader(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	defer r.Close()
	out, err := io.ReadAll(io.LimitReader(r, maxStreamSize+1))
	if err != nil {
		return nil, err
	}
	if len(out) > maxStreamSize {
		return nil, fmt.Errorf("stream descomprimido mayor que %d bytes", maxStreamSize)
	}
	return out, nil
}
