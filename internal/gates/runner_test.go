package gates

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

func TestRunnerRunAll(t *testing.T) {
	runner := NewRunner()
	runner.Register(&StackGate{GoModPath: createTempGoMod(t, "module social-network\n\ngo 1.25\n")})

	report := runner.RunAll()
	if report.Overall != "PASS" {
		t.Errorf("expected PASS overall, got %s", report.Overall)
	}
	if len(report.Gates) != 1 {
		t.Errorf("expected 1 gate result, got %d", len(report.Gates))
	}
}

func TestRunnerRunOne(t *testing.T) {
	runner := NewRunner()
	runner.Register(&StackGate{GoModPath: createTempGoMod(t, "module social-network\n\ngo 1.25\n")})

	result, err := runner.RunOne("stack")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Status != "PASS" {
		t.Errorf("expected PASS, got %s", result.Status)
	}

	_, err = runner.RunOne("nonexistent")
	if err == nil {
		t.Error("expected error for nonexistent gate")
	}
}

func TestWriteJSON(t *testing.T) {
	report := Report{
		Overall: "PASS",
		Gates: []Result{
			{Gate: "stack", Status: "PASS", Message: "OK"},
		},
	}
	var buf bytes.Buffer
	err := WriteJSON(&buf, report)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(buf.String(), `"overall": "PASS"`) {
		t.Errorf("unexpected JSON: %s", buf.String())
	}
}

func TestRunnerOnResult(t *testing.T) {
	runner := NewRunner()
	runner.Register(&StackGate{GoModPath: createTempGoMod(t, "module social-network\n\ngo 1.25\n")})

	var called bool
	var calledWith Result
	runner.OnResult = func(res Result) {
		called = true
		calledWith = res
	}

	_ = runner.RunAll()
	if !called {
		t.Error("expected OnResult callback to be called")
	}
	if calledWith.Gate != "stack" {
		t.Errorf("expected callback with gate stack, got %s", calledWith.Gate)
	}
}

// fakeTimedGate is a gate whose Run takes a deterministic, measurable amount
// of time, used to assert the runner records per-gate durations.
type fakeTimedGate struct {
	delay time.Duration
}

func (g *fakeTimedGate) Name() string { return "fake-timed" }

func (g *fakeTimedGate) Run() Result {
	time.Sleep(g.delay)
	return Result{Gate: g.Name(), Status: "PASS", Message: "ok"}
}

// TestRunnerRecordsDuration pins the per-gate timing instrumentation: both
// RunAll and RunOne must report a nonzero wall-clock duration for a gate that
// measurably blocks.
func TestRunnerRecordsDuration(t *testing.T) {
	gate := &fakeTimedGate{delay: 20 * time.Millisecond}

	runner := NewRunner()
	runner.Register(gate)
	report := runner.RunAll()
	if len(report.Gates) != 1 {
		t.Fatalf("expected 1 gate result, got %d", len(report.Gates))
	}
	if report.Gates[0].DurationMs < 10 {
		t.Errorf("expected RunAll to record duration >=10ms, got %dms", report.Gates[0].DurationMs)
	}

	single, err := runner.RunOne("fake-timed")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if single.DurationMs < 10 {
		t.Errorf("expected RunOne to record duration >=10ms, got %dms", single.DurationMs)
	}
}
