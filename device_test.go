package busytag

import (
	"bufio"
	"io"
	"strings"
	"sync"
	"testing"
	"time"
)

// pipePort adapts a pair of io.Pipe halves to io.ReadWriteCloser, so Device
// can talk to an in-process fake responder over the exact same Read/Write
// contract a real serial.Port offers.
type pipePort struct {
	r *io.PipeReader
	w *io.PipeWriter
}

func (p *pipePort) Read(b []byte) (int, error)  { return p.r.Read(b) }
func (p *pipePort) Write(b []byte) (int, error) { return p.w.Write(b) }
func (p *pipePort) Close() error {
	p.r.Close()
	return p.w.Close()
}

// newFakeDevice wires a Device up to a background goroutine that plays the
// role of the physical Busy Tag: for each line it receives it calls
// respond(cmd) to get the raw reply text to write back (e.g.
// "+FV:2.0\r\nOK\r\n"). Every received command is recorded, in order,
// accessible (after the exchange) via the returned *[]string.
func newFakeDevice(t *testing.T, respond func(cmd string) string) (*Device, *[]string) {
	t.Helper()

	cmdR, cmdW := io.Pipe()
	replyR, replyW := io.Pipe()

	var mu sync.Mutex
	var received []string

	go func() {
		scanner := bufio.NewScanner(cmdR)
		for scanner.Scan() {
			cmd := strings.TrimSpace(scanner.Text())
			mu.Lock()
			received = append(received, cmd)
			mu.Unlock()
			reply := respond(cmd)
			if _, err := io.WriteString(replyW, reply); err != nil {
				return
			}
		}
	}()

	t.Cleanup(func() {
		cmdW.Close()
		replyW.Close()
	})

	dev := New(&pipePort{r: replyR, w: cmdW})
	return dev, &received
}

func TestPingSuccess(t *testing.T) {
	dev, _ := newFakeDevice(t, func(cmd string) string {
		if cmd == "AT" {
			return "OK\r\n"
		}
		return "ERROR:99\r\n"
	})
	if err := dev.Ping(); err != nil {
		t.Fatalf("Ping: %v", err)
	}
}

func TestFirmwareVersion(t *testing.T) {
	dev, _ := newFakeDevice(t, func(cmd string) string {
		if cmd == "AT+GFV" {
			return "+FV:2.0\r\nOK\r\n"
		}
		return "ERROR:99\r\n"
	})
	v, err := dev.FirmwareVersion()
	if err != nil {
		t.Fatalf("FirmwareVersion: %v", err)
	}
	if v != "2.0" {
		t.Fatalf("got %q, want %q", v, "2.0")
	}
}

func TestSetSolidColorSendsExactCommand(t *testing.T) {
	dev, received := newFakeDevice(t, func(cmd string) string {
		return "OK\r\n"
	})
	if err := dev.SetSolidColor(AllLEDs, [3]byte{0xFF, 0x00, 0x00}); err != nil {
		t.Fatalf("SetSolidColor: %v", err)
	}
	waitFor(t, func() bool { return len(*received) == 1 })
	if got := (*received)[0]; got != "AT+SC=127,FF0000" {
		t.Fatalf("sent command = %q, want %q", got, "AT+SC=127,FF0000")
	}
}

func TestSetSolidColorPartialMask(t *testing.T) {
	dev, received := newFakeDevice(t, func(cmd string) string { return "OK\r\n" })
	if err := dev.SetSolidColor(7, [3]byte{0x00, 0xFF, 0x00}); err != nil {
		t.Fatalf("SetSolidColor: %v", err)
	}
	waitFor(t, func() bool { return len(*received) == 1 })
	if got := (*received)[0]; got != "AT+SC=7,00FF00" {
		t.Fatalf("sent command = %q, want %q", got, "AT+SC=7,00FF00")
	}
}

func TestSetBrightness(t *testing.T) {
	dev, received := newFakeDevice(t, func(cmd string) string { return "OK\r\n" })
	if err := dev.SetBrightness(60); err != nil {
		t.Fatalf("SetBrightness: %v", err)
	}
	waitFor(t, func() bool { return len(*received) == 1 })
	if got := (*received)[0]; got != "AT+DB=60" {
		t.Fatalf("sent command = %q, want %q", got, "AT+DB=60")
	}
}

func TestSetBrightnessValidatesRange(t *testing.T) {
	dev, _ := newFakeDevice(t, func(cmd string) string { return "OK\r\n" })
	if err := dev.SetBrightness(101); err == nil {
		t.Fatal("expected error for out-of-range brightness")
	}
	if err := dev.SetBrightness(-1); err == nil {
		t.Fatal("expected error for negative brightness")
	}
}

func TestCommandErrorReturned(t *testing.T) {
	dev, _ := newFakeDevice(t, func(cmd string) string {
		return "ERROR:5\r\n"
	})
	err := dev.Ping()
	if err == nil {
		t.Fatal("expected error")
	}
	cmdErr, ok := err.(*CommandError)
	if !ok {
		t.Fatalf("expected *CommandError, got %T: %v", err, err)
	}
	if cmdErr.Raw != "ERROR:5" {
		t.Fatalf("unexpected raw error: %q", cmdErr.Raw)
	}
}

func TestAsyncEventLinesAreIgnored(t *testing.T) {
	dev, _ := newFakeDevice(t, func(cmd string) string {
		return "+evn:SP,animation.gif\r\nOK\r\n"
	})
	if err := dev.Ping(); err != nil {
		t.Fatalf("Ping: %v", err)
	}
}

func TestMultipleSequentialCommands(t *testing.T) {
	dev, received := newFakeDevice(t, func(cmd string) string {
		switch cmd {
		case "AT":
			return "OK\r\n"
		case "AT+GFV":
			return "+FV:2.0\r\nOK\r\n"
		case "AT+SC=127,0000FF":
			return "OK\r\n"
		default:
			return "ERROR:99\r\n"
		}
	})

	if err := dev.Ping(); err != nil {
		t.Fatalf("Ping: %v", err)
	}
	if v, err := dev.FirmwareVersion(); err != nil || v != "2.0" {
		t.Fatalf("FirmwareVersion: v=%q err=%v", v, err)
	}
	if err := dev.SetSolidColor(AllLEDs, [3]byte{0, 0, 0xFF}); err != nil {
		t.Fatalf("SetSolidColor: %v", err)
	}

	waitFor(t, func() bool { return len(*received) == 3 })
	want := []string{"AT", "AT+GFV", "AT+SC=127,0000FF"}
	for i, w := range want {
		if (*received)[i] != w {
			t.Fatalf("command %d = %q, want %q", i, (*received)[i], w)
		}
	}
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting for condition")
		}
		time.Sleep(time.Millisecond)
	}
}
