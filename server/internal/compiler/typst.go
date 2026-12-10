// Package compiler transforma el contrato JSON en un PDF paginado.
//
// El flujo es siempre el mismo: validar el documento, copiar los activos
// referenciados a un directorio temporal aislado con nombres seguros,
// serializar los datos a document.json, ejecutar la CLI de Typst sobre la
// plantilla embebida y devolver el PDF. Nada del documento se interpreta como
// código: los textos viajan como datos JSON y Typst los inserta como cadenas.
package compiler

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/Dan178A/foliopress/server/internal/assets"
	"github.com/Dan178A/foliopress/server/internal/contract"
	"github.com/Dan178A/foliopress/server/internal/docx"
	"github.com/Dan178A/foliopress/server/internal/pdfread"
)

//go:embed template/report.typ
var embeddedTemplate []byte

// ErrTypstNotFound indica que no se encontró la CLI de Typst.
var ErrTypstNotFound = errors.New("no se encontró el binario de Typst: añádelo al PATH o define TYPST_BIN")

// DefaultTimeout limita la duración de cada compilación.
const DefaultTimeout = 45 * time.Second

// AssetProvider resuelve identificadores de activos a contenido.
type AssetProvider interface {
	OpenAsset(id string) (io.ReadCloser, assets.Asset, error)
}

// Options configura el compilador.
type Options struct {
	// TypstBin es la ruta explícita al ejecutable de Typst. Si está vacía se
	// busca en PATH y, si no aparece, en TYPST_BIN.
	TypstBin string
	// Timeout por compilación; cero usa DefaultTimeout.
	Timeout time.Duration
}

// Compiler compila documentos a PDF y DOCX.
type Compiler struct {
	assets   AssetProvider
	typst    string
	typstErr error
	template []byte
	timeout  time.Duration
}

// New crea un compilador. Si Typst no está disponible, Compile devolverá
// ErrTypstNotFound, pero el servidor puede arrancar y responder a otras rutas.
func New(provider AssetProvider, opts Options) (*Compiler, error) {
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	bin, err := locateTypst(opts.TypstBin)
	return &Compiler{
		assets:   provider,
		typst:    bin,
		typstErr: err,
		template: embeddedTemplate,
		timeout:  timeout,
	}, nil
}

// Available indica si la CLI de Typst se localizó.
func (c *Compiler) Available() bool { return c.typstErr == nil }

// TypstPath devuelve la ruta del binario localizado, si la hay.
func (c *Compiler) TypstPath() string { return c.typst }

// Compile valida el documento, prepara un directorio temporal, ejecuta Typst y
// devuelve el PDF junto con su número de páginas.
func (c *Compiler) Compile(ctx context.Context, doc *contract.Document) (*Result, error) {
	if doc == nil {
		return nil, &contract.ValidationError{Issues: []contract.Issue{{Path: "documento", Message: "no puede ser nulo"}}}
	}
	if err := doc.Validate(); err != nil {
		return nil, err
	}
	if c.typstErr != nil {
		return nil, c.typstErr
	}

	workDir, err := os.MkdirTemp("", "foliopress-*")
	if err != nil {
		return nil, fmt.Errorf("compilador: no se pudo crear el directorio temporal: %w", err)
	}
	defer os.RemoveAll(workDir)

	assetsDir := filepath.Join(workDir, "assets")
	if err := os.MkdirAll(assetsDir, 0o750); err != nil {
		return nil, fmt.Errorf("compilador: no se pudo crear el directorio de activos: %w", err)
	}

	rendered, err := c.renderDocument(doc, assetsDir)
	if err != nil {
		return nil, err
	}
	data, err := json.Marshal(rendered)
	if err != nil {
		return nil, fmt.Errorf("compilador: no se pudo serializar el documento: %w", err)
	}
	if err := os.WriteFile(filepath.Join(workDir, "document.json"), data, 0o600); err != nil {
		return nil, fmt.Errorf("compilador: no se pudo escribir document.json: %w", err)
	}
	if err := os.WriteFile(filepath.Join(workDir, "report.typ"), c.template, 0o600); err != nil {
		return nil, fmt.Errorf("compilador: no se pudo escribir report.typ: %w", err)
	}

	if err := c.runTypst(ctx, workDir); err != nil {
		return nil, err
	}

	pdfPath := filepath.Join(workDir, "out.pdf")
	pdf, err := os.ReadFile(pdfPath)
	if err != nil {
		return nil, &CompileError{Stage: "salida", Message: "Typst no generó el PDF esperado", Err: err}
	}
	if !bytes.HasPrefix(pdf, []byte("%PDF-")) || !bytes.Contains(pdf, []byte("%%EOF")) {
		return nil, &CompileError{Stage: "salida", Message: "el PDF generado no tiene la estructura mínima"}
	}
	parsed, err := pdfread.Open(pdf)
	if err != nil {
		return nil, &CompileError{Stage: "salida", Message: "el PDF generado no se pudo interpretar", Err: err}
	}
	return &Result{PDF: pdf, Pages: parsed.PageCount()}, nil
}

