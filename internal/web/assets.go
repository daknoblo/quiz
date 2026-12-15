package web

import "embed"

//go:embed assets/*
var Assets embed.FS

func tr(lang, de, en string) string {
	if lang == "en" {
		return en
	}
	return de
}
