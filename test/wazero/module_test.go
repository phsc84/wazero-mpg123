package wazero

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"
)

const (
	md5OK       = 0
	md5Mismatch = 1
	md5None     = 2
)

type info struct {
	rate, channels, bits, md5 int32
	total                     int64
}

type result struct {
	info    info
	samples []float32
	md5     int32
	errors  int32
}

var (
	runtime  wazero.Runtime
	compiled wazero.CompiledModule
)

// instance holds one module instance and the stream it reads.
type instance struct {
	mod api.Module
	src io.Reader
}

func load(t testing.TB) *instance {
	t.Helper()
	ctx := context.Background()
	if compiled == nil {
		wasm, err := os.ReadFile(filepath.Join("..", "..", "out", "mpg123.wasm"))
		if err != nil {
			t.Fatalf("build the module first (build/build.sh): %v", err)
		}
		runtime = wazero.NewRuntime(ctx)
		wasi_snapshot_preview1.MustInstantiate(ctx, runtime)
		in := &instance{}
		current = in
		_, err = runtime.NewHostModuleBuilder("env").
			NewFunctionBuilder().WithFunc(func(ctx context.Context, m api.Module, ptr, n uint32) int32 {
			return current.read(m, ptr, n)
		}).Export("ds_read").Instantiate(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if compiled, err = runtime.CompileModule(ctx, wasm); err != nil {
			t.Fatal(err)
		}
	}
	mod, err := runtime.InstantiateModule(ctx, compiled, wazero.NewModuleConfig().
		WithName("").WithStartFunctions("_initialize"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { mod.Close(ctx) })
	if v := call(t, mod, "ds_abi_version"); v != 1 {
		t.Fatalf("ABI version %d", v)
	}
	return &instance{mod: mod}
}

// current is the instance whose stream ds_read serves (tests run one at a
// time).
var current *instance

func (in *instance) read(m api.Module, ptr, n uint32) int32 {
	if in.src == nil {
		return -1
	}
	buf := make([]byte, n)
	k, err := in.src.Read(buf)
	if k > 0 {
		m.Memory().Write(ptr, buf[:k])
		return int32(k)
	}
	if errors.Is(err, io.EOF) {
		return 0
	}
	return -1
}

func call(t testing.TB, m api.Module, name string, args ...uint64) int32 {
	t.Helper()
	r, err := m.ExportedFunction(name).Call(context.Background(), args...)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return int32(r[0])
}

// decode decodes a whole stream in a fresh instance.
func decode(t testing.TB, stream io.Reader) (result, error) {
	t.Helper()
	in := load(t)
	in.src = stream
	current = in
	var res result
	if rc := call(t, in.mod, "ds_open"); rc != 0 {
		return res, errors.New(message(t, in.mod))
	}
	mem := in.mod.Memory()
	p := uint32(call(t, in.mod, "ds_info"))
	b, _ := mem.Read(p, 24)
	le := binary.LittleEndian
	res.info = info{int32(le.Uint32(b)), int32(le.Uint32(b[4:])), int32(le.Uint32(b[8:])), int32(le.Uint32(b[12:])), int64(le.Uint64(b[16:]))}
	buf := uint32(call(t, in.mod, "ds_buffer"))
	for {
		n := call(t, in.mod, "ds_decode")
		if n < 0 {
			return res, errors.New(message(t, in.mod))
		}
		if n == 0 {
			break
		}
		raw, _ := mem.Read(buf, uint32(n)*uint32(res.info.channels)*4)
		for i := 0; i < len(raw); i += 4 {
			res.samples = append(res.samples, math.Float32frombits(le.Uint32(raw[i:])))
		}
	}
	res.errors = call(t, in.mod, "ds_errors")
	res.md5 = call(t, in.mod, "ds_close")
	return res, nil
}

func message(t testing.TB, m api.Module) string {
	p := uint32(call(t, m, "ds_error"))
	b, _ := m.Memory().Read(p, 128)
	if i := bytes.IndexByte(b, 0); i >= 0 {
		b = b[:i]
	}
	return string(b)
}
