<p align="center">
  <img src="./assets/banner.svg" alt="FolioPress Banner" width="100%" />
</p>

<p align="center">
  <img src="https://img.shields.io/badge/Next.js-15_React_19-F97316?style=flat-square&logo=nextdotjs&logoColor=0A0907" alt="Next.js" />
  <img src="https://img.shields.io/badge/Go-1.23+-18120E?style=flat-square&logo=go&logoColor=F97316" alt="Go" />
  <img src="https://img.shields.io/badge/Typst-PDF_Engine-18120E?style=flat-square&logo=rust&logoColor=F97316" alt="Typst" />
</p>

---

### El problema
Peritos, arquitectos, auditores y médicos pierden horas maquetando informes largos con decenas de fotos y tablas en Word. Por otro lado, los exportadores web que capturan el DOM (`html2canvas`) producen PDFs borrosos y con saltos de página rotos según el zoom del navegador.

### Qué resuelve FolioPress
**FolioPress** separa la **edición estructurada por bloques** (en Next.js / React 19) de la **maquetación física en milímetros**. El servidor Go serializa el documento JSON hacia **Typst**, compilando PDFs paginados deterministas con portada, índice automático y grillas de evidencia en milisegundos.

---

## Arquitectura

```mermaid
flowchart LR
  U[Next.js 15 + React 19] -->|JSON Documento + Bloques| API[Go Server]
  API --> VAL[Validador de Medidas mm]
  VAL --> TYP[Generador .typ]
  VAL --> DOCX[Generador OOXML .docx]
  TYP -->|exec| BIN[[Typst CLI]]
  BIN --> PDF[PDF Paginado Determinista]
```

### Capacidades clave
- **Cero fragilidad de DOM:** El layout no depende del navegador ni de capturas de pantalla.
- **Unidades físicas únicas (`mm`):** Márgenes, grillas de fotos y encabezados compartidos entre vista previa y exportación.
- **Índice y numeración automáticos:** Portada, tabla de contenidos y pies de página generados de forma nativa por Typst.
- **Exportación dual:** Diseñado para emitir PDF determinista y documentos `.docx` desde el mismo árbol de bloques.

---

## Estructura del proyecto

```text
foliopress/
├─ web/                  # Editor por bloques en Next.js 15 + React 19
├─ server/               # API y orquestador de compilación en Go
├─ templates/typst/      # Plantillas .typ (portada, índice, grillas)
└─ assets/               # Identidad visual
```

## Inicio rápido

```bash
# 1. Iniciar servidor Go
cd server && go run ./cmd/server

# 2. Iniciar editor Next.js
cd web && pnpm install && pnpm dev

# 3. Probar compilación Typst directa
typst compile templates/typst/report.typ out.pdf
```
