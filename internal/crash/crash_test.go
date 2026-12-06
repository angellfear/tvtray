package crash

import (
	"log/slog"
	"strings"
	"testing"
)

func TestGuardLogsAndSurvives(t *testing.T) {
	var buf safeBuf
	log := slog.New(slog.NewTextHandler(&buf, nil))
	func() {
		defer Guard(log, "unit")
		panic("boom")
	}()
	out := buf.String()
	if !strings.Contains(out, "panic recovered") || !strings.Contains(out, "boom") ||
		!strings.Contains(out, "unit") || !strings.Contains(out, "crash.Guard") {
		t.Fatalf("guard output missing pieces:\n%s", out)
	}
}

func TestFatalRethrows(t *testing.T) {
	func() {
		defer func() {
			if recover() == nil {
				t.Fatal("Fatal must re-panic")
			}
		}()
		var buf safeBuf
		log := slog.New(slog.NewTextHandler(&buf, nil))
		defer Fatal(log, "unit")
		panic("boom")
	}()
}

type safeBuf struct{ b []byte }

func (s *safeBuf) Write(p []byte) (int, error) {
	s.b = append(s.b, p...)
	return len(p), nil
}
func (s *safeBuf) String() string { return string(s.b) }
