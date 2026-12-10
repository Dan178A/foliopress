package pdfread

import (
	"bytes"
	"fmt"
)

// Tipos de valor que el lector reconoce dentro de un objeto PDF.
type (
	dict map[string]any
	name string
	ref  struct{ num, gen int }
)

type object struct {
	val    any
	stream []byte // bytes sin descodificar; nil si el objeto no tiene stream
}

// PDF es un documento PDF ya interpretado.
type PDF struct {
	version   string // p. ej. "1.7"
	objs      map[int]*object
	trailer   dict
	startxref int
	pages     []*pageInfo
}

type pageInfo struct {
	dict     dict
	contents []byte
	fonts    map[string]*cmap
}

// ---------------------------------------------------------------------------
// Valores
// ---------------------------------------------------------------------------

type parser struct {
	lex lexer
}

// value lee el siguiente valor del flujo.
func (p *parser) value() (any, error) {
	t, err := p.lex.next()
	if err != nil {
		return nil, err
	}
	return p.valueFrom(t)
}

// valueFrom interpreta un token ya leído como el inicio de un valor.
func (p *parser) valueFrom(t token) (any, error) {
	switch t.kind {
	case tokDictOpen:
		d := dict{}
		for {
			k, err := p.lex.next()
			if err != nil {
				return nil, err
			}
			if k.kind == tokDictClose {
				return d, nil
			}
			if k.kind != tokName {
				return nil, fmt.Errorf("%w: clave de diccionario inválida (%q)", ErrSyntax, k.text)
			}
			v, err := p.value()
			if err != nil {
				return nil, err
			}
			d[k.text] = v
		}
	case tokArrayOpen:
		var arr []any
		for {
			e, err := p.lex.next()
			if err != nil {
				return nil, err
			}
			if e.kind == tokArrayClose {
				return arr, nil
			}
			v, err := p.valueFrom(e)
			if err != nil {
				return nil, err
			}
			arr = append(arr, v)
		}
	case tokString:
		return []byte(t.text), nil
	case tokName:
		return name(t.text), nil
	case tokInt:
		// "N G R" es una referencia indirecta.
		saved := p.lex.pos
		g, err := p.lex.next()
		if err != nil {
			return nil, err
		}
		if g.kind == tokInt {
			kw, err := p.lex.next()
			if err != nil {
				return nil, err
			}
			if kw.kind == tokKeyword && kw.text == "R" {
				return ref{num: int(t.num), gen: int(g.num)}, nil
			}
		}
		p.lex.pos = saved
		return int(t.num), nil
	case tokReal:
		return t.num, nil
	case tokKeyword:
		switch t.text {
		case "true":
			return true, nil
		case "false":
			return false, nil
		case "null":
			return nil, nil
		}
		return nil, fmt.Errorf("%w: palabra clave inesperada %q", ErrSyntax, t.text)
	case tokEOF:
		return nil, fmt.Errorf("%w: fin de archivo inesperado", ErrSyntax)
	}
	return nil, fmt.Errorf("%w: token inesperado", ErrSyntax)
}

// ---------------------------------------------------------------------------
// Apertura del archivo
// ---------------------------------------------------------------------------

// Open interpreta un PDF completo contenido en data.
func Open(data []byte) (*PDF, error) {
	if len(data) < 8 {
		return nil, fmt.Errorf("%w: archivo demasiado corto", ErrSyntax)
	}
	version, err := header(data)
	if err != nil {
		return nil, err
	}
	eof, err := eofMarker(data)
	if err != nil {
		return nil, err
	}

	p := &PDF{version: version, objs: map[int]*object{}}
	if err := p.scan(data[:eof]); err != nil {
		return nil, err
	}
	if err := p.checkXref(data); err != nil {
		return nil, err
	}
	if err := p.loadPages(); err != nil {
		return nil, err
	}
	return p, nil
}

