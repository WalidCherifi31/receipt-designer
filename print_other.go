//go:build !windows

package main

import "errors"

const printSupported = false

var errUnsupported = errors.New("Direct printing is available on Windows only")

func listPrinters() ([]string, string, error) { return nil, "", errUnsupported }

func sendRaw(string, []byte) error { return errUnsupported }