// ExportDOCX genera el documento OOXML equivalente desde el mismo contrato.
func (c *Compiler) ExportDOCX(doc *contract.Document) ([]byte, error) {
	if doc == nil {
		return nil, &contract.ValidationError{Issues: []contract.Issue{{Path: "documento", Message: "no puede ser nulo"}}}
	}
	if err := doc.Validate(); err != nil {
		return nil, err
	}
	return docx.Export(doc, c.assets)
}

// Result es el PDF compilado.
type Result struct {
	PDF   []byte
	Pages int
}

// CompileError describe un fallo durante la compilación.
type CompileError struct {
	Stage   string
	Message string
	Stderr  string
	Err     error
}

func (e *CompileError) Error() string {
	msg := "fallo de compilación"
	if e.Stage != "" {
		msg += " (" + e.Stage + ")"
	}
	if e.Message != "" {
		msg += ": " + e.Message
	}
	if e.Stderr != "" {
		msg += ": " + lastLines(e.Stderr, 12)
	}
	return msg
}

func (e *CompileError) Unwrap() error { return e.Err }

// AssetError indica que un activo referenciado no se pudo resolver.
type AssetError struct {
	ID  string
	Err error
}

func (e *AssetError) Error() string {
	return fmt.Sprintf("no se pudo resolver el activo %q: %v", e.ID, e.Err)
}

func (e *AssetError) Unwrap() error { return e.Err }

// runTypst ejecuta la CLI dentro del directorio temporal aislado.
func (c *Compiler) runTypst(ctx context.Context, workDir string) error {
	runCtx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	args := []string{
		"compile",
		"--root", workDir,
		"--ignore-system-fonts",
		"--creation-timestamp", "0",
		"--format", "pdf",
		"report.typ",
		"out.pdf",
	}
	cmd := exec.CommandContext(runCtx, c.typst, args...)
	cmd.Dir = workDir
	var output bytes.Buffer
	cmd.Stdout = &output
	cmd.Stderr = &output

	err := cmd.Run()
	if runCtx.Err() != nil {
		return &CompileError{Stage: "typst", Message: "tiempo de compilación agotado", Stderr: output.String(), Err: runCtx.Err()}
	}
	if err != nil {
		return &CompileError{Stage: "typst", Message: "Typst devolvió un error", Stderr: output.String(), Err: err}
	}
	return nil
}

// renderDocument construye la estructura que consume la plantilla y copia los
// activos necesarios al directorio temporal.
func (c *Compiler) renderDocument(doc *contract.Document, assetsDir string) (*renderDocument, error) {
	meta := doc.Meta
	out := &renderDocument{
		Meta: renderMeta{
			Title:    meta.Title,
			Subtitle: meta.Subtitle,
			Author:   meta.Author,
			OrgName:  meta.OrgName,
			Cover:    meta.CoverEnabled(),
			Toc:      meta.TocEnabled(),
		},
		Layout: renderLayout{
			Paper:     paperName(meta.PageSize),
			MarginMM:  renderMargins{Top: meta.MarginsMm.Top, Right: meta.MarginsMm.Right, Bottom: meta.MarginsMm.Bottom, Left: meta.MarginsMm.Left},
			PhotoGapM: meta.PhotoGap(),
		},
		Blocks: make([]any, 0, len(doc.Blocks)),
	}
	if long, ok := contract.LongDate(meta.Date); ok {
		out.Meta.DateLong = long
	}

	copied := map[string]string{}
	for i := range doc.Blocks {
		b := &doc.Blocks[i]
		switch b.Type {
		case contract.BlockHeading:
			out.Blocks = append(out.Blocks, renderHeading{Type: b.Type, Level: b.Level, Text: b.Text})
		case contract.BlockParagraph:
			p := renderParagraph{Type: b.Type, Text: b.Text}
			if len(b.Runs) > 0 {
				var sb strings.Builder
				for _, r := range b.Runs {
					sb.WriteString(r.Text)
					p.Runs = append(p.Runs, renderRun{Text: r.Text, Bold: r.Bold, Italic: r.Italic, Strike: r.Strike})
				}
				p.Text = sb.String()
			}
			out.Blocks = append(out.Blocks, p)
		case contract.BlockTable:
			rows := b.Rows
			if rows == nil {
				rows = [][]string{}
			}
			out.Blocks = append(out.Blocks, renderTable{Type: b.Type, Headers: b.Headers, Rows: rows})
		case contract.BlockPhotoGrid:
			grid := renderPhotoGrid{Type: b.Type, Columns: b.Columns, Items: make([]renderPhoto, 0, len(b.Items))}
			width := meta.PhotoCellWidthMm(b.Columns)
			for _, item := range b.Items {
				name, ok := copied[item.AssetID]
				if !ok {
					var err error
					name, err = c.copyAsset(item.AssetID, assetsDir)
					if err != nil {
						return nil, err
					}
					copied[item.AssetID] = name
				}
				grid.Items = append(grid.Items, renderPhoto{
					Path:    "assets/" + name,
					WidthMm: width,
					Caption: item.Caption,
				})
			}
			out.Blocks = append(out.Blocks, grid)
		case contract.BlockPageBreak:
			out.Blocks = append(out.Blocks, renderPageBreak{Type: b.Type})
		}
	}
	return out, nil
}

