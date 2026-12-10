// Package docx genera archivos .docx (OOXML) desde el mismo contrato JSON que
// alimenta el PDF. Se construye el paquete ZIP a mano para no arrastrar
// dependencias y para mantener la salida determinista: fechas fijas, orden
// estable de partes y sin metadatos variables.
package docx

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Dan178A/foliopress/server/internal/assets"
	"github.com/Dan178A/foliopress/server/internal/contract"
)

// AssetProvider resuelve los identificadores de imagen del contrato.
type AssetProvider interface {
	OpenAsset(id string) (io.ReadCloser, assets.Asset, error)
}

const (
	emuPerMM   = 36000.0
	twipsPerMM = 1440.0 / 25.4
)

// Export construye el .docx completo.
func Export(doc *contract.Document, provider AssetProvider) ([]byte, error) {
	if doc == nil {
		return nil, fmt.Errorf("docx: documento nulo")
	}
	if err := doc.Validate(); err != nil {
		return nil, err
	}
	w := &writer{doc: doc, provider: provider}
	body, err := w.buildBody()
	if err != nil {
		return nil, err
	}
	docXML := xmlHeader + `<w:document ` + docNamespaces + `><w:body>` + body + w.sectPr() + `</w:body></w:document>`

	buf := &bytes.Buffer{}
	zw := zip.NewWriter(buf)

	parts := []struct {
		name string
		data string
	}{
		{"[Content_Types].xml", w.contentTypes()},
		{"_rels/.rels", packageRels},
		{"word/document.xml", docXML},
		{"word/styles.xml", stylesXML},
		{"word/_rels/document.xml.rels", w.documentRels()},
		{"docProps/core.xml", w.coreProps()},
		{"docProps/app.xml", appProps},
	}
	for _, p := range parts {
		if err := writeZipEntry(zw, p.name, []byte(p.data)); err != nil {
			return nil, err
		}
	}
	for _, m := range w.media {
		if err := writeZipEntry(zw, "word/media/"+m.name, m.data); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, fmt.Errorf("docx: no se pudo cerrar el paquete: %w", err)
	}
	return buf.Bytes(), nil
}

func writeZipEntry(zw *zip.Writer, name string, data []byte) error {
	h := &zip.FileHeader{Name: name, Method: zip.Deflate, Modified: time.Unix(0, 0).UTC()}
	h.SetMode(0o600)
	f, err := zw.CreateHeader(h)
	if err != nil {
		return fmt.Errorf("docx: no se pudo crear %s: %w", name, err)
	}
	if _, err := f.Write(data); err != nil {
		return fmt.Errorf("docx: no se pudo escribir %s: %w", name, err)
	}
	return nil
}

type mediaFile struct {
	name string
	data []byte
}

type writer struct {
	doc      *contract.Document
	provider AssetProvider
	media    []mediaFile
}

func (w *writer) sectPr() string {
	size, _ := contract.PageSize(w.doc.Meta.PageSize)
	m := w.doc.Meta.MarginsMm
	return fmt.Sprintf(
		`<w:sectPr><w:pgSz w:w="%d" w:h="%d"/><w:pgMar w:top="%d" w:right="%d" w:bottom="%d" w:left="%d" w:header="720" w:footer="720" w:gutter="0"/></w:sectPr>`,
		mmToTwips(size.Width), mmToTwips(size.Height),
		mmToTwips(m.Top), mmToTwips(m.Right), mmToTwips(m.Bottom), mmToTwips(m.Left),
	)
}

