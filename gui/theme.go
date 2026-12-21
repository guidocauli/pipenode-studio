//go:build !nogui

// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Tema scuro dell'interfaccia nativa.
package gui

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/theme"
)

func rgb(hex uint32) color.NRGBA {
	return color.NRGBA{R: uint8(hex >> 16), G: uint8(hex >> 8), B: uint8(hex), A: 0xff}
}

func rgba(hex uint32, a uint8) color.NRGBA {
	c := rgb(hex)
	c.A = a
	return c
}

var (
	colBg      = rgb(0x0e1014)
	colPanel   = rgb(0x151920)
	colPanel2  = rgb(0x1b2029)
	colInput   = rgb(0x0f1218)
	colBorder  = rgb(0x272e3a)
	colNodeBd  = rgb(0x343c4a)
	colText    = rgb(0xd8dee8)
	colMuted   = rgb(0x8892a2)
	colFaint   = rgb(0x5b6473)
	colAccent  = rgb(0x4fd1c5)
	colOK      = rgb(0x5cc98b)
	colOKDim   = rgb(0x2f6b4b)
	colErr     = rgb(0xf06b6b)
	colWarn    = rgb(0xe8b04b)
	colRun     = rgb(0x5aa9ff)
	colEdge    = rgb(0x3a4352)
	colEdgeOn  = rgb(0x5f8f8b)
	colPortOn  = rgb(0x2a4643)
	colGrid    = rgb(0x1a1f28)
	typeColors = map[string]color.NRGBA{
		"input": rgb(0x5aa9ff), "command": rgb(0x4fd1c5), "script": rgb(0xb18cff),
		"condition": rgb(0xe8b04b), "merge": rgb(0x8fb3c9), "output": rgb(0xf0a35e),
		"foreach": rgb(0xe07bb0), "subpipeline": rgb(0x9fd36a), "logic": rgb(0x7fb2ff),
		"repeat": rgb(0xf08a7a), "nfcore": rgb(0x3fbf8f), "galaxy": rgb(0xf2c14e),
	}
)

// darkTheme è il tema dell'interfaccia; scale ingrandisce testi, spazi e
// icone (preferenza di accessibilità, 0 = 1).
type darkTheme struct{ scale float32 }

// highContrast rende testi, bordi e archi più chiari (preferenza di
// accessibilità): si applica prima di costruire l'interfaccia.
func highContrast() {
	colText = rgb(0xffffff)
	colMuted = rgb(0xc9d1dd)
	colFaint = rgb(0xa3acba)
	colBorder = rgb(0x6b7688)
	colNodeBd = rgb(0x8a95a8)
	colEdge = rgb(0x8d9bb0)
	colGrid = rgb(0x262c37)
	colInput = rgb(0x05070a)
}

func (darkTheme) Color(n fyne.ThemeColorName, _ fyne.ThemeVariant) color.Color {
	switch n {
	case theme.ColorNameBackground:
		return colPanel
	case theme.ColorNameButton:
		return colPanel2
	case theme.ColorNameInputBackground:
		return colInput
	case theme.ColorNameInputBorder:
		return colBorder
	case theme.ColorNameForeground:
		return colText
	case theme.ColorNamePlaceHolder:
		return colFaint
	case theme.ColorNamePrimary, theme.ColorNameFocus:
		return colAccent
	case theme.ColorNameHover:
		return rgba(0xffffff, 0x10)
	case theme.ColorNamePressed:
		return rgba(0xffffff, 0x20)
	case theme.ColorNameSelection:
		return rgba(0x4fd1c5, 0x40)
	case theme.ColorNameSeparator:
		return colBorder
	case theme.ColorNameDisabled:
		return colFaint
	case theme.ColorNameDisabledButton:
		return colPanel
	case theme.ColorNameScrollBar:
		return rgba(0x8892a2, 0x60)
	case theme.ColorNameOverlayBackground, theme.ColorNameMenuBackground:
		return colPanel2
	case theme.ColorNameHeaderBackground:
		return colPanel2
	case theme.ColorNameShadow:
		return rgba(0x000000, 0x80)
	case theme.ColorNameError:
		return colErr
	case theme.ColorNameSuccess:
		return colOK
	case theme.ColorNameWarning:
		return colWarn
	}
	return theme.DefaultTheme().Color(n, theme.VariantDark)
}

func (darkTheme) Font(s fyne.TextStyle) fyne.Resource     { return theme.DefaultTheme().Font(s) }
func (darkTheme) Icon(n fyne.ThemeIconName) fyne.Resource { return theme.DefaultTheme().Icon(n) }

func (t darkTheme) Size(n fyne.ThemeSizeName) float32 {
	k := t.scale
	if k <= 0 {
		k = 1
	}
	return t.baseSize(n) * k
}

func (darkTheme) baseSize(n fyne.ThemeSizeName) float32 {
	switch n {
	case theme.SizeNameText:
		return 13
	case theme.SizeNamePadding:
		return 4
	case theme.SizeNameInnerPadding:
		return 7
	case theme.SizeNameInputRadius, theme.SizeNameSelectionRadius:
		return 5
	case theme.SizeNameSeparatorThickness:
		return 1
	}
	return theme.DefaultTheme().Size(n)
}
