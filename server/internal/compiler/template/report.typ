// FolioPress — plantilla de informe paginado (PDF)
//
// El documento se lee desde document.json. Todo lo que procede de ese archivo se
// usa exclusivamente como *datos* (texto y medidas); nunca se interpreta como
// código ni como marcado Typst. Las plantillas se compilan con:
//
//     typst compile --ignore-system-fonts --creation-timestamp <epoch> report.typ out.pdf
//
// El compilador del servidor escribe document.json junto a esta plantilla en un
// directorio temporal aislado y entrega las imágenes copiadas en assets/.

#let doc = json("document.json")
#let meta = doc.meta
#let layout = doc.layout

// ---------------------------------------------------------------------------
// Ajustes globales
// ---------------------------------------------------------------------------
#set document(title: meta.title, author: meta.author)
#set text(
  font: ("Libertinus Serif", "DejaVu Sans Mono"),
  lang: "es",
  size: 10.5pt,
)
#set par(justify: true, leading: 0.65em)
#set heading(numbering: "1.1.1")

#let muted = luma(95)
#let rule = luma(190)
#let accent = rgb("#f97316")
#let tint = luma(237)

#let running-title = if meta.title == "" { meta.orgName } else { meta.title }

#set page(
  paper: layout.paper,
  margin: (
    top: layout.marginMm.top * 1mm,
    right: layout.marginMm.right * 1mm,
    bottom: layout.marginMm.bottom * 1mm,
    left: layout.marginMm.left * 1mm,
  ),
  header: {
    set text(size: 8pt, fill: muted)
    grid(
      columns: (1fr, auto),
      align: (left + bottom, right + bottom),
      meta.orgName,
      running-title,
    )
    v(-2mm)
    line(length: 100%, stroke: 0.4pt + rule)
  },
  footer: context {
    set text(size: 8.5pt, fill: muted)
    align(center)[
      #counter(page).display("1 / 1", both: true)
    ]
  },
  numbering: "1",
)

// ---------------------------------------------------------------------------
// Portada
// ---------------------------------------------------------------------------
#let cover-page(meta) = page(header: none, footer: none, numbering: none)[
  #set par(justify: false)
  #grid(
    columns: (100%,),
    rows: (auto, 1fr, auto, 1fr, auto),
    align: center + horizon,
    // Cabecera institucional
    if meta.orgName != "" [
      #text(size: 12pt, weight: "bold", tracking: 0.02em)[#meta.orgName]
      #v(-1mm)
      #line(length: 100%, stroke: 1.2pt + accent)
    ],
    // Bloque de título
    {
      set par(leading: 0.8em)
      if meta.title == "" {
        text(size: 24pt, weight: "bold")[Informe]
      } else {
        text(size: 26pt, weight: "bold")[#meta.title]
      }
      if meta.subtitle != "" [
        #v(4mm)
        #text(size: 14pt, fill: muted)[#meta.subtitle]
      ]
    },
    [],
    // Pie de portada
    {
      if meta.author != "" [
        #text(size: 11pt, weight: "bold")[#meta.author]
      ]
      if meta.dateLong != "" [
        #v(1mm)
        #text(size: 10.5pt, fill: muted)[#meta.dateLong]
      ]
    },
  )
]

// ---------------------------------------------------------------------------
// Bloques
// ---------------------------------------------------------------------------
#let render-runs(runs) = {
  for run in runs {
    text(
      weight: if run.bold { "bold" } else { "regular" },
      style: if run.italic { "italic" } else { "normal" },
    )[
      #if run.strike [#strike[#run.text]] else [#run.text]
    ]
  }
}

#let rich-text(p) = {
  if p.at("runs", default: ()) == () {
    p.text
  } else {
    render-runs(p.runs)
  }
}

#let render-table(t) = table(
  columns: (1fr,) * t.headers.len(),
  inset: (x: 2.2mm, y: 1.3mm),
  stroke: 0.4pt + rule,
  fill: (_, y) => if y == 0 { tint },
  align: (left + top, left + top),
  table.header(
    ..t.headers.map(h => text(weight: "bold", size: 9.5pt)[#h]),
  ),
  ..t.rows.flatten().map(cell => text(size: 9.5pt)[#cell]),
)

#let render-photo-grid(g) = grid(
  columns: (1fr,) * g.columns,
  gutter: layout.photoGapMm * 1mm,
  row-gutter: layout.photoGapMm * 1.6 * 1mm,
  align: (center + top),
  // Cada foto y su pie forman un bloque indivisible; la grilla sí puede
  // partirse entre filas para no dejar huecos de una página completa.
  ..g.items.map(item => block(breakable: false, above: 0pt, below: 0pt)[
    #image(item.path, width: item.widthMm * 1mm)
    #if item.caption != "" [
      #v(-0.5mm)
      #align(center, text(size: 8.5pt, fill: muted)[#item.caption])
    ]
  ]),
)

#let render-block(b) = {
  if b.type == "heading" {
    heading(level: b.level)[#b.text]
  } else if b.type == "paragraph" {
    if b.text != "" {
      par[#rich-text(b)]
    }
  } else if b.type == "table" {
    render-table(b)
  } else if b.type == "photo_grid" {
    render-photo-grid(b)
  } else if b.type == "page_break" {
    // Salto "débil": no deja páginas en blanco cuando ya se está al inicio de
    // una página (portada, índice o dos saltos consecutivos).
    pagebreak(weak: true)
  }
}

// ---------------------------------------------------------------------------
// Documento
// ---------------------------------------------------------------------------
#if meta.cover [
  #cover-page(meta)
  // La portada no se numera: el índice vuelve a empezar en 1.
  #counter(page).update(1)
]

#if meta.toc and doc.blocks.any(b => b.type == "heading") [
  #outline(title: "Índice", indent: auto, depth: 3)
  #pagebreak(weak: true)
]

#for b in doc.blocks [
  #render-block(b)
]
