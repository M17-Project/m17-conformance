module github.com/jancona/m17-conformance/adapters/go-m17

go 1.26.0

require github.com/jancona/m17 v0.10.5

require (
	github.com/creack/goselect v0.1.2 // indirect
	github.com/go-zeromq/goczmq/v4 v4.2.2 // indirect
	github.com/go-zeromq/zmq4 v0.17.0 // indirect
	github.com/warthog618/go-gpiocdev v0.9.1 // indirect
	github.com/yobert/alsa v0.0.0-20230126204319-85bb7ee02e5b // indirect
	go.bug.st/serial v1.6.2 // indirect
	golang.org/x/sync v0.23.0 // indirect
	golang.org/x/sys v0.48.0 // indirect
	golang.org/x/text v0.42.0 // indirect
	gopkg.in/ini.v1 v1.67.0 // indirect
)

// Copied from github.com/jancona/m17 v0.10.5 go.mod: its modem package needs
// this fork, and replace directives apply only in the main module (F-108).
replace github.com/yobert/alsa => github.com/jancona/alsa v0.0.0-20260224125037-816157b04153