func (w *writer) buildBody() (string, error) {
	var b strings.Builder
	meta := w.doc.Meta
	cover := meta.CoverEnabled()
	toc := meta.TocEnabled()
	hasContent := len(w.doc.Blocks) > 0

	if cover {
		if meta.OrgName != "" {
			b.WriteString(pStyled("Title", esc(meta.OrgName)))
		}
		title := meta.Title
		if title == "" {
			title = "Informe"
		}
		b.WriteString(pStyled("Title", esc(title)))
		if meta.Subtitle != "" {
			b.WriteString(`<w:p><w:pPr><w:pStyle w:val="Subtitle"/></w:pPr><w:r><w:t xml:space="preserve">` + esc(meta.Subtitle) + `</w:t></w:r></w:p>`)
		}
		var footer []string
		if meta.Author != "" {
			footer = append(footer, meta.Author)
		}
		if long, ok := contract.LongDate(meta.Date); ok {
			footer = append(footer, long)
		}
		if len(footer) > 0 {
			b.WriteString(plainParagraph(strings.Join(footer, " · ")))
		}
		if toc || hasContent {
			b.WriteString(pageBreakXML)
		}
	}

	if toc && hasHeadings(w.doc.Blocks) {
		b.WriteString(pStyled("Heading1", "Índice"))
		b.WriteString(`<w:p><w:r><w:fldChar w:fldCharType="begin"/></w:r>` +
			`<w:r><w:instrText xml:space="preserve"> TOC \o "1-3" \h \z \u </w:instrText></w:r>` +
			`<w:r><w:fldChar w:fldCharType="separate"/></w:r>` +
			`<w:r><w:t xml:space="preserve">Actualiza el índice en Word (F9).</w:t></w:r>` +
			`<w:r><w:fldChar w:fldCharType="end"/></w:r></w:p>`)
		b.WriteString(pageBreakXML)
	}

	for i := range w.doc.Blocks {
		block := &w.doc.Blocks[i]
		switch block.Type {
		case contract.BlockHeading:
			b.WriteString(pStyled("Heading"+strconv.Itoa(block.Level), esc(block.Text)))
		case contract.BlockParagraph:
			b.WriteString(runsParagraph(block))
		case contract.BlockTable:
			b.WriteString(w.table(block))
		case contract.BlockPhotoGrid:
			grid, err := w.photoGrid(block)
			if err != nil {
				return "", err
			}
			b.WriteString(grid)
		case contract.BlockPageBreak:
			b.WriteString(pageBreakXML)
		}
	}
	return b.String(), nil
}

// table genera una tabla simple con encabezado resaltado.
func (w *writer) table(t *contract.Block) string {
	cols := len(t.Headers)
	if cols == 0 {
		return ""
	}
	width := mmToTwips(w.doc.Meta.ContentWidthMm())
	colW := width / cols

	var b strings.Builder
	b.WriteString(`<w:tbl><w:tblPr><w:tblStyle w:val="TablaFolio"/><w:tblW w:w="0" w:type="auto"/>`)
	b.WriteString(`<w:tblBorders><w:top w:val="single" w:sz="4" w:color="BDBDBD"/><w:left w:val="single" w:sz="4" w:color="BDBDBD"/><w:bottom w:val="single" w:sz="4" w:color="BDBDBD"/><w:right w:val="single" w:sz="4" w:color="BDBDBD"/><w:insideH w:val="single" w:sz="4" w:color="BDBDBD"/><w:insideV w:val="single" w:sz="4" w:color="BDBDBD"/></w:tblBorders>`)
	b.WriteString(`<w:tblCellMar><w:top w:w="40" w:type="dxa"/><w:left w:w="80" w:type="dxa"/><w:bottom w:w="40" w:type="dxa"/><w:right w:w="80" w:type="dxa"/></w:tblCellMar></w:tblPr>`)
	b.WriteString(`<w:tblGrid>`)
	for i := 0; i < cols; i++ {
		fmt.Fprintf(&b, `<w:gridCol w:w="%d"/>`, colW)
	}
	b.WriteString(`</w:tblGrid>`)

	writeRow := func(cells []string, header bool) {
		b.WriteString(`<w:tr>`)
		if header {
			b.WriteString(`<w:trPr><w:tblHeader/></w:trPr>`)
		}
		for _, cell := range cells {
			b.WriteString(`<w:tc><w:tcPr><w:tcW w:w="` + strconv.Itoa(colW) + `" w:type="dxa"/>`)
			if header {
				b.WriteString(`<w:shd w:val="clear" w:color="auto" w:fill="F3F1EC"/>`)
			}
			b.WriteString(`</w:tcPr><w:p><w:r>`)
			if header {
				b.WriteString(`<w:rPr><w:b/></w:rPr>`)
			}
			b.WriteString(`<w:t xml:space="preserve">` + esc(cell) + `</w:t></w:r></w:p></w:tc>`)
		}
		b.WriteString(`</w:tr>`)
	}
	writeRow(t.Headers, true)
	for _, row := range t.Rows {
		cells := make([]string, cols)
		copy(cells, row)
		writeRow(cells, false)
	}
	b.WriteString(`</w:tbl>`)
	// Word exige un párrafo después de una tabla para evitar que se peguen.
	b.WriteString(`<w:p/>`)
	return b.String()
}

