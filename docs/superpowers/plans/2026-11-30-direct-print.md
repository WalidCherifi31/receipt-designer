# Direct Print Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A "Print to printer" button that sends the current receipt as an ESC/POS raster image straight to a USB thermal printer on Windows, bypassing driver scaling.

**Architecture:** The browser rasterises the rendered `#paper` (SVG `<foreignObject>` → canvas) at printer dots, crops it to the print-head width, and POSTs a PNG. The Go server encodes it as ESC/POS `GS v 0` bands plus feed/cut and writes it RAW through the Windows spooler (winspool via `syscall`). Non-Windows builds report "unsupported".

**Tech Stack:** Go 1.26 standard library only (`image/png`, `syscall`), vanilla JS in `web/app.js`.

**Spec:** `docs/superpowers/specs/2026-11-30-direct-print-design.md`

## Global Constraints

- No new dependencies (Go stdlib only; no JS libraries) — the app runs offline from the .exe.
- Windows-only code in `print_windows.go` (`//go:build windows`); `print_other.go` (`//go:build !windows`) so the Mac build still runs.
- Printer settings live in the design JSON under `printer`: `{ name: "", headWidth: 72, cut: true }` (not browser storage — the port changes every launch).
- Default printable head width: 72 mm. Resolution comes from existing `page.dpi` (dots/mm = dpi / 25.4).
- On non-Windows the button is disabled with tooltip/toast text: `Direct printing is available on Windows only`.
- "Print / Save PDF" stays unchanged.
- Windows rebuild command (README): `GOOS=windows GOARCH=amd64 go build -ldflags "-s -w" -o ReceiptDesigner.exe .`

## Review Focus

1. Printer unplugged/offline or wrong name → the spooler error text reaches the user as a toast, nothing hangs (Task 2: `TestHandlePrintSenderError`).
2. Long receipts (many items, > 256 dot rows many times over) → split into bands, no row lost (Task 1: `TestEncodeRasterBands`).
3. Transparent logo pixels → print white, not black (Task 1: `TestEncodeRasterTransparentIsWhite`).
4. Design margins narrower than the printer's unprintable edge → visible warning in the stage info line (Task 3, browser check step).
5. Arabic/RTL text and the logo appear in the raster exactly as in the preview (Task 3, browser check step).

---

### Task 1: ESC/POS raster encoder

**Files:**
- Create: `escpos.go`
- Test: `escpos_test.go`

**Interfaces:**
- Produces: `func EncodeRaster(img image.Image, cut bool) []byte`

Output layout: `ESC @` (`1B 40`), then one `GS v 0` block per band of at most 256 rows:
`1D 76 30 00 xL xH yL yH <data>` where `x = ceil(width/8)` bytes per row, `y` = rows in band, MSB = leftmost pixel, 1 = black. Then feed `ESC d 4` (`1B 64 04`), then if `cut`: `GS V 66 0` (`1D 56 42 00`). A pixel is black when alpha ≥ 128 and luminance (0.299R+0.587G+0.114B, 8-bit) < 128.

- [ ] **Step 1: Write the failing tests** in `escpos_test.go`:
  - `TestEncodeRasterSingleRow`: 8×1 all-black image, `cut=false` → exactly `1B 40 | 1D 76 30 00 01 00 01 00 FF | 1B 64 04`.
  - `TestEncodeRasterPadsWidth`: 9×1 image, only pixel x=8 black → width bytes `02 00`, data `00 80`.
  - `TestEncodeRasterBands`: 8×300 all-white → two `GS v 0` headers with y=256 (`00 01`) then y=44 (`2C 00`); total data bytes 300.
  - `TestEncodeRasterCut`: `cut=true` ends with `1B 64 04 1D 56 42 00`; `cut=false` does not contain `1D 56`.
  - `TestEncodeRasterTransparentIsWhite`: 8×1 `color.NRGBA{0,0,0,0}` → data byte `00`.
