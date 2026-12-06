package web

import "embed"

//go:embed index.html style.css app.js jalali.js sales.js
var Files embed.FS
