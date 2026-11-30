package main

import (
	"strings"
	"testing"
)

func TestPrinterProblemReady(t *testing.T) {
	if got := printerProblem(0, 0, 0); got != "" {
		t.Fatalf("ready printer reported %q", got)
	}
}

func TestPrinterProblemOffline(t *testing.T) {
	for _, tc := range []struct{ status, attrs uint32 }{{0x80, 0}, {0x1000, 0}, {0, 0x400}} {
		if got := printerProblem(tc.status, tc.attrs, 0); !strings.Contains(got, "offline") {
			t.Fatalf("status %#x attrs %#x: got %q, want offline message", tc.status, tc.attrs, got)
		}
	}
}

func TestPrinterProblemPaperOut(t *testing.T) {
	if got := printerProblem(0x10, 0, 0); !strings.Contains(got, "out of paper") {
		t.Fatalf("got %q", got)
	}
}

func TestPrinterProblemQueuedJobs(t *testing.T) {
	got := printerProblem(0, 0, 2)
	if !strings.Contains(got, "2 job(s) already waiting") {
		t.Fatalf("got %q", got)
	}
}