// copyAsset resuelve un activo y lo copia con un nombre compuesto por su UUID
// validado y una extensión de la lista blanca.
func (c *Compiler) copyAsset(assetID, assetsDir string) (string, error) {
	if c.assets == nil {
		return "", &AssetError{ID: assetID, Err: errors.New("no hay almacén de activos configurado")}
	}
	rc, info, err := c.assets.OpenAsset(assetID)
	if err != nil {
		return "", &AssetError{ID: assetID, Err: err}
	}
	defer rc.Close()

	ext := strings.ToLower(info.Ext)
	if ext != ".png" && ext != ".jpg" && ext != ".jpeg" {
		return "", &AssetError{ID: assetID, Err: fmt.Errorf("extensión no admitida %q", info.Ext)}
	}
	name := assetID + ext
	dst, err := os.OpenFile(filepath.Join(assetsDir, name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return "", fmt.Errorf("compilador: no se pudo copiar el activo %q: %w", assetID, err)
	}
	if _, err := io.Copy(dst, rc); err != nil {
		dst.Close()
		return "", fmt.Errorf("compilador: error al copiar el activo %q: %w", assetID, err)
	}
	if err := dst.Close(); err != nil {
		return "", fmt.Errorf("compilador: no se pudo cerrar la copia del activo %q: %w", assetID, err)
	}
	return name, nil
}

func paperName(pageSize string) string {
	if pageSize == contract.PageSizeLetter {
		return "us-letter"
	}
	return "a4"
}

// locateTypst busca el binario: ruta explícita, PATH y, por último, TYPST_BIN.
func locateTypst(explicit string) (string, error) {
	if explicit != "" {
		return checkExecutable(explicit)
	}
	if p, err := exec.LookPath("typst"); err == nil {
		return p, nil
	}
	if env := os.Getenv("TYPST_BIN"); env != "" {
		return checkExecutable(env)
	}
	return "", ErrTypstNotFound
}

func checkExecutable(path string) (string, error) {
	if p, err := exec.LookPath(path); err == nil {
		return p, nil
	}
	info, err := os.Stat(path)
	if err != nil {
		return "", fmt.Errorf("%w (ruta %q)", ErrTypstNotFound, path)
	}
	if info.IsDir() {
		return "", fmt.Errorf("%w (ruta %q es un directorio)", ErrTypstNotFound, path)
	}
	return path, nil
}

// lastLines devuelve las últimas n líneas no vacías de s, con un límite de
// tamaño para no filtrar salidas enormes en las respuestas de error.
func lastLines(s string, n int) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	lines := strings.Split(s, "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	out := strings.Join(lines, "\n")
	if len(out) > 4000 {
		out = out[len(out)-4000:]
	}
	return out
}

// --- Estructuras que consume report.typ -----------------------------------

type renderDocument struct {
	Meta   renderMeta   `json:"meta"`
	Layout renderLayout `json:"layout"`
	Blocks []any        `json:"blocks"`
}

type renderMeta struct {
	Title    string `json:"title"`
	Subtitle string `json:"subtitle"`
	Author   string `json:"author"`
	OrgName  string `json:"orgName"`
	DateLong string `json:"dateLong"`
	Cover    bool   `json:"cover"`
	Toc      bool   `json:"toc"`
}

type renderLayout struct {
	Paper     string        `json:"paper"`
	MarginMM  renderMargins `json:"marginMm"`
	PhotoGapM float64       `json:"photoGapMm"`
}

type renderMargins struct {
	Top    float64 `json:"top"`
	Right  float64 `json:"right"`
	Bottom float64 `json:"bottom"`
	Left   float64 `json:"left"`
}

type renderHeading struct {
	Type  string `json:"type"`
	Level int    `json:"level"`
	Text  string `json:"text"`
}

type renderParagraph struct {
	Type string      `json:"type"`
	Text string      `json:"text"`
	Runs []renderRun `json:"runs,omitempty"`
}

type renderRun struct {
	Text   string `json:"text"`
	Bold   bool   `json:"bold"`
	Italic bool   `json:"italic"`
	Strike bool   `json:"strike"`
}

type renderTable struct {
	Type    string     `json:"type"`
	Headers []string   `json:"headers"`
	Rows    [][]string `json:"rows"`
}

type renderPhotoGrid struct {
	Type    string        `json:"type"`
	Columns int           `json:"columns"`
	Items   []renderPhoto `json:"items"`
}

type renderPhoto struct {
	Path    string  `json:"path"`
	WidthMm float64 `json:"widthMm"`
	Caption string  `json:"caption"`
}

type renderPageBreak struct {
	Type string `json:"type"`
}
