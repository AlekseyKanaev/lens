//go:build lenscpuprobe && (darwin || linux)

// Supplementary check. Compile alongside the generated fixtures as described
// in README.md. TestProcessCPU measures the two allocation-free stages.
// TestOutputCPU measures the combined projection and serialization stages.
package main

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"runtime"
	"syscall"
	"testing"
	"time"
)

func cpuNanos(t *testing.T) int64 {
	var r syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &r); err != nil {
		t.Fatal(err)
	}
	return r.Utime.Nano() + r.Stime.Nano()
}

func cpuLoop[S, V any](t *testing.T, input []S, project func(*S) V, scan func(*V) int, iterations int, stage string) float64 {
	var elapsed int64
	if stage == "Project" {
		var out V
		start := cpuNanos(t)
		for i := range iterations {
			out = project(&input[i%bankSize])
		}
		elapsed = cpuNanos(t) - start
		runtime.KeepAlive(out)
	} else if stage == "Scan" {
		views := make([]V, bankSize)
		for i := range views {
			views[i] = project(&input[i])
		}
		sum := 0
		start := cpuNanos(t)
		for i := range iterations {
			sum += scan(&views[i%bankSize])
		}
		elapsed = cpuNanos(t) - start
		runtime.KeepAlive(sum)
	} else if stage == "ProjectJSON" {
		start := cpuNanos(t)
		for i := range iterations {
			if _, err := json.Marshal(project(&input[i%bankSize])); err != nil {
				t.Fatal(err)
			}
		}
		elapsed = cpuNanos(t) - start
	} else {
		ctx := context.Background()
		logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
		start := cpuNanos(t)
		for i := range iterations {
			logger.LogAttrs(ctx, slog.LevelInfo, "sample", slog.Any("event", project(&input[i%bankSize])))
		}
		elapsed = cpuNanos(t) - start
	}
	return float64(elapsed) / float64(iterations)
}

func cpuPairs[S, A, B any](t *testing.T, stages []string, fieldsPerSample, width int, makeInput func([]time.Duration) S,
	projectA func(*S) A, scanA func(*A) int, projectB func(*S) B, scanB func(*B) int) {
	ops := fieldsPerSample / width
	for _, k := range []int{0, width / 8, width / 2, width} {
		input := make([]S, bankSize)
		for i, row := range rows(width, k) {
			input[i] = makeInput(row)
		}
		for _, stage := range stages {
			a := func() float64 { return cpuLoop(t, input, projectA, scanA, ops, stage) }
			b := func() float64 { return cpuLoop(t, input, projectB, scanB, ops, stage) }
			a()
			b()
			for pair := 1; pair <= 10; pair++ {
				var flags, bits float64
				if pair%2 == 1 {
					flags, bits = a(), b()
				} else {
					bits, flags = b(), a()
				}
				if flags <= 0 || bits <= 0 {
					t.Fatal("insufficient CPU timer resolution")
				}
				t.Logf("CPU %d %d %s %d %.3f %.3f", width, k, stage, pair, flags, bits)
			}
		}
	}
}

func TestProcessCPU(t *testing.T) {
	runCPU(t, []string{"Project", "Scan"}, 1<<21)
}

func TestOutputCPU(t *testing.T) {
	runCPU(t, []string{"ProjectJSON", "ProjectSlog"}, 1<<16)
}

func runCPU(t *testing.T, stages []string, fields int) {
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(1))
	cpuPairs(t, stages, fields, 16, inputFor16, projectBool16, scanBool16, projectBits16, scanBits16)
	cpuPairs(t, stages, fields, 64, inputFor64, projectBool64, scanBool64, projectBits64, scanBits64)
	cpuPairs(t, stages, fields, 128, inputFor128, projectBool128, scanBool128, projectBits128, scanBits128)
}