// header comprueba la cabecera "%PDF-x.y", que debe abrir el archivo.
func header(data []byte) (string, error) {
	if !bytes.HasPrefix(data, []byte("%PDF-")) {
		return "", fmt.Errorf("%w: falta la cabecera %%PDF-", ErrSyntax)
	}
	rest := data[5:]
	end := 0
	for end < len(rest) && (rest[end] == '.' || (rest[end] >= '0' && rest[end] <= '9')) {
		end++
	}
	if end < 3 {
		return "", fmt.Errorf("%w: cabecera %%PDF- incompleta", ErrSyntax)
	}
	return string(rest[:end]), nil
}

// eofMarker comprueba que el archivo termina en "%%EOF" y devuelve la
// posición donde empieza ese marcador.
func eofMarker(data []byte) (int, error) {
	i := bytes.LastIndex(data, []byte("%%EOF"))
	if i < 0 {
		return 0, fmt.Errorf("%w: falta el marcador final %%EOF", ErrSyntax)
	}
	for j := i + 5; j < len(data); j++ {
		if !isWhitespace(data[j]) {
			return 0, fmt.Errorf("%w: hay contenido después de %%EOF", ErrSyntax)
		}
	}
	return i, nil
}

// scan recorre el archivo y guarda cada objeto "N G obj … endobj".
func (p *PDF) scan(data []byte) error {
	l := lexer{data: data}
	for {
		t, err := l.next()
		if err != nil {
			return err
		}
		if t.kind == tokEOF {
			return nil
		}
		switch {
		case t.kind == tokKeyword && t.text == "trailer":
			pp := parser{lex: l}
			v, err := pp.value()
			if err != nil {
				return err
			}
			if d, ok := v.(dict); ok {
				p.trailer = d
			}
			l = pp.lex
		case t.kind == tokKeyword && t.text == "startxref":
			n, err := l.next()
			if err != nil {
				return err
			}
			if n.kind == tokInt {
				p.startxref = int(n.num)
			}
		case t.kind == tokInt:
			// Solo interesan los encabezados de objeto; el resto de
			// números (entradas de la tabla xref) se ignoran.
			saved := l.pos
			g, err := l.next()
			if err != nil {
				return err
			}
			if g.kind == tokInt {
				kw, err := l.next()
				if err != nil {
					return err
				}
				if kw.kind == tokKeyword && kw.text == "obj" {
					obj, next, err := readObject(l, int(t.num))
					if err != nil {
						return err
					}
					p.objs[int(t.num)] = obj
					l = next
					continue
				}
			}
			l.pos = saved
		}
	}
}

// readObject lee el valor de un objeto y, si lo tiene, su stream. Devuelve la
// posición del léxico justo después de "endstream" (o del valor, si no hay
// stream); el marcador "endobj" lo ignora el bucle de escaneo.
func readObject(l lexer, num int) (*object, lexer, error) {
	pp := parser{lex: l}
	v, err := pp.value()
	if err != nil {
		return nil, l, err
	}
	obj := &object{val: v}
	l = pp.lex

	t, err := l.next()
	if err != nil {
		return nil, l, err
	}
	if t.kind != tokKeyword || t.text != "stream" {
		l.pos -= len(t.text) // se devuelve el token para que lo ignore scan
		return obj, l, nil
	}

	// Los datos empiezan tras el salto de línea que sigue a "stream".
	if l.pos < len(l.data) && l.data[l.pos] == '\r' {
		l.pos++
	}
	if l.pos < len(l.data) && l.data[l.pos] == '\n' {
		l.pos++
	}
	start := l.pos
	end := -1
	if d, ok := v.(dict); ok {
		if n, ok := d["Length"].(int); ok && n >= 0 && start+n <= len(l.data) {
			end = start + n
			obj.stream = l.data[start:end]
		}
	}
	if end < 0 {
		// /Length indirecto o incoherente: se localiza "endstream".
		k := bytes.Index(l.data[start:], []byte("endstream"))
		if k < 0 {
			return nil, l, fmt.Errorf("%w: stream sin endstream en el objeto %d", ErrSyntax, num)
		}
		obj.stream = bytes.TrimRight(l.data[start:start+k], "\r\n")
		end = start + k
	}
	k := bytes.Index(l.data[end:], []byte("endstream"))
	if k < 0 {
		return nil, l, fmt.Errorf("%w: stream sin endstream en el objeto %d", ErrSyntax, num)
	}
	l.pos = end + k + len("endstream")
	return obj, l, nil
}

