module github.com/iotames/sitecreator

go 1.26.0

require (
	github.com/iotames/easyadmin v0.0.0
	github.com/iotames/sitecreator/lib/agent v0.0.0
	github.com/iotames/sitecreator/lib/experience v0.0.0
)

require (
	modernc.org/sqlite v1.34.5
	github.com/iotames/easyconf v1.2.6 // indirect
	github.com/iotames/easydb v0.7.0 // indirect
	github.com/iotames/easyserver v1.8.0 // indirect
	github.com/iotames/miniutils v1.0.11 // indirect
	golang.org/x/crypto v0.59.0 // indirect
	golang.org/x/net v0.62.0 // indirect
	golang.org/x/sys v0.50.0 // indirect
	golang.org/x/text v0.44.0 // indirect
)

replace (
	github.com/iotames/easyadmin => ./lib/easyadmin
	github.com/iotames/easyconf => ./lib/easyadmin/lib/easyconf
	github.com/iotames/easydb => ./lib/easyadmin/lib/easydb
	github.com/iotames/easyserver => ./lib/easyadmin/lib/easyserver
	github.com/iotames/sitecreator/lib/agent => ./lib/agent
	github.com/iotames/sitecreator/lib/experience => ./lib/experience
)
