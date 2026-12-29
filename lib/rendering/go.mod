module github.com/iotames/sitecreator/lib/rendering

go 1.26.0

require (
	github.com/iotames/sitecreator/lib/analysis v0.0.0
	github.com/iotames/sitecreator/lib/capture v0.0.0
	github.com/santhosh-tekuri/jsonschema/v6 v6.0.3
)

require (
	golang.org/x/net v0.62.0 // indirect
	golang.org/x/text v0.43.0 // indirect
)

replace github.com/iotames/sitecreator/lib/analysis => ../analysis

replace github.com/iotames/sitecreator/lib/capture => ../capture
