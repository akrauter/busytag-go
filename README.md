# busytag-go

A Go client for the [Luxafor Busy Tag](https://luxafor.com/busy-tag/) USB AT
command protocol (firmware 2.0): set the LED bar color, LCD brightness, and
more — entirely over a local USB serial connection. No cloud account or
webhook required.

Reference: [Busy Tag AT Command Manual FW 2.0](https://luxafor.helpscoutdocs.com/article/69-busy-tag-at-command-manual-fw-2-0)

## Install

```bash
go get github.com/akrauter/busytag-go
```

## Usage

```go
package main

import (
	"log"

	"github.com/akrauter/busytag-go"
)

func main() {
	dev, err := busytag.Connect("/dev/ttyACM0") // or "COM3" on Windows
	if err != nil {
		log.Fatal(err)
	}
	defer dev.Close()

	fv, err := dev.FirmwareVersion()
	if err != nil {
		log.Fatal(err)
	}
	log.Println("firmware:", fv)

	// All 7 LEDs solid red.
	if err := dev.SetSolidColor(busytag.AllLEDs, [3]byte{0xFF, 0x00, 0x00}); err != nil {
		log.Fatal(err)
	}

	// Display brightness to 60%.
	if err := dev.SetBrightness(60); err != nil {
		log.Fatal(err)
	}
}
```

To find the right port name:

```go
ports, err := busytag.ListPorts()
```

`busytag.Connect` opens the port at the device's fixed 460800 baud rate and
verifies it's actually responsive (`AT` → `OK`) before returning; use
`busytag.Open` instead if you want to skip that check.

## API

- `Connect(portName string) (*Device, error)` — open + verify a port.
- `Open(portName string) (*Device, error)` — open without verification.
- `ListPorts() ([]string, error)` — list available serial ports.
- `(*Device) Ping() error` — `AT`.
- `(*Device) FirmwareVersion() (string, error)` — `AT+GFV`.
- `(*Device) SetSolidColor(pins uint8, rgb [3]byte) error` — `AT+SC`. `pins`
  is a 7-bit LED mask (`AllLEDs` = all of them, see the manual for
  individual LEDs).
- `(*Device) SetBrightness(percent int) error` — `AT+DB`.
- `(*Device) Close() error`

`Device` wraps any `io.ReadWriteCloser`, not just a real serial port (see
`New`) — useful for testing against a fake transport, which is exactly how
this package's own tests work (no hardware required to run `go test ./...`).

Custom LED patterns (`AT+CP`/`AT+PP`), image upload/display (`AT+UF`/
`AT+SP`), and file management aren't implemented yet — only what's needed
for a simple status-color indicator. Pull requests welcome.

## License

MIT
