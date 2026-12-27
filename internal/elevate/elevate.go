// Package elevate runs the installer again with administrator rights on Windows (the UAC prompt), and follows
// what it reports. The elevated process is a new one, with its own hidden console, so nothing can be read from its
// output: it is told to write its events to a file (--events-file), which this side follows until it exits.
package elevate

import (
	"bufio"
	"encoding/json"
	"io"
	"os"
	"strings"
	"time"

	"github.com/waypointmu/lsinst/internal/front"
)

// Proc is an elevated install that is running.
type Proc struct {
	Events <-chan front.Event
	// Wait blocks until it ends and returns its exit code (and what it wrote to its error file).
	Wait func() (code int, stderr string, err error)
	// Cancel asks it to stop.
	Cancel func()
}

// Follow reads JSON event lines from the file as they are appended, until done is closed, then to the end.
func Follow(path string, done <-chan struct{}) <-chan front.Event {
	ch := make(chan front.Event, 64)
	go func() {
		defer close(ch)
		var f *os.File
		var rd *bufio.Reader
		var partial string
		emit := func() bool {
			progressed := false
			for {
				line, err := rd.ReadString('\n')
				partial += line
				if err != nil {
					return progressed
				}
				text := strings.TrimSpace(partial)
				partial = ""
				var ev front.Event
				if text != "" && json.Unmarshal([]byte(text), &ev) == nil && ev.Event != "" {
					ch <- ev
					progressed = true
				}
			}
		}
		stopped := false
		for {
			if f == nil {
				var err error
				if f, err = os.Open(path); err == nil {
					rd = bufio.NewReaderSize(f, 1<<20)
				}
			}
			if f != nil {
				emit()
			}
			if stopped {
				break
			}
			select {
			case <-done:
				stopped = true // one more pass to read the last lines
			case <-time.After(100 * time.Millisecond):
			}
		}
		if f != nil {
			f.Close()
		}
	}()
	return ch
}

var _ = io.EOF
