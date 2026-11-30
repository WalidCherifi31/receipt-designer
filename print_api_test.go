package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// withFakeSender enables printing and replaces the spooler for one test.
func withFakeSender(t *testing.T, fn func(string, []byte) error) {
	t.Helper()
	oldS, oldE := rawSender, printEnabled
	rawSender, printEnabled = fn, true
	t.Cleanup(func() { rawSender, printEnabled = oldS, oldE })
}

func pngDataURL(t *testing.T) string {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, filled(8, 1, black)); err != nil {
		t.Fatal(err)
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
}

func postPrint(body string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	handlePrint(rec, httptest.NewRequest(http.MethodPost, "/api/print", strings.NewReader(body)))
	return rec
}

func TestHandlePrintBadJSON(t *testing.T) {
	withFakeSender(t, func(string, []byte) error { return nil })
	if rec := postPrint("{not json"); rec.Code != http.StatusBadRequest {
		t.Fatalf("status %d, want 400", rec.Code)
	}
}

func TestHandlePrintNoPrinter(t *testing.T) {
	withFakeSender(t, func(string, []byte) error { return nil })
	body, _ := json.Marshal(map[string]any{"printer": "", "image": pngDataURL(t), "cut": true})
	if rec := postPrint(string(body)); rec.Code != http.StatusBadRequest {
		t.Fatalf("status %d, want 400", rec.Code)
	}
}

func TestHandlePrintOK(t *testing.T) {
	var calls int
	var gotName string
	var gotData []byte
	withFakeSender(t, func(name string, data []byte) error {
		calls++
		gotName, gotData = name, data
		return nil
	})
	body, _ := json.Marshal(map[string]any{"printer": "TM", "image": pngDataURL(t), "cut": true})
	rec := postPrint(string(body))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status %d, want 204: %s", rec.Code, rec.Body.String())
	}
	if calls != 1 || gotName != "TM" {
		t.Fatalf("sender calls=%d name=%q", calls, gotName)
	}
	if !bytes.HasPrefix(gotData, []byte{0x1B, 0x40}) || !bytes.HasSuffix(gotData, []byte{0x1D, 0x56, 0x42, 0x00}) {
		t.Fatalf("unexpected data % X", gotData)
	}
}

func TestHandlePrintSenderError(t *testing.T) {
	withFakeSender(t, func(string, []byte) error { return errors.New("OpenPrinterW: printer not found") })
	body, _ := json.Marshal(map[string]any{"printer": "TM", "image": pngDataURL(t), "cut": false})
	rec := postPrint(string(body))
	if rec.Code != http.StatusInternalServerError || !strings.Contains(rec.Body.String(), "printer not found") {
		t.Fatalf("status %d body %q", rec.Code, rec.Body.String())
	}
}

func TestHandlePrintUnsupported(t *testing.T) {
	oldE := printEnabled
	printEnabled = false
	t.Cleanup(func() { printEnabled = oldE })
	body, _ := json.Marshal(map[string]any{"printer": "TM", "image": pngDataURL(t), "cut": false})
	if rec := postPrint(string(body)); rec.Code != http.StatusNotImplemented {
		t.Fatalf("status %d, want 501", rec.Code)
	}
}

func TestHandlePrintersUnsupported(t *testing.T) {
	if printSupported {
		t.Skip("Windows build lists real printers")
	}
	rec := httptest.NewRecorder()
	handlePrinters(rec, httptest.NewRequest(http.MethodGet, "/api/printers", nil))
	var resp struct {
		Supported bool     `json:"supported"`
		Printers  []string `json:"printers"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("bad JSON %q: %v", rec.Body.String(), err)
	}
	if resp.Supported || resp.Printers == nil {
		t.Fatalf("got %+v, want supported=false with empty list", resp)
	}
}
