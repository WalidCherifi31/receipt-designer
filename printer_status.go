package main

import "fmt"

// Windows PRINTER_INFO_2 status/attribute bits (winspool.h). Kept OS-neutral so
// the message logic is testable on any platform.
const (
	printerStatusPaused           = 0x1
	printerStatusError            = 0x2
	printerStatusPaperJam         = 0x8
	printerStatusPaperOut         = 0x10
	printerStatusOffline          = 0x80
	printerStatusNotAvailable     = 0x1000
	printerStatusUserIntervention = 0x100000
	printerStatusDoorOpen         = 0x400000
	printerAttributeWorkOffline   = 0x400
)

// printerProblem returns why a job should not be sent now, or "" when the
// printer looks ready. Jobs already waiting usually mean the printer is
// unplugged or off; sending more would print duplicates once it comes back.
func printerProblem(status, attributes, jobs uint32) string {
	switch {
	case status&(printerStatusOffline|printerStatusNotAvailable) != 0, attributes&printerAttributeWorkOffline != 0:
		return "the printer is offline — check it is switched on and the USB cable is connected"
	case status&printerStatusPaperOut != 0:
		return "the printer is out of paper"
	case status&printerStatusPaperJam != 0:
		return "the printer has a paper jam"
	case status&printerStatusDoorOpen != 0:
		return "the printer cover is open"
	case status&printerStatusPaused != 0:
		return "the printer is paused in Windows"
	case status&(printerStatusError|printerStatusUserIntervention) != 0:
		return "the printer reports an error — check it"
	case jobs > 0:
		return fmt.Sprintf("%d job(s) already waiting in the printer queue — check the printer is on and connected, or clear the queue in Windows", jobs)
	}
	return ""
}
