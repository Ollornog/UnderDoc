//go:build browser

// SPDX-License-Identifier: MIT

package browsertest

import (
	"net"
	"os"
	"path/filepath"
	"strconv"
	"sync/atomic"
	"testing"
	"time"
)

// silent takes connections and never answers, as a bus, its keyring or a display server does that is swapped out on a
// loaded desktop. It counts who came.
func silent(t *testing.T, network, address string) (net.Listener, *atomic.Int32) {
	t.Helper()
	listener, err := net.Listen(network, address)
	if err != nil {
		t.Fatal(err)
	}
	var came atomic.Int32
	held := make(chan net.Conn, 64)
	go func() {
		for {
			c, err := listener.Accept()
			if err != nil {
				close(held)
				return
			}
			came.Add(1)
			held <- c
		}
	}()
	t.Cleanup(func() {
		_ = listener.Close()
		for c := range held {
			_ = c.Close()
		}
	})
	return listener, &came
}

// silentBus is a D-Bus address in this variable that leads to a silent listener.
func silentBus(t *testing.T, variable string) *atomic.Int32 {
	t.Helper()
	// Not t.TempDir: the path of a Unix socket may hold about 100 bytes only.
	dir, err := os.MkdirTemp("", "ud-bus-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	path := filepath.Join(dir, "bus")
	_, came := silent(t, "unix", path)
	t.Setenv(variable, "unix:path="+path)
	return came
}

// silentDisplay sets DISPLAY to a silent X server on TCP: display n is port 6000+n.
func silentDisplay(t *testing.T) *atomic.Int32 {
	t.Helper()
	listener, came := silent(t, "tcp", "127.0.0.1:0")
	port := listener.Addr().(*net.TCPAddr).Port
	if port < 6000 {
		t.Fatalf("no display number for port %d", port)
	}
	t.Setenv("DISPLAY", "127.0.0.1:"+strconv.Itoa(port-6000))
	return came
}

// The Chrome of the tests talks to nothing of the desktop it runs on. A headless Chrome asks the session bus for the
// portal, the keyring and more, and holds its requests until they answer: on a loaded desktop Page.navigate then got no
// answer for 30 s while the test server never saw the request (T-73).
func TestChromeAsksNothingOfTheDesktop(t *testing.T) {
	asked := map[string]*atomic.Int32{
		"the session bus":       silentBus(t, "DBUS_SESSION_BUS_ADDRESS"),
		"the system bus":        silentBus(t, "DBUS_SYSTEM_BUS_ADDRESS"),
		"the accessibility bus": silentBus(t, "AT_SPI_BUS_ADDRESS"),
		"the display":           silentDisplay(t),
	}
	b, base := setup(t)
	b.open(base + "/o/plan")
	b.ready("Network plan")
	// Chrome connects from several of its threads and some of them late: give them time.
	time.Sleep(time.Second)
	for what, came := range asked {
		if n := came.Load(); n != 0 {
			t.Errorf("Chrome connected to %s of the desktop %d times", what, n)
		}
	}
}
