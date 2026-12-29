module github.com/iotames/sitecreator/lib/delivery

go 1.26.0

require github.com/iotames/sitecreator/lib/quality v0.0.0

require (
	github.com/iotames/sitecreator/lib/experience v0.0.0 // indirect
	github.com/santhosh-tekuri/jsonschema/v6 v6.0.3 // indirect
	golang.org/x/text v0.43.0 // indirect
)

replace github.com/iotames/sitecreator/lib/quality => ../quality

replace github.com/iotames/sitecreator/lib/capture => ../capture

replace github.com/iotames/sitecreator/lib/experience => ../experience