- [ ] **Step 2: Run** `go test ./... -run EncodeRaster` — expect FAIL (`undefined: EncodeRaster`).
- [ ] **Step 3: Implement `EncodeRaster`** in `escpos.go` per the layout above.
- [ ] **Step 4: Run** `go test ./... -run EncodeRaster` — expect PASS.
- [ ] **Step 5: Commit** `feat: ESC/POS raster encoder`.

### Task 2: Printer API and Windows spooler

**Files:**
- Create: `print_windows.go`, `print_other.go`, `print_api.go`, `print_api_test.go`
- Modify: `main.go` (register routes after `/api/open-exports`)

**Interfaces:**
- Consumes: `EncodeRaster` (Task 1).
- Produces (Go): `func listPrinters() (names []string, def string, err error)`, `func sendRaw(printer string, data []byte) error`, `var errUnsupported = errors.New("Direct printing is available on Windows only")` (in `print_other.go`), `var rawSender = sendRaw`, `const printSupported bool` (true in windows file, false in other).
- Produces (HTTP):
  - `GET /api/printers` → `{"supported": bool, "printers": [string], "default": string}` (empty list + `supported:false` off Windows).
  - `POST /api/print` body `{"printer": string, "image": "data:image/png;base64,…", "cut": bool}` → `204` on success; `400` text for bad JSON / empty printer / undecodable PNG; `501` when unsupported; `500` with the spooler error text otherwise. Body limit 40 MB.

Windows: `winspool.drv` via `syscall.NewLazyDLL`: `EnumPrintersW` (flags `PRINTER_ENUM_LOCAL|PRINTER_ENUM_CONNECTIONS`, level 4), `GetDefaultPrinterW`, `OpenPrinterW` → `StartDocPrinterW` (DOC_INFO_1, doc name `Receipt`, datatype `RAW`) → `StartPagePrinter` → `WritePrinter` (check bytes written == len) → `EndPagePrinter` → `EndDocPrinter` → `ClosePrinter` (deferred). Errors wrap the failing call name.

- [ ] **Step 1: Write the failing tests** in `print_api_test.go` (swap `rawSender` with a fake, restore after):
  - `TestHandlePrintBadJSON` → 400.
  - `TestHandlePrintNoPrinter` (`printer:""`) → 400.
  - `TestHandlePrintOK`: valid 8×1 PNG data URL, `cut:true` → fake called once with printer name `"TM"` and data starting `1B 40` and ending `1D 56 42 00`; response 204. (Skip when `!printSupported` only for the status code — call `handlePrint` with the fake; the handler must check `printSupported` before decoding, so for the Mac run set a package var `printEnabled = printSupported` the test can override to true.)
  - `TestHandlePrintSenderError`: fake returns `errors.New("OpenPrinterW: printer not found")` → 500 and body contains `printer not found`.
  - `TestHandlePrintersUnsupported` (non-Windows): `GET /api/printers` → JSON `supported:false`.
- [ ] **Step 2: Run** `go test ./...` — expect FAIL (undefined handlers).
- [ ] **Step 3: Implement** `handlePrinters`, `handlePrint` in `print_api.go` (use `printEnabled` var), stubs in `print_other.go`, winspool code in `print_windows.go`; register `/api/printers` and `/api/print` in `main.go`.
- [ ] **Step 4: Run** `go test ./...` — expect PASS. Then `GOOS=windows GOARCH=amd64 go vet ./... && GOOS=windows GOARCH=amd64 go build -o /dev/null .` — expect no output.
- [ ] **Step 5: Commit** `feat: /api/print and /api/printers with Windows RAW spooler`.

### Task 3: Rasterise in the browser + UI

**Files:**
- Modify: `web/app.js` (DEFAULTS, PAGE_CONTROLS, new Print section after `printReceipt`, `render()` stage info, `init()` wiring)
- Modify: `web/index.html` (topbar), `web/app.css` (select style only if needed)

**Interfaces:**
- Consumes: `GET /api/printers`, `POST /api/print` (Task 2).
- Produces: `DEFAULTS.printer = { name: "", headWidth: 72, cut: true }`; `async function rasterizeReceipt(): Promise<HTMLCanvasElement>`; `async function printDirect()`; `async function loadPrinters()`.

