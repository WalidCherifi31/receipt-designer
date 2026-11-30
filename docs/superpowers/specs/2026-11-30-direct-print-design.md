# Direct print to the thermal printer — design

Date: 2026-11-30 · Size: small change

## Intent
Printing through the browser (Print / Save PDF) lets the browser and the printer driver
decide the paper size and scaling. Safari produced an A4 PDF, which the 80 mm printer
then shrank, so spacing set in the designer never matched the paper. A **Print to printer**
button sends the receipt straight to the USB thermal printer on the Windows PC, so every
millimetre set in the designer prints at that size.

## Goals
- One click prints the current design, exactly as previewed, on the Windows PC.
- Receipt length follows the content (roll paper), then the paper is cut.
- Choose the printer from the installed Windows printers; the choice is remembered.

## Non-goals
- Printing from the Mac (the Mac is only used to design and export the spec). On non-Windows
  the button is shown disabled with "Direct printing is available on Windows only".
- Replacing "Print / Save PDF" — it stays for PDFs to share for approval.
- Network/Bluetooth printers, multiple copies, print queue management.

## Anti-goals
- Anything that lets the printer driver rescale or repaginate the receipt.

## Constraints
- Windows `.exe`, USB printer with its Windows driver already installed.
- No new runtime dependencies or internet access (the app runs offline from the .exe).
- The printer must accept ESC/POS raster commands (true of nearly all 80 mm thermal printers;
  confirmed by the first test print).

## Approaches
1. **Raw ESC/POS image through the Windows spooler — chosen.** Exact dot-for-dot output,
   no driver scaling. More work; needs ESC/POS support.
2. Silent browser print (Edge kiosk printing). Least work, but still goes through the
   driver's paper size and scaling — the problem being fixed.
3. Draw on the printer through the Windows driver (GDI) from Go. No ESC/POS needed, but the
   custom paper length depends on the driver honouring it.

## Design
**Rasterise (browser, `web/app.js`).** Clone the rendered `#paper` at zoom 1 with guides off,
wrap it in an SVG `<foreignObject>` with the receipt CSS inlined, and draw it onto a canvas at
the printer's resolution (`dpi / 25.4` dots per mm, 8 at 203 dpi). The logo is already a data
URL, so the canvas is not tainted. Convert to 1-bit black/white with a fixed threshold.

**Print head width.** An "80 mm" printer prints only the middle ~72 mm (576 dots at 203 dpi).
New page setting **Printable head width (mm)**, default 72. The image sent covers the paper from
`(paperWidth − headWidth) / 2` to the same distance from the right edge, so the left/right
margins in the design stay measured from the paper edge. If a design margin is smaller than the
unprintable edge, a warning is shown in the stage info line.

**Send (Go).** `POST /api/print` with `{printer, image (PNG data URL), cut}`. Go decodes the PNG,
packs rows into ESC/POS `GS v 0` raster commands in bands of up to 256 rows, adds a short feed
and `GS V` partial cut when "Cut paper" is on, and writes it with winspool
(`OpenPrinterW` → `StartDocPrinterW` with datatype `RAW` → `WritePrinter` → close) via
`syscall` (no external packages). `GET /api/printers` lists installed printers (`EnumPrintersW`)
and the default. Windows-only code lives in `print_windows.go`; `print_other.go` returns
"not supported" so the Mac build still runs.

**UI.** Topbar: printer dropdown + **Print to printer** button. Page section: "Printable head
width (mm)" and "Cut paper after printing" checkbox. The chosen printer, head width and cut
setting are saved in `receipt-design.json` under `printer` (browser storage can't be used: the
app uses a new port on every launch). Success/failure shows a toast with the printer's error.

**Spec export.** The spec's page section also lists the head width and that the receipt is
sent as a raster image (dots), so the developer implementation matches.

## Testing
- Go unit tests for the ESC/POS encoder (bit packing, banding, cut bytes) run on any OS.
- Cross-compile the Windows `.exe`; check rasterisation in the browser on the Mac (the image
  matches the preview).
- The real print test happens on the Windows PC; it can't be run from this Mac.

## Left to the builder
Exact threshold value, feed length before cut, band size within printer limits, styling of the
new controls.
