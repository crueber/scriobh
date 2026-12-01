module github.com/crueber/scriobh/desktop/shell

go 1.27.4

require (
	aead.dev/minisign v0.3.0
	github.com/crueber/scriobh v0.0.0-00010101000000-000000000000
	github.com/danieljoos/wincred v1.2.3
	github.com/godbus/dbus/v5 v5.2.2
	github.com/wailsapp/wails/v3 v3.1.0
	golang.org/x/net v0.63.0
	golang.org/x/sys v0.50.0
)

require (
	github.com/coder/websocket v1.8.14 // indirect
	github.com/ebitengine/purego v0.11.1 // indirect
	github.com/go-jose/go-jose/v4 v4.1.9 // indirect
	github.com/go-ole/go-ole v1.3.0 // indirect
	golang.org/x/crypto v0.59.0 // indirect
	golang.org/x/term v0.48.0 // indirect
	golang.org/x/text v0.44.0 // indirect
)

replace github.com/crueber/scriobh => ../..

replace github.com/wailsapp/wails/v3 => ./.wails/v3
