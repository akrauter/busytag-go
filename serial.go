package busytag

import (
	"fmt"
	"time"

	"go.bug.st/serial"
)

// BaudRate is the fixed baud rate for the Busy Tag USB CDC interface, per
// the AT command manual.
const BaudRate = 460800

// readTimeout bounds how long Device.send waits for a reply line before
// giving up; the device normally answers within milliseconds.
const readTimeout = 3 * time.Second

// ListPorts returns the names of available serial ports (e.g. "COM3",
// "/dev/ttyACM0", "/dev/tty.usbmodem1101"). The Busy Tag isn't necessarily
// the only entry - it enumerates as a generic USB CDC device, so the user
// picks the right one.
func ListPorts() ([]string, error) {
	ports, err := serial.GetPortsList()
	if err != nil {
		return nil, fmt.Errorf("busytag: list serial ports: %w", err)
	}
	return ports, nil
}

// Open opens portName at the Busy Tag's fixed baud rate and wraps it as a
// Device. It does not verify the device actually responds to AT commands -
// call Ping (or Connect) for that.
func Open(portName string) (*Device, error) {
	port, err := serial.Open(portName, &serial.Mode{BaudRate: BaudRate})
	if err != nil {
		return nil, fmt.Errorf("busytag: open %s: %w", portName, err)
	}
	if err := port.SetReadTimeout(readTimeout); err != nil {
		port.Close()
		return nil, fmt.Errorf("busytag: configure %s: %w", portName, err)
	}
	return New(port), nil
}

// Connect opens portName and verifies it's actually a responsive Busy Tag
// by sending AT. On failure the port is closed and an error returned.
func Connect(portName string) (*Device, error) {
	d, err := Open(portName)
	if err != nil {
		return nil, err
	}
	if err := d.Ping(); err != nil {
		d.Close()
		return nil, fmt.Errorf("busytag: %s did not respond to AT: %w", portName, err)
	}
	return d, nil
}
