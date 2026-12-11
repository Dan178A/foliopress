<p align="center">
  <img src="./assets/banner.svg" alt="FolioPress Banner" width="100%" />
</p>

<p align="center">
  <img src="https://img.shields.io/badge/Next.js-15_React_19-F97316?style=flat-square&logo=nextdotjs&logoColor=0A0907" alt="Next.js 15 + React 19" />
  <img src="https://img.shields.io/badge/Go-1.23+-18120E?style=flat-square&logo=go&logoColor=F97316" alt="Go 1.23+" />
  <img src="https://img.shields.io/badge/Typst-0.15.1-18120E?style=flat-square&logo=rust&logoColor=F97316" alt="Typst 0.15.1" />
  <img src="https://img.shields.io/badge/Tailwind_CSS-4-18120E?style=flat-square&logo=tailwindcss&logoColor=F97316" alt="Tailwind CSS 4" />
</p>

<p align="center">
  <a href="https://github.com/Dan178A/foliopress/actions/workflows/ci.yml"><img src="https://github.com/Dan178A/foliopress/actions/workflows/ci.yml/badge.svg" alt="CI" /></a>
</p>

---

### El problema

Peritos, arquitectos, auditores y médicos pierden horas maquetando informes largos con decenas de fotos y tablas en Word. Los exportadores web que capturan el DOM (`html2canvas`) producen PDFs borrosos y con saltos de página rotos según el zoom del navegador.

### Qué resuelve FolioPress

**FolioPress** separa la **edición estructurada por bloques** de la **maquetación física**: el editor guarda un contrato JSON con todas las medidas en milímetros y el servidor Go compila ese documento con **Typst** en un PDF paginado y determinista (portada, índice, encabezado, pie y numeración nativos). Desde el mismo árbol de bloques se genera también un `.docx` OOXML válido.

- **Cero fragilidad de DOM:** nada de capturas de pantalla; el layout lo resuelve Typst.
- **Unidades físicas únicas (`mm`):** márgenes, grillas y pies de foto viven en un único contrato JSON.
- **Seguridad de imágenes:** IDs UUID generados por el servidor, validación de tipo y tamaño, y resolución sin rutas construidas por el cliente.
- **Salida reproducible:** dos compilaciones del mismo JSON producen PDFs byte a byte idénticos (comprobado en tests).
- **Exportación dual:** PDF (Typst) y DOCX (constructor OOXML propio) desde los mismos bloques.

---

## Arquitectura

```mermaid
flowchart LR
  U[Navegador · Next.js 15 + React 19] -->|JSON del contrato + imágenes| API[API Go · net/http]
  API --> VAL[Validación y medidas mm]
  VAL --> TYP[plantilla .typ + activos en tempdir]
  VAL --> DOCX[constructor OOXML]
  TYP -->|exec| BIN[[Typst CLI 0.15.1]]
  BIN --> PDF[PDF paginado determinista]
  DOCX --> DOC[.docx]
```

El servidor nunca interpreta el texto del documento como código: los bloques se serializan a `document.json`, la plantilla embebida los lee con `json()` y Typst los inserta como cadenas. La compilación se ejecuta en un directorio temporal aislado (`--root`), con `--ignore-system-fonts` y `--creation-timestamp 0`.

### Modelo de documento (JSON)

```json
{
  "meta": {
    "title": "Informe de inspección",
    "subtitle": "Relevamiento y diagnóstico",
    "author": "Ana Pérez",
    "orgName": "Estudio Norte",
    "date": "2026-03-04",
    "pageSize": "a4",
    "marginsMm": { "top": 20, "right": 18, "bottom": 20, "left": 18 },
    "cover": true,
    "toc": true,
    "photoGapMm": 4
  },
  "blocks": [
    { "type": "heading", "level": 1, "text": "Introducción" },
    { "type": "paragraph", "text": "Texto del informe." },
    { "type": "table", "headers": ["Ítem", "Estado"], "rows": [["Cubierta", "OK"]] },
    { "type": "photo_grid", "columns": 2, "items": [{ "assetId": "6f0c4a2e-1d9b-4c3a-8f27-9e5d4b1a7c02", "caption": "Fachada" }] },
    { "type": "page_break" }
  ]
}
```

- `pageSize`: `"a4"` (210 × 297 mm) o `"letter"` (215,9 × 279,4 mm).
- `blocks[].type`: `heading` (nivel 1–3), `paragraph`, `table`, `photo_grid` (2 o 3 columnas), `page_break`.
- Los párrafos admiten `runs` opcionales con `bold`, `italic` y `strike`; `text` siempre lleva la versión plana.
- Los saltos de página usan `pagebreak(weak: true)`: no generan páginas en blanco al inicio, al final ni entre saltos consecutivos.
- Todos los límites (márgenes 0–80 mm, área útil mínima, 500 filas de tabla, 60 fotos, 8 MiB por imagen, etc.) se validan tanto en el navegador como en el servidor.