// photoGrid genera una tabla de imágenes con sus pies de foto.
func (w *writer) photoGrid(g *contract.Block) (string, error) {
	cols := g.Columns
	if cols != 2 && cols != 3 {
		return "", fmt.Errorf("docx: columnas de grilla inválidas: %d", cols)
	}
	if len(g.Items) == 0 {
		return "", nil
	}
	if w.provider == nil {
		return "", fmt.Errorf("docx: se referencian fotos pero no hay almacén de activos")
	}
	widthMM := w.doc.Meta.PhotoCellWidthMm(cols)
	colW := mmToTwips(widthMM)

	var b strings.Builder
	b.WriteString(`<w:tbl><w:tblPr><w:tblW w:w="0" w:type="auto"/><w:tblBorders>`)
	b.WriteString(`<w:top w:val="nil"/><w:left w:val="nil"/><w:bottom w:val="nil"/><w:right w:val="nil"/><w:insideH w:val="nil"/><w:insideV w:val="nil"/>`)
	b.WriteString(`</w:tblBorders></w:tblPr><w:tblGrid>`)
	for i := 0; i < cols; i++ {
		fmt.Fprintf(&b, `<w:gridCol w:w="%d"/>`, colW)
	}
	b.WriteString(`</w:tblGrid>`)

	for start := 0; start < len(g.Items); start += cols {
		b.WriteString(`<w:tr>`)
		for k := 0; k < cols; k++ {
			b.WriteString(`<w:tc><w:tcPr><w:tcW w:w="` + strconv.Itoa(colW) + `" w:type="dxa"/></w:tcPr>`)
			idx := start + k
			if idx >= len(g.Items) {
				b.WriteString(`<w:p/>`)
			} else {
				item := g.Items[idx]
				img, err := w.image(item.AssetID, widthMM)
				if err != nil {
					return "", err
				}
				b.WriteString(img)
				if item.Caption != "" {
					b.WriteString(`<w:p><w:pPr><w:jc w:val="center"/></w:pPr><w:r><w:rPr><w:i/><w:color w:val="595959"/><w:sz w:val="17"/><w:szCs w:val="17"/></w:rPr><w:t xml:space="preserve">` + esc(item.Caption) + `</w:t></w:r></w:p>`)
				}
			}
			b.WriteString(`</w:tc>`)
		}
		b.WriteString(`</w:tr>`)
	}
	b.WriteString(`</w:tbl><w:p/>`)
	return b.String(), nil
}

// image abre un activo, calcula su tamaño proporcional y lo registra como
// parte multimedia con su relación.
func (w *writer) image(assetID string, widthMM float64) (string, error) {
	rc, info, err := w.provider.OpenAsset(assetID)
	if err != nil {
		return "", fmt.Errorf("docx: no se pudo abrir el activo %q: %w", assetID, err)
	}
	defer rc.Close()
	data, err := io.ReadAll(io.LimitReader(rc, 16<<20))
	if err != nil {
		return "", fmt.Errorf("docx: no se pudo leer el activo %q: %w", assetID, err)
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return "", fmt.Errorf("docx: la imagen %q no se pudo decodificar: %w", assetID, err)
	}
	if cfg.Width <= 0 || cfg.Height <= 0 {
		return "", fmt.Errorf("docx: la imagen %q tiene dimensiones inválidas", assetID)
	}

	ext := strings.ToLower(info.Ext)
	ext = strings.TrimPrefix(ext, ".")
	if ext != "png" && ext != "jpg" && ext != "jpeg" {
		return "", fmt.Errorf("docx: extensión de imagen no admitida %q", info.Ext)
	}
	name := fmt.Sprintf("image%d.%s", len(w.media)+1, ext)
	w.media = append(w.media, mediaFile{name: name, data: data})
	relID := fmt.Sprintf("rIdImg%d", len(w.media))

	widthEMU := int(widthMM * emuPerMM)
	heightEMU := int(float64(widthEMU) * float64(cfg.Height) / float64(cfg.Width))
	docPrID := len(w.media)
	return fmt.Sprintf(
		`<w:p><w:pPr><w:jc w:val="center"/></w:pPr><w:r><w:drawing>`+
			`<wp:inline distT="0" distB="0" distL="0" distR="0"><wp:extent cx="%d" cy="%d"/>`+
			`<wp:docPr id="%d" name="Imagen %d"/>`+
			`<a:graphic><a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/picture">`+
			`<pic:pic><pic:nvPicPr><pic:cNvPr id="%d" name="%s"/><pic:cNvPicPr/></pic:nvPicPr>`+
			`<pic:blipFill><a:blip r:embed="%s"/><a:stretch><a:fillRect/></a:stretch></pic:blipFill>`+
			`<pic:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="%d" cy="%d"/></a:xfrm>`+
			`<a:prstGeom prst="rect"><a:avLst/></a:prstGeom></pic:spPr></pic:pic>`+
			`</a:graphicData></a:graphic></wp:inline></w:drawing></w:r></w:p>`,
		widthEMU, heightEMU, docPrID, docPrID, docPrID, esc(name), relID, widthEMU, heightEMU,
	), nil
}

