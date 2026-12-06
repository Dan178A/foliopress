// Plantilla base Typst para FolioPress
#let data = json("document.json")

#set page(
  paper: data.meta.at("pageSize", default: "a4"),
  margin: (x: 20mm, y: 22mm),
  numbering: "1 / 1",
  header: align(right, text(size: 8pt, fill: gray)[#data.meta.title]),
)

#set text(font: "Inter", size: 10.5pt)

// Portada
#align(center + horizon)[
  #text(size: 24pt, weight: "bold")[#data.meta.title]
  #v(6mm)
  #text(size: 13pt, fill: luma(90))[#data.meta.at("subtitle", default: "")]
  #v(12mm)
  #text(size: 10pt)[#data.meta.at("author", default: "")]
]

#pagebreak()
#outline(title: "Índice", indent: auto)
#pagebreak()

// Renderizado de bloques
#for block in data.blocks [
  #if block.type == "heading" [
    #heading(level: block.level)[#block.text]
  ] else if block.type == "paragraph" [
    #par[#block.text]
  ] else if block.type == "page_break" [
    #pagebreak()
  ]
]