---

## Estructura del proyecto

```text
foliopress/
├─ web/                        # Editor Next.js 15 + React 19 + Tailwind v4
│  ├─ app/                     # Layout y página del editor
│  ├─ components/              # Paneles, bloques, Tiptap y vista previa
│  └─ lib/                     # Contrato, validación, serialización, API, tests
├─ server/
│  ├─ cmd/server/              # Arranque HTTP y configuración por entorno
│  └─ internal/
│     ├─ contract/             # Modelo y validación del contrato
│     ├─ assets/               # Almacén de imágenes con UUID
│     ├─ compiler/             # Compilador Typst + plantilla embebida
│     ├─ docx/                 # Exportador OOXML
│     ├─ api/                  # Endpoints HTTP
│     ├─ pdfread/              # Lector de PDF para los tests de contrato
│     └─ id/                   # UUID v4 con crypto/rand
├─ templates/typst/report.typ  # Plantilla canónica (copia embebida en el servidor)
└─ assets/                     # Identidad visual
```

---

## Requisitos

- **Go 1.23+**
- **Typst 0.15.1** (binario `typst`; no se necesita LaTeX ni Docker)
- **Node.js 24** y **pnpm 9**

Typst incluye las fuentes *Libertinus Serif* y *DejaVu Sans Mono*; con `--ignore-system-fonts` el PDF es idéntico en local y en CI, sin depender de fuentes instaladas.

---

## Inicio rápido

```bash
# 1. Variables de entorno: el servidor lee variables del proceso (no carga .env).
#    Usa .env.example como referencia y expórtalas en tu shell; en Git Bash:
set -a; . ./.env.example; set +a

# 2. Servidor Go (API en http://localhost:8081)
cd server
export TYPST_BIN=/ruta/a/typst        # opcional si "typst" está en PATH
go run ./cmd/server

# 3. Editor web (http://localhost:3104)
#    Para apuntar a otra API, crea web/.env.local con NEXT_PUBLIC_API_BASE=...
#    (Next.js lo carga automáticamente); no hace falta para el valor por defecto.
cd web
pnpm install
pnpm dev
```

Variables principales (ver `.env.example`):

| Variable | Por defecto | Uso |
| --- | --- | --- |
| `PORT` | `8081` | Puerto de la API |
| `DATA_DIR` | `./data` | Directorio de imágenes |
| `TYPST_BIN` | — | Ruta explícita al binario de Typst |
| `MAX_UPLOAD_BYTES` | `8388608` | Tamaño máximo por imagen |
| `CORS_ORIGIN` | `http://localhost:3104,…` | Orígenes permitidos |
| `NEXT_PUBLIC_API_BASE` | `http://localhost:8081` | API que consume el editor |

La API usa `TYPST_BIN` si está definido y, en caso contrario, busca `typst` en `PATH`. Si no lo encuentra, el servidor arranca igualmente y las vistas previas responden `503` con un mensaje claro.

---

## API

| Método | Ruta | Descripción |
| --- | --- | --- |
| `GET` | `/health` | Estado del servicio y disponibilidad de Typst |
| `POST` | `/api/v1/reports` | Valida y guarda un documento; devuelve `{ id }` |
| `GET` | `/api/v1/reports/{id}` | Recupera el documento guardado |
| `PUT` | `/api/v1/reports/{id}` | Reemplaza el documento tras validarlo |
| `GET` | `/api/v1/reports/{id}/preview.pdf` | Compila y devuelve el PDF (`X-FolioPress-Pages`) |
| `GET` | `/api/v1/reports/{id}/export.docx` | Devuelve el `.docx` del mismo documento |
| `POST` | `/api/v1/assets` | Sube una imagen (`multipart/form-data`, campo `file`) |
| `GET` | `/api/v1/assets/{id}` | Entrega la imagen almacenada |

Códigos: `400` validación/JSON, `404` informe o activo inexistente, `413` cuerpo o imagen demasiado grandes, `415` tipo de imagen no admitido, `422` fallo de compilación o activo no resoluble, `503` Typst no disponible.