func (w *writer) contentTypes() string {
	return xmlHeader +
		`<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">` +
		`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>` +
		`<Default Extension="xml" ContentType="application/xml"/>` +
		`<Default Extension="png" ContentType="image/png"/>` +
		`<Default Extension="jpg" ContentType="image/jpeg"/>` +
		`<Default Extension="jpeg" ContentType="image/jpeg"/>` +
		`<Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/>` +
		`<Override PartName="/word/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.styles+xml"/>` +
		`<Override PartName="/docProps/core.xml" ContentType="application/vnd.openxmlformats-package.core-properties+xml"/>` +
		`<Override PartName="/docProps/app.xml" ContentType="application/vnd.openxmlformats-officedocument.extended-properties+xml"/>` +
		`</Types>`
}

func (w *writer) documentRels() string {
	var b strings.Builder
	b.WriteString(xmlHeader)
	b.WriteString(`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`)
	b.WriteString(`<Relationship Id="rIdStyles" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/>`)
	for i := range w.media {
		fmt.Fprintf(&b, `<Relationship Id="rIdImg%d" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/image" Target="media/%s"/>`,
			i+1, esc(w.media[i].name))
	}
	b.WriteString(`</Relationships>`)
	return b.String()
}

func (w *writer) coreProps() string {
	meta := w.doc.Meta
	created := "1970-01-01T00:00:00Z"
	if meta.Date != "" {
		if _, ok := contract.LongDate(meta.Date); ok {
			created = meta.Date + "T00:00:00Z"
		}
	}
	return xmlHeader +
		`<cp:coreProperties xmlns:cp="http://schemas.openxmlformats.org/package/2006/metadata/core-properties" ` +
		`xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:dcterms="http://purl.org/dc/terms/" ` +
		`xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance">` +
		`<dc:title>` + esc(meta.Title) + `</dc:title>` +
		`<dc:creator>` + esc(meta.Author) + `</dc:creator>` +
		`<cp:lastModifiedBy>` + esc(meta.Author) + `</cp:lastModifiedBy>` +
		`<dcterms:created xsi:type="dcterms:W3CDTF">` + created + `</dcterms:created>` +
		`<dcterms:modified xsi:type="dcterms:W3CDTF">` + created + `</dcterms:modified>` +
		`</cp:coreProperties>`
}

func hasHeadings(blocks []contract.Block) bool {
	for i := range blocks {
		if blocks[i].Type == contract.BlockHeading {
			return true
		}
	}
	return false
}

func runsParagraph(b *contract.Block) string {
	if len(b.Runs) == 0 {
		return plainParagraph(b.Text)
	}
	var out strings.Builder
	out.WriteString(`<w:p>`)
	for _, r := range b.Runs {
		if r.Text == "" {
			continue
		}
		out.WriteString(`<w:r>`)
		if r.Bold || r.Italic || r.Strike {
			out.WriteString(`<w:rPr>`)
			if r.Bold {
				out.WriteString(`<w:b/>`)
			}
			if r.Italic {
				out.WriteString(`<w:i/>`)
			}
			if r.Strike {
				out.WriteString(`<w:strike/>`)
			}
			out.WriteString(`</w:rPr>`)
		}
		out.WriteString(textRunsXML(r.Text))
		out.WriteString(`</w:r>`)
	}
	out.WriteString(`</w:p>`)
	return out.String()
}

// textRunsXML convierte un texto (posiblemente multilínea) en w:t y w:br.
func textRunsXML(s string) string {
	lines := strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
	var b strings.Builder
	for i, line := range lines {
		if i > 0 {
			b.WriteString(`<w:br/>`)
		}
		if line == "" {
			continue
		}
		b.WriteString(`<w:t xml:space="preserve">` + esc(line) + `</w:t>`)
	}
	return b.String()
}

func plainParagraph(text string) string {
	if text == "" {
		return `<w:p/>`
	}
	return `<w:p><w:r>` + textRunsXML(text) + `</w:r></w:p>`
}

func pStyled(style, escapedText string) string {
	return `<w:p><w:pPr><w:pStyle w:val="` + style + `"/></w:pPr><w:r><w:t xml:space="preserve">` + escapedText + `</w:t></w:r></w:p>`
}

func mmToTwips(mm float64) int {
	return int(mm*twipsPerMM + 0.5)
}

