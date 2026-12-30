module github.com/iotames/sitecreator

go 1.26.0

require (
	github.com/iotames/easyadmin v0.0.0
	github.com/iotames/sitecreator/lib/agent v0.0.0
	github.com/iotames/sitecreator/lib/analysis v0.0.0
	github.com/iotames/sitecreator/lib/capture v0.0.0
	github.com/iotames/sitecreator/lib/codexcli v0.0.0
	github.com/iotames/sitecreator/lib/content v0.0.0
	github.com/iotames/sitecreator/lib/delivery v0.0.0-00010101000000-000000000000
	github.com/iotames/sitecreator/lib/discovery v0.0.0
	github.com/iotames/sitecreator/lib/experience v0.0.0
	github.com/iotames/sitecreator/lib/quality v0.0.0
	github.com/iotames/sitecreator/lib/rendering v0.0.0
	github.com/iotames/sitecreator/lib/solutionpacks v0.0.0
	github.com/iotames/sitecreator/lib/solutionpacks/b2b-catalog v0.0.0-00010101000000-000000000000
)

require (
	github.com/dustin/go-humanize v1.0.1 // indirect
	github.com/google/uuid v1.6.0 // indirect
	github.com/mattn/go-isatty v0.0.20 // indirect
	github.com/ncruces/go-strftime v0.1.9 // indirect
	github.com/remyoudompheng/bigfft v0.0.0-20230129092748-24d4a6f8daec // indirect
	github.com/santhosh-tekuri/jsonschema/v6 v6.0.3
	modernc.org/libc v1.55.3 // indirect
	modernc.org/mathutil v1.6.0 // indirect
	modernc.org/memory v1.8.0 // indirect
)

require (
	github.com/iotames/easyconf v1.2.6 // indirect
	github.com/iotames/easydb v0.7.0 // indirect
	github.com/iotames/easyserver v1.8.0 // indirect
	github.com/iotames/miniutils v1.0.11 // indirect
	golang.org/x/crypto v0.61.0 // indirect
	golang.org/x/net v0.65.0
	golang.org/x/sys v0.51.0 // indirect
	golang.org/x/text v0.45.0 // indirect
	modernc.org/sqlite v1.34.5
)

replace (
	github.com/iotames/easyadmin => ./lib/easyadmin
	github.com/iotames/easyconf => ./lib/easyadmin/lib/easyconf
	github.com/iotames/easydb => ./lib/easyadmin/lib/easydb
	github.com/iotames/easyserver => ./lib/easyadmin/lib/easyserver
	github.com/iotames/sitecreator/lib/agent => ./lib/agent
	github.com/iotames/sitecreator/lib/analysis => ./lib/analysis
	github.com/iotames/sitecreator/lib/capture => ./lib/capture
	github.com/iotames/sitecreator/lib/codexcli => ./lib/codexcli
	github.com/iotames/sitecreator/lib/content => ./lib/content
	github.com/iotames/sitecreator/lib/delivery => ./lib/delivery
	github.com/iotames/sitecreator/lib/discovery => ./lib/discovery
	github.com/iotames/sitecreator/lib/experience => ./lib/experience
	github.com/iotames/sitecreator/lib/quality => ./lib/quality
	github.com/iotames/sitecreator/lib/rendering => ./lib/rendering
	github.com/iotames/sitecreator/lib/solutionpacks => ./lib/solutionpacks
	github.com/iotames/sitecreator/lib/solutionpacks/b2b-catalog => ./lib/solutionpacks/b2b-catalog
)
