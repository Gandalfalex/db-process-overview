//go:build !darwin || !cgo

// Package desktop shows a local web page in a native window.
package desktop

import "errors"

func Run(url, folder string, quit func()) error {
	return errors.New("the desktop app needs macOS and a build with cgo; use: runbook serve")
}

const (
	Quit = iota
	TryAgain
	ChooseOther
)

func Retry(title, text, folder string) int { return Quit }
func ChooseFolder(start string) string     { return "" }
func SetFolder(folder string)              {}
func ShowFolder()                          {}
func OthersHome()                          {}