// esc escapa texto para XML y sustituye caracteres de control que no están
// permitidos en XML 1.0.
func esc(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r == 0x09 || r == 0x0a || r == 0x0d {
			continue
		}
		if r < 0x20 || (r >= 0x7f && r < 0xa0) {
			continue
		}
		if r == utf8.RuneError {
			continue
		}
		b.WriteRune(r)
	}
	var out bytes.Buffer
	_ = xml.EscapeText(&out, []byte(b.String()))
	return out.String()
}

const (
	xmlHeader     = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`
	pageBreakXML  = `<w:p><w:r><w:br w:type="page"/></w:r></w:p>`
	docNamespaces = `xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main" ` +
		`xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" ` +
		`xmlns:wp="http://schemas.openxmlformats.org/drawingml/2006/wordprocessingDrawing" ` +
		`xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" ` +
		`xmlns:pic="http://schemas.openxmlformats.org/drawingml/2006/picture"`
	packageRels = xmlHeader +
		`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
		`<Relationship Id="rIdDoc" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/>` +
		`<Relationship Id="rIdCore" Type="http://schemas.openxmlformats.org/package/2006/relationships/metadata/core-properties" Target="docProps/core.xml"/>` +
		`<Relationship Id="rIdApp" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/extended-properties" Target="docProps/app.xml"/>` +
		`</Relationships>`
	appProps = xmlHeader +
		`<Properties xmlns="http://schemas.openxmlformats.org/officeDocument/2006/extended-properties" ` +
		`xmlns:vt="http://schemas.openxmlformats.org/officeDocument/2006/docPropsVTypes">` +
		`<Application>FolioPress</Application><AppVersion>1.0</AppVersion>` +
		`</Properties>`
	stylesXML = xmlHeader + `<w:styles xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">` +
		`<w:docDefaults><w:rPrDefault><w:rPr><w:rFonts w:ascii="Calibri" w:hAnsi="Calibri" w:cs="Calibri"/><w:sz w:val="21"/><w:szCs w:val="21"/><w:lang w:val="es-ES"/></w:rPr></w:rPrDefault>` +
		`<w:pPrDefault><w:pPr><w:spacing w:after="120" w:line="276" w:lineRule="auto"/></w:pPr></w:pPrDefault></w:docDefaults>` +
		`<w:style w:type="paragraph" w:default="1" w:styleId="Normal"><w:name w:val="Normal"/><w:qFormat/></w:style>` +
		`<w:style w:type="paragraph" w:styleId="Title"><w:name w:val="Title"/><w:basedOn w:val="Normal"/><w:next w:val="Normal"/><w:qFormat/>` +
		`<w:pPr><w:spacing w:before="240" w:after="240"/><w:jc w:val="center"/></w:pPr><w:rPr><w:b/><w:sz w:val="52"/><w:szCs w:val="52"/></w:rPr></w:style>` +
		`<w:style w:type="paragraph" w:styleId="Subtitle"><w:name w:val="Subtitle"/><w:basedOn w:val="Normal"/><w:next w:val="Normal"/><w:qFormat/>` +
		`<w:pPr><w:jc w:val="center"/></w:pPr><w:rPr><w:color w:val="595959"/><w:sz w:val="28"/></w:rPr></w:style>` +
		`<w:style w:type="paragraph" w:styleId="Heading1"><w:name w:val="heading 1"/><w:basedOn w:val="Normal"/><w:next w:val="Normal"/><w:qFormat/>` +
		`<w:pPr><w:keepNext/><w:outlineLvl w:val="0"/><w:spacing w:before="360" w:after="160"/></w:pPr><w:rPr><w:b/><w:sz w:val="34"/><w:szCs w:val="34"/></w:rPr></w:style>` +
		`<w:style w:type="paragraph" w:styleId="Heading2"><w:name w:val="heading 2"/><w:basedOn w:val="Normal"/><w:next w:val="Normal"/><w:qFormat/>` +
		`<w:pPr><w:keepNext/><w:outlineLvl w:val="1"/><w:spacing w:before="280" w:after="120"/></w:pPr><w:rPr><w:b/><w:sz w:val="28"/><w:szCs w:val="28"/></w:rPr></w:style>` +
		`<w:style w:type="paragraph" w:styleId="Heading3"><w:name w:val="heading 3"/><w:basedOn w:val="Normal"/><w:next w:val="Normal"/><w:qFormat/>` +
		`<w:pPr><w:keepNext/><w:outlineLvl w:val="2"/><w:spacing w:before="240" w:after="100"/></w:pPr><w:rPr><w:b/><w:sz w:val="24"/><w:szCs w:val="24"/></w:rPr></w:style>` +
		`<w:style w:type="table" w:styleId="TablaFolio"><w:name w:val="Tabla FolioPress"/><w:qFormat/></w:style>` +
		`</w:styles>`
)