Details:
- `rasterizeReceipt`: clone `#paper`, remove `guides`/`thermal` classes and box-shadow, set width explicitly; serialize into `<svg width=W height=H><foreignObject><div xmlns="http://www.w3.org/1999/xhtml"><style>${app.css text via fetch("app.css")}</style>${clone.outerHTML}</div></foreignObject></svg>` with W/H in CSS px at zoom 1 (`paper height / zoom() ` as measured, width `paperWidth * pxPerMm()`). Load as `data:image/svg+xml;charset=utf-8,` + encodeURIComponent into an `Image`, draw onto canvas scaled so 1 mm = `dpi/25.4` px, white background first. Then crop horizontally to the head: `headDots = Math.round(headWidth * dpm)`, `offset = Math.round((paperWidth - headWidth) / 2 * dpm)`; return canvas of `headDots × fullHeightDots`.
- `printDirect`: if no printer selected → toast `Choose a printer first`; else POST `{printer: cfg.printer.name, image: canvas.toDataURL("image/png"), cut: cfg.printer.cut}`; toast `Sent to <name>` on 204, else the response text.
- Topbar (before `#btnPrint`): `<select id="printerSel">` and `<button id="btnPrintDirect" class="primary">Print to printer</button>`. `loadPrinters` fills the select (preselect `cfg.printer.name`, else the Windows default, writing it into cfg); when `supported:false`, disable both, set `title` to `Direct printing is available on Windows only`. Select change → `cfg.printer.name = value; scheduleSave()`.
- PAGE_CONTROLS: add `C.sub("Direct printing")`, `C.num("printer.headWidth", "Printable head width (mm)", 0.5, 40, 120)`, `C.check("printer.cut", "Cut paper after printing")`.
- `render()` stage info: when `padLeft` or `padRight` < `(paperWidth - headWidth)/2`, append ` · ⚠ margin narrower than the printer's unprintable edge (X mm)`.

- [ ] **Step 1: Implement** the above.
- [ ] **Step 2: Browser check (Mac)** — restart `go run .`, open the app in the browser pane, and run in the console:
  `const c = await rasterizeReceipt(); [c.width, c.height]` → expect `[575, ≈ receipt length mm × 8]` at 203 dpi / 72 mm.
  Count black pixels > 0; draw `c.toDataURL()` into a temporary `<img>` and screenshot: logo, Arabic header, items, totals visible and match the preview layout (Review Focus 5).
- [ ] **Step 3: Browser check** — button and select are disabled with the Windows-only tooltip; set Left margin to 2 mm → stage info shows the warning (Review Focus 4); restore it.
- [ ] **Step 4: Commit** `feat: Print to printer button with in-browser raster`.

### Task 4: Spec export, README, Windows build

**Files:**
- Modify: `web/app.js` (spec section 1 rows and section 5 notes), `README.md`

- [ ] **Step 1:** In the spec, section 1 add row `Printable head width` = `mm(cfg.printer.headWidth)`; section 5 add: `- Direct printing sends the receipt as an ESC/POS raster image (GS v 0) ${dots(headWidth)} dots wide, cropped ${mm((paperWidth-headWidth)/2)} from each paper edge, then feeds and ${cut ? "cuts" : "does not cut"}.`
- [ ] **Step 2:** README "Run" section: describe **Print to printer** (choose printer, Windows only, head width, cut).
- [ ] **Step 3:** `go test ./...` PASS; build `GOOS=windows GOARCH=amd64 go build -ldflags "-s -w" -o ReceiptDesigner.exe .` succeeds.
- [ ] **Step 4:** Export spec in the browser and confirm the new lines appear in `exports/<latest>/receipt-spec.md`.
- [ ] **Step 5: Commit** `docs: spec + README for direct printing`.

**Not verifiable here:** a real print on the Windows PC — the user runs the new `ReceiptDesigner.exe`, picks the printer, prints, and measures a known gap.
