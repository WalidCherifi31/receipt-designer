package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image/png"
	"io"
	"net/http"
	"strings"
)

// rawSender writes bytes to a named printer. Tests replace it with a fake.
var rawSender = sendRaw

// printEnabled is true on Windows. Tests override it to exercise the handler.
var printEnabled = printSupported

type printReq struct {
	Printer string `json:"printer"`
	Image   string `json:"image"` // PNG data URL
	Cut     bool   `json:"cut"`
}

// GET /api/printers lists installed printers and the system default.
func handlePrinters(w http.ResponseWriter, r *http.Request) {
	resp := struct {
		Supported bool     `json:"supported"`
		Printers  []string `json:"printers"`
		Default   string   `json:"default"`
		Error     string   `json:"error,omitempty"`
	}{Supported: printSupported, Printers: []string{}}
	if printSupported {
		names, def, err := listPrinters()
		if err != nil {
			resp.Error = err.Error()
		}
		if names != nil {
			resp.Printers = names
		}
		resp.Default = def
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)
}

// POST /api/print encodes the PNG as ESC/POS raster and sends it RAW to the printer.
func handlePrint(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !printEnabled {
		http.Error(w, errUnsupported.Error(), http.StatusNotImplemented)
		return
	}
	var req printReq
	if err := json.NewDecoder(io.LimitReader(r.Body, 40<<20)).Decode(&req); err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	if strings.TrimSpace(req.Printer) == "" {
		http.Error(w, "choose a printer first", http.StatusBadRequest)
		return
	}
	i := strings.Index(req.Image, ",")
	if i < 0 {
		http.Error(w, "missing receipt image", http.StatusBadRequest)
		return
	}
	raw, err := base64.StdEncoding.DecodeString(req.Image[i+1:])
	if err != nil {
		http.Error(w, "receipt image is not valid base64", http.StatusBadRequest)
		return
	}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		http.Error(w, "receipt image is not a valid PNG", http.StatusBadRequest)
		return
	}
	if err := rawSender(req.Printer, EncodeRaster(img, req.Cut)); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
