package rendering

import "embed"

//go:embed assets/templates/*.html
var templateFS embed.FS

//go:embed assets/static/site.css
var stylesheetSource string

//go:embed assets/static/app.js
var appModuleSource string
