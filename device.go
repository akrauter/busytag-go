// Package busytag is a client for the Luxafor Busy Tag USB AT command
// protocol (firmware 2.0): control the LED bar, display brightness and
// more entirely over a local USB serial connection, no cloud/webhook
// account required.
//
// Reference: https://luxafor.helpscoutdocs.com/article/69-busy-tag-at-command-manual-fw-2-0
package busytag

import (
	"bufio"
	"fmt"
	"io"
	"strings"
	"sync"
)

// AllLEDs selects all 7 LEDs of the front bar (bitmask 1111111).
const AllLEDs uint8 = 127

// CommandError is returned when the device replies with ERROR:<code>.
type CommandError struct {
	Command string
	Raw     string // the raw "ERROR:..." line
}

func (e *CommandError) Error() string {
	return fmt.Sprintf("busytag: command %q failed: %s", e.Command, e.Raw)
}

// Device is an AT-command client for a Busy Tag over any ReadWriteCloser
// transport (a real serial.Port in production, an in-memory fake in tests).
type Device struct {
	rw io.ReadWriteCloser
	r  *bufio.Reader
	mu sync.Mutex
}

// New wraps an already-open transport (typically a serial port opened at
// 460800 baud, per the AT command manual) as a Busy Tag device.
func New(rw io.ReadWriteCloser) *Device {
	return &Device{rw: rw, r: bufio.NewReader(rw)}
}

// Close closes the underlying transport.
func (d *Device) Close() error {
	return d.rw.Close()
}

// Ping sends the bare "AT" test command.
func (d *Device) Ping() error {
	_, err := d.send("AT")
	return err
}

// FirmwareVersion returns the device firmware version (e.g. "2.0"), read
// via AT+GFV.
func (d *Device) FirmwareVersion() (string, error) {
	lines, err := d.send("AT+GFV")
	if err != nil {
		return "", err
	}
	return valueAfterColon(lines, "+FV"), nil
}

// SetSolidColor sets the given LEDs (a 7-bit mask, see AllLEDs) to a solid
// RRGGBB color via AT+SC.
func (d *Device) SetSolidColor(pins uint8, rgb [3]byte) error {
	cmd := fmt.Sprintf("AT+SC=%d,%02X%02X%02X", pins, rgb[0], rgb[1], rgb[2])
	_, err := d.send(cmd)
	return err
}

// SetBrightness sets the LCD display brightness (0-100%) via AT+DB.
func (d *Device) SetBrightness(percent int) error {
	if percent < 0 || percent > 100 {
		return fmt.Errorf("busytag: brightness must be 0-100, got %d", percent)
	}
	_, err := d.send(fmt.Sprintf("AT+DB=%d", percent))
	return err
}

// send writes cmd+"\r\n" and reads response lines until a terminating OK or
// ERROR:<code>. It returns any "+PREFIX:data" lines seen along the way (in
// order), skipping blank lines and async "+evn:" notifications.
func (d *Device) send(cmd string) ([]string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()

	if _, err := d.rw.Write([]byte(cmd + "\r\n")); err != nil {
		return nil, fmt.Errorf("busytag: write %q: %w", cmd, err)
	}

	var dataLines []string
	for {
		line, err := d.r.ReadString('\n')
		trimmed := strings.TrimRight(line, "\r\n")
		if trimmed != "" {
			switch {
			case trimmed == "OK":
				return dataLines, nil
			case strings.HasPrefix(trimmed, "ERROR"):
				return dataLines, &CommandError{Command: cmd, Raw: trimmed}
			case strings.HasPrefix(trimmed, "+evn:"):
				// asynchronous event notification, not part of the reply
			default:
				dataLines = append(dataLines, trimmed)
			}
		}
		if err != nil {
			return dataLines, fmt.Errorf("busytag: read reply to %q: %w", cmd, err)
		}
	}
}

// valueAfterColon finds the first line starting with prefix (e.g. "+FV")
// and returns the text after its colon, trimmed. Returns "" if not found.
func valueAfterColon(lines []string, prefix string) string {
	for _, line := range lines {
		if !strings.HasPrefix(line, prefix) {
			continue
		}
		if idx := strings.IndexByte(line, ':'); idx >= 0 {
			return strings.TrimSpace(line[idx+1:])
		}
	}
	return ""
}
