// Package pdfread implementa un lector mínimo de PDF, sin dependencias
// externas, suficiente para verificar en tests los documentos que emite el
// compilador: validez estructural, número de páginas, tamaño de página y
// texto dibujado en cada página.
//
// No pretende ser un lector de propósito general: cubre el subconjunto de PDF
// 1.7 producido por Typst (objetos clásicos con tabla xref, streams
// FlateDecode, fuentes Type0 con ToUnicode) y es tolerante con variaciones
// habituales de otros productores.
package pdfread

import (
	"bytes"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// ErrSyntax indica que el archivo no cumple la estructura básica de un PDF.
var ErrSyntax = errors.New("pdf: sintaxis inválida")

// ErrUnsupportedFilter indica que un stream utiliza un filtro que el lector
// no sabe decodificar.
var ErrUnsupportedFilter = errors.New("pdf: filtro de stream no soportado")

// maxStreamSize limita la memoria usada al descomprimir un stream.
const maxStreamSize = 64 << 20

// ---------------------------------------------------------------------------
// Léxico
// ---------------------------------------------------------------------------

type tokKind uint8

const (
	tokEOF tokKind = iota
	tokInt
	tokReal
	tokString
	tokName
	tokArrayOpen
	tokArrayClose
	tokDictOpen
	tokDictClose
	tokKeyword
)

type token struct {
	kind tokKind
	text string // cadena descodificada, nombre sin barra o palabra clave
	num  float64
}

type lexer struct {
	data []byte
	pos  int
}

func isWhitespace(c byte) bool {
	return c == 0 || c == 9 || c == 10 || c == 12 || c == 13 || c == 32
}

func isDelimiter(c byte) bool {
	switch c {
	case '(', ')', '<', '>', '[', ']', '{', '}', '/', '%':
		return true
	}
	return false
}

func (l *lexer) skipSpace() {
	for l.pos < len(l.data) {
		c := l.data[l.pos]
		if isWhitespace(c) {
			l.pos++
			continue
		}
		if c == '%' {
			for l.pos < len(l.data) && l.data[l.pos] != '\n' && l.data[l.pos] != '\r' {
				l.pos++
			}
			continue
		}
		return
	}
}

func isNumberChar(c byte) bool {
	return (c >= '0' && c <= '9') || c == '.' || c == '+' || c == '-' || c == 'e' || c == 'E'
}

func (l *lexer) next() (token, error) {
	l.skipSpace()
	if l.pos >= len(l.data) {
		return token{kind: tokEOF}, nil
	}
	start := l.pos
	switch c := l.data[l.pos]; {
	case c == '<':
		if l.pos+1 < len(l.data) && l.data[l.pos+1] == '<' {
			l.pos += 2
			return token{kind: tokDictOpen}, nil
		}
		end := bytes.IndexByte(l.data[l.pos:], '>')
		if end < 0 {
			return token{}, fmt.Errorf("%w: cadena hexagonal sin cerrar en el byte %d", ErrSyntax, l.pos)
		}
		raw := l.data[l.pos+1 : l.pos+end]
		l.pos += end + 1
		return token{kind: tokString, text: string(decodeHex(raw))}, nil
	case c == '>':
		if l.pos+1 >= len(l.data) || l.data[l.pos+1] != '>' {
			return token{}, fmt.Errorf("%w: '>' inesperado en el byte %d", ErrSyntax, l.pos)
		}
		l.pos += 2
		return token{kind: tokDictClose}, nil
	case c == '[':
		l.pos++
		return token{kind: tokArrayOpen}, nil
	case c == ']':
		l.pos++
		return token{kind: tokArrayClose}, nil
	case c == '(':
		depth := 0
		for l.pos < len(l.data) {
			c := l.data[l.pos]
			if c == '\\' {
				l.pos += 2
				continue
			}
			if c == '(' {
				depth++
			} else if c == ')' {
				depth--
				if depth == 0 {
					inner := l.data[start+1 : l.pos]
					l.pos++
					return token{kind: tokString, text: string(unescapeLiteral(inner))}, nil
				}
			}
			l.pos++
		}
		return token{}, fmt.Errorf("%w: cadena literal sin cerrar en el byte %d", ErrSyntax, start)
	case c == '/':
		l.pos++
		for l.pos < len(l.data) && !isWhitespace(l.data[l.pos]) && !isDelimiter(l.data[l.pos]) {
			l.pos++
		}
		return token{kind: tokName, text: decodeName(l.data[start+1 : l.pos])}, nil
	case (c >= '0' && c <= '9') || c == '+' || c == '-' || c == '.':
		for l.pos < len(l.data) && isNumberChar(l.data[l.pos]) {
			l.pos++
		}
		text := string(l.data[start:l.pos])
		n, err := strconv.ParseFloat(text, 64)
		if err != nil {
			return token{}, fmt.Errorf("%w: número inválido %q en el byte %d", ErrSyntax, text, start)
		}
		if strings.ContainsAny(text, ".eE") {
			return token{kind: tokReal, num: n}, nil
		}
		return token{kind: tokInt, num: n}, nil
	default:
		for l.pos < len(l.data) && !isWhitespace(l.data[l.pos]) && !isDelimiter(l.data[l.pos]) {
			l.pos++
		}
		if l.pos == start {
			return token{}, fmt.Errorf("%w: byte inesperado 0x%02x en el byte %d", ErrSyntax, l.data[start], start)
		}
		return token{kind: tokKeyword, text: string(l.data[start:l.pos])}, nil
	}
}

func decodeHex(raw []byte) []byte {
	out := make([]byte, 0, len(raw)/2)
	buf := make([]byte, 0, 2)
	for _, c := range raw {
		if isWhitespace(c) {
			continue
		}
		buf = append(buf, c)
		if len(buf) == 2 {
			v, err := strconv.ParseUint(string(buf), 16, 8)
			if err == nil {
				out = append(out, byte(v))
			}
			buf = buf[:0]
		}
	}
	if len(buf) == 1 { // dígito sobrante: se rellena con 0
		if v, err := strconv.ParseUint(string(buf[0])+"0", 16, 8); err == nil {
			out = append(out, byte(v))
		}
	}
	return out
}

func decodeName(raw []byte) string {
	if !bytes.Contains(raw, []byte("#")) {
		return string(raw)
	}
	out := make([]byte, 0, len(raw))
	for i := 0; i < len(raw); i++ {
		if raw[i] == '#' && i+2 < len(raw) {
			if v, err := strconv.ParseUint(string(raw[i+1:i+3]), 16, 8); err == nil {
				out = append(out, byte(v))
				i += 2
				continue
			}
		}
		out = append(out, raw[i])
	}
	return string(out)
}

func unescapeLiteral(raw []byte) []byte {
	out := make([]byte, 0, len(raw))
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		if c != '\\' {
			out = append(out, c)
			continue
		}
		i++
		if i >= len(raw) {
			break
		}
		switch e := raw[i]; e {
		case 'n':
			out = append(out, '\n')
		case 'r':
			out = append(out, '\r')
		case 't':
			out = append(out, '\t')
		case 'b':
			out = append(out, '\b')
		case 'f':
			out = append(out, '\f')
		case '\r', '\n': // continuación de línea
			if e == '\r' && i+1 < len(raw) && raw[i+1] == '\n' {
				i++
			}
		default:
			var value uint64
			digits := 0
			for digits < 3 && i < len(raw) && raw[i] >= '0' && raw[i] <= '7' {
				value = value*8 + uint64(raw[i]-'0')
				digits++
				i++
			}
			if digits > 0 {
				out = append(out, byte(value))
				i--
			} else {
				out = append(out, e)
			}
		}
	}
	return out
}
