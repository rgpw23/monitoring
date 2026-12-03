package web

import "embed"

// FS содержит HTML-шаблоны и статические файлы, встроенные в бинарник.
//
//go:embed templates static
var FS embed.FS
