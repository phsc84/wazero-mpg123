package wazero

// This file is identical in wazero-libflac and wazero-mpg123, whose modules
// have the same interface (DeskSafe SPEC-audio RG-9): change it in both at
// once. decode_test.go names the module (wasmFile).

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"
)

const (
	abiVersion = 1

	// Returned by ds_close.
	md5OK       = 0
	md5Mismatch = 1
	md5None     = 2
)

// info is ds_info in the shim's header.
type info struct {
	Rate, Channels, Bits, MD5 int32
	Total                     int64
}

type result struct {
	info    info
	samples []float32
	md5     int32
	errors  int32
}

// module is the compiled module and its runtime, shared by all tests.
type module struct {
	rt       wazero.Runtime
	compiled wazero.CompiledModule
}

var compile = sync.OnceValues(func() (*module, error) {
	ctx := context.Background()
	wasm, err := os.ReadFile(filepath.Join("..", "..", "out", wasmFile))
	if err != nil {
		return nil, fmt.Errorf("build the module first (build/build.sh): %w", err)
	}
	rt := wazero.NewRuntime(ctx)
	wasi_snapshot_preview1.MustInstantiate(ctx, rt)
	_, err = rt.NewHostModuleBuilder("env").
		NewFunctionBuilder().WithFunc(dsRead).Export("ds_read").Instantiate(ctx)
	if err != nil {
		return nil, err
	}
	compiled, err := rt.CompileModule(ctx, wasm)
	if err != nil {
		return nil, err
	}
	return &module{rt, compiled}, nil
})

// streamKey is the context key of the stream that ds_read reads.
type streamKey struct{}

// dsRead is the host function env.ds_read.
func dsRead(ctx context.Context, m api.Module, ptr, n uint32) int32 {
	buf := make([]byte, n)
	k, err := ctx.Value(streamKey{}).(io.Reader).Read(buf)
	if k > 0 {
		m.Memory().Write(ptr, buf[:k])
		return int32(k)
	}
	if errors.Is(err, io.EOF) {
		return 0
	}
	return -1
}

// instance is a fresh instance of the module that reads one stream.
type instance struct {
	t   testing.TB
	ctx context.Context
	mod api.Module
}

func load(t testing.TB, stream io.Reader) *instance {
	t.Helper()
	m, err := compile()
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.WithValue(context.Background(), streamKey{}, stream)
	// No file system, no env, no args: the sandbox of SPEC-thirdparty TP-9.
	mod, err := m.rt.InstantiateModule(ctx, m.compiled, wazero.NewModuleConfig().
		WithName("").WithStartFunctions("_initialize"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { mod.Close(ctx) })
	in := &instance{t, ctx, mod}
	if v := in.call("ds_abi_version"); v != abiVersion {
		t.Fatalf("ABI version %d, want %d", v, abiVersion)
	}
	return in
}

func (in *instance) call(name string) int32 {
	in.t.Helper()
	r, err := in.mod.ExportedFunction(name).Call(in.ctx)
	if err != nil {
		in.t.Fatalf("%s: %v", name, err)
	}
	return int32(r[0])
}

// read returns n bytes at the address that the function called name returns.
func (in *instance) read(name string, n int) []byte {
	in.t.Helper()
	b, ok := in.mod.Memory().Read(uint32(in.call(name)), uint32(n))
	if !ok {
		in.t.Fatalf("%s: %d bytes are out of memory range", name, n)
	}
	return b
}

// failure is the module's message after a failed call.
func (in *instance) failure() error {
	in.t.Helper()
	msg, _, _ := bytes.Cut(in.read("ds_error", 128), []byte{0})
	return errors.New(string(msg))
}

// decode decodes a whole stream in a fresh instance.
func decode(t testing.TB, stream io.Reader) (result, error) {
	t.Helper()
	in := load(t, stream)
	var res result
	if in.call("ds_open") != 0 {
		return res, in.failure()
	}
	if _, err := binary.Decode(in.read("ds_info", binary.Size(res.info)), binary.LittleEndian, &res.info); err != nil {
		t.Fatal(err)
	}
	for {
		n := in.call("ds_decode")
		if n < 0 {
			return res, in.failure()
		}
		if n == 0 {
			break
		}
		raw := in.read("ds_buffer", int(n)*int(res.info.Channels)*4)
		for i := 0; i < len(raw); i += 4 {
			res.samples = append(res.samples, math.Float32frombits(binary.LittleEndian.Uint32(raw[i:])))
		}
	}
	res.errors = in.call("ds_errors")
	res.md5 = in.call("ds_close")
	return res, nil
}

// failingReader returns data, then an error (a cancel in DeskSafe).
type failingReader struct{ r io.Reader }

func (f *failingReader) Read(b []byte) (int, error) {
	n, err := f.r.Read(b)
	if err == io.EOF || n == 0 {
		return 0, errors.New("cancelled")
	}
	return n, nil
}
