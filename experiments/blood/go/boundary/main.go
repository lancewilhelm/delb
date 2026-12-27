// Command boundary measures what it costs a Go program to use the Blood code:
// inside the process as WebAssembly through wazero, and as a separate process.
//
//	boundary MODULE.wasm BLOOD_COMMAND RUNS thumb|epub FILE...
package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"time"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "boundary:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) < 5 {
		return errors.New("usage: boundary MODULE.wasm BLOOD_COMMAND RUNS thumb|epub FILE...")
	}
	runs, err := strconv.Atoi(args[2])
	if err != nil {
		return err
	}
	code, err := os.ReadFile(args[0])
	if err != nil {
		return err
	}
	ctx := context.Background()
	runtime := wazero.NewRuntime(ctx)
	defer func() { _ = runtime.Close(ctx) }()
	begin := time.Now()
	compiled, err := runtime.CompileModule(ctx, code)
	if err != nil {
		return err
	}
	fmt.Printf("compile\t%.1f ms\n", ms(time.Since(begin)))

	call := func(input []byte) ([]byte, error) {
		// A fresh instance for each call, so that a trap or a leak cannot
		// affect the next one.
		module, err := runtime.InstantiateModule(ctx, compiled, wazero.NewModuleConfig().WithName("").WithStartFunctions("_initialize"))
		if err != nil {
			return nil, err
		}
		defer func() { _ = module.Close(ctx) }()
		return invoke(ctx, module, "delb_"+args[3], input)
	}
	dir, err := os.MkdirTemp("", "boundary-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	target := filepath.Join(dir, "out")

	for _, path := range args[4:] {
		input, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		var viaWasm, viaProcess []byte
		wasm, err := median(runs, func() error { viaWasm, err = call(input); return err })
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		process, err := median(runs, func() error {
			if err := exec.Command(args[1], "out", args[3], path, target).Run(); err != nil {
				return err
			}
			viaProcess, err = os.ReadFile(target)
			return err
		})
		if err != nil {
			return err
		}
		fmt.Printf("%s\twasm %.2f ms\tprocess %.2f ms\tsame output %v\n", filepath.Base(path), wasm, process, bytes.Equal(viaWasm, viaProcess))
	}
	return nil
}

func invoke(ctx context.Context, module api.Module, name string, input []byte) ([]byte, error) {
	size := uint64(len(input))
	room := max(4<<20, 2*size)
	from, err := module.ExportedFunction("blood_alloc").Call(ctx, max(size, 1), 16)
	if err != nil {
		return nil, err
	}
	to, err := module.ExportedFunction("blood_alloc").Call(ctx, room, 16)
	if err != nil {
		return nil, err
	}
	if from[0] == 0 || to[0] == 0 || !module.Memory().Write(uint32(from[0]), input) {
		return nil, errors.New("out of WebAssembly memory")
	}
	n, err := module.ExportedFunction(name).Call(ctx, from[0], size, to[0], room)
	if err != nil {
		return nil, err
	}
	if int64(n[0]) < 0 {
		return nil, fmt.Errorf("refused with %d", int64(n[0]))
	}
	out, ok := module.Memory().Read(uint32(to[0]), uint32(n[0]))
	if !ok {
		return nil, errors.New("result is outside the memory")
	}
	return bytes.Clone(out), nil
}

// median discards one warm-up run.
func median(runs int, f func() error) (float64, error) {
	times := make([]time.Duration, 0, runs+1)
	for range runs + 1 {
		begin := time.Now()
		if err := f(); err != nil {
			return 0, err
		}
		times = append(times, time.Since(begin))
	}
	times = times[1:]
	slices.Sort(times)
	return ms(times[len(times)/2]), nil
}

func ms(d time.Duration) float64 { return float64(d) / 1e6 }