// checkXref valida que startxref apunte al inicio de la tabla xref.
func (p *PDF) checkXref(data []byte) error {
	if p.startxref <= 0 || p.startxref >= len(data) {
		return fmt.Errorf("%w: startxref fuera de rango (%d)", ErrSyntax, p.startxref)
	}
	rest := data[p.startxref:]
	if bytes.HasPrefix(rest, []byte("xref")) {
		return nil
	}
	// Tabla de xref empaquetada en un stream con forma "N 0 obj".
	digits := 0
	for digits < len(rest) && rest[digits] >= '0' && rest[digits] <= '9' {
		digits++
	}
	if digits > 0 && bytes.HasPrefix(rest[digits:], []byte(" 0 obj")) {
		return nil
	}
	return fmt.Errorf("%w: startxref no apunta a una tabla xref", ErrSyntax)
}

// ---------------------------------------------------------------------------
// Acceso a objetos
// ---------------------------------------------------------------------------

// resolve sigue una referencia indirecta hasta su valor directo.
func (p *PDF) resolve(v any) any {
	for i := 0; i < 8 && v != nil; i++ {
		r, ok := v.(ref)
		if !ok {
			return v
		}
		obj, ok := p.objs[r.num]
		if !ok {
			return nil
		}
		v = obj.val
	}
	return nil
}

// resolveDict resuelve un valor que debe ser un diccionario.
func (p *PDF) resolveDict(v any) (dict, bool) {
	d, ok := p.resolve(v).(dict)
	return d, ok
}

// stream devuelve los bytes descodificados del stream de un objeto.
func (p *PDF) stream(v any) ([]byte, error) {
	r, ok := v.(ref)
	if !ok {
		return nil, nil
	}
	obj, ok := p.objs[r.num]
	if !ok {
		return nil, fmt.Errorf("%w: el objeto %d no existe", ErrSyntax, r.num)
	}
	if obj.stream == nil {
		return nil, nil
	}
	d, _ := obj.val.(dict)
	return decodeStream(d, obj.stream)
}

func decodeStream(d dict, raw []byte) ([]byte, error) {
	var filters []string
	switch f := d["Filter"].(type) {
	case nil:
		return raw, nil
	case name:
		filters = []string{string(f)}
	case []any:
		for _, e := range f {
			n, ok := e.(name)
			if !ok {
				return nil, ErrUnsupportedFilter
			}
			filters = append(filters, string(n))
		}
	default:
		return nil, ErrUnsupportedFilter
	}
	if len(filters) != 1 || (filters[0] != "FlateDecode" && filters[0] != "Fl") {
		return nil, fmt.Errorf("%w: %v", ErrUnsupportedFilter, filters)
	}
	if parms, ok := d["DecodeParms"].(dict); ok {
		if pred, ok := parms["Predictor"].(int); ok && pred > 1 {
			return nil, fmt.Errorf("%w: predictor %d", ErrUnsupportedFilter, pred)
		}
	}
	out, err := inflate(raw)
	if err != nil {
		return nil, fmt.Errorf("%w: stream FlateDecode corrupto en el objeto: %v", ErrSyntax, err)
	}
	return out, nil
}

// Version devuelve la versión declarada en la cabecera, por ejemplo "1.7".
func (p *PDF) Version() string { return p.version }

// Info devuelve el diccionario de información del documento (título, autor,
// fechas, aplicación) si el archivo lo incluye.
func (p *PDF) Info() map[string]string {
	out := map[string]string{}
	var v any
	if p.trailer != nil {
		v = p.trailer["Info"]
	}
	if v == nil {
		for _, obj := range p.objs {
			if d, ok := obj.val.(dict); ok && d["Type"] == name("Info") {
				v = d
				break
			}
		}
	}
	if d, ok := p.resolveDict(v); ok {
		for k, e := range d {
			if b, ok := e.([]byte); ok {
				out[k] = decodeTextString(b)
			}
		}
	}
	return out
}