```bash
# Ejemplo de compilación por API
ID=$(curl -s -X POST http://localhost:8081/api/v1/reports \
  -H 'Content-Type: application/json' \
  --data @documento.json | sed -n 's/.*"id":"\([^"]*\)".*/\1/p')

curl -o informe.pdf "http://localhost:8081/api/v1/reports/$ID/preview.pdf"
curl -o informe.docx "http://localhost:8081/api/v1/reports/$ID/export.docx"
```

---

## Compilación directa con Typst

La plantilla canónica puede usarse a mano con un `document.json` en el mismo directorio. El servidor embebe una copia y un test comprueba que ambas no diverjan.

```bash
typst compile --ignore-system-fonts --creation-timestamp 0 \
  templates/typst/report.typ out.pdf
```

---

## Verificación

```bash
# Servidor: formato, vet, build y tests (incluye compilaciones Typst reales)
cd server
export TYPST_BIN=/ruta/a/typst
gofmt -l .
go vet ./...
go build ./...
go test ./... -count=1

# Editor: lint, tipos, tests y build de producción
cd web
pnpm install --frozen-lockfile
pnpm lint
pnpm typecheck
pnpm test
pnpm build
```

Los tests del servidor que invocan Typst se omiten con un mensaje visible si el binario no está disponible; en CI siempre se ejecutan porque el workflow descarga Typst 0.15.1. Los tests cubren, entre otros:

- PDF válido (`%PDF-`, `%%EOF`, parseable), tamaño A4/Carta y metadatos.
- Conteo de páginas: cada `page_break` añade una página; no hay páginas en blanco por saltos consecutivos, iniciales o finales.
- Portada + índice con los encabezados, documento largo paginado y salida reproducible byte a byte.
- Inyección de marcado Typst en títulos, párrafos y celdas: se renderiza como texto literal, sin alterar la página.
- Activos: IDs desconocidos, rutas `../`, rutas absolutas, tipo falso por extensión y exceso de tamaño.
- DOCX: ZIP válido, `word/document.xml` bien formado, encabezados, tablas, saltos, imágenes y campo de índice.

---

## Exportación a DOCX

El exportador construye el paquete OOXML directamente, sin dependencias externas:

- Portada, subtítulo, autor y fecha.
- Encabezados 1–3 con estilos y niveles de esquema.
- Párrafos con negrita, cursiva, tachado y saltos de línea.
- Tablas con fila de encabezado resaltada y bordes.
- Saltos de página y campo de índice `TOC \o "1-3"`.
- Grilla de fotos con imágenes PNG/JPEG, dimensiones proporcionales en mm y pies de foto.
- Tamaño de página y márgenes del contrato (convertidos a twips).

Word y LibreOffice muestran el índice como campo: hay que actualizarlo (`F9`) para poblarlo, igual que cualquier TOC nativo.

---

## Seguridad

- Los `assetId` son UUID v4 generados con `crypto/rand`; el nombre original del archivo nunca se usa como ruta.
- Toda lectura de activos pasa por un índice en memoria: `../`, rutas absolutas o IDs inventados no alcanzan el sistema de archivos (hay tests dedicados).
- Solo se aceptan PNG y JPEG verificados por contenido real (`http.DetectContentType`), no solo por extensión.
- Límite de 8 MiB por imagen y de 2 MiB por JSON de documento.
- Compilación en un directorio temporal con `--root` aislado y limpieza garantizada.
- El texto del JSON se inserta como datos: no se evalúan importaciones, expresiones ni comandos de Typst.

---

## Estado y limitaciones

Implementado y verificado:

- Compilador Typst con portada, índice, encabezado/pie, numeración, tablas, grillas de fotos y saltos débiles.
- Validación completa del contrato, almacén seguro de imágenes y PDF reproducible.
- API HTTP con informes, activos, vista previa y DOCX.
- Editor por bloques con Tiptap, propiedades de página en mm, autoguardado con debounce y vista previa PDF.
- CI con dos trabajos (Go + Typst real, y Editor) en GitHub Actions.

Limitaciones conocidas:

- **Almacenamiento en memoria:** los informes y el índice de activos se pierden al reiniciar el servidor. Los archivos de imagen quedan en `DATA_DIR`, pero dejan de estar referenciados. Es adecuado para uso local o una única instancia; no hay base de datos ni autenticación todavía.
- No expongas la API a Internet sin añadir autenticación y cuotas.
- Solo se admiten PNG y JPEG (sin SVG, GIF ni WebP) para evitar contenido ejecutable y garantizar compatibilidad con Word.
- El índice del DOCX es un campo que el usuario debe actualizar; el PDF ya lo genera completo.
- El editor no incluye listas, columnas múltiples ni más control tipográfico que negrita, cursiva y tachado: márgenes, tamaños y diseño se controlan con el contrato y la plantilla.
