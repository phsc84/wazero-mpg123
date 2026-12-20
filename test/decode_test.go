// Package test checks the built module (out/mpg123.wasm) end to end with
// wazero. Locally it decodes hand-made frames; in CI it also compares the
// decoded samples of MP3s made by lame with a native mpg123 built from the
// same tarball with the same decoder (generic, float output: SPEC-audio
// AS-2 in DeskSafe).
//
// Run after build/build.sh:  cd test && go test ./...
package test

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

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
		wasm, err := os.ReadFile(filepath.Join("..", "out", "mpg123.wasm"))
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

// silentFrame is an MPEG-1 Layer III frame (128 kbit/s, 44.1 kHz, joint
// stereo) whose side info and main data are all zero: it decodes to 1152
// samples of silence.
func silentFrame(pad bool) []byte {
	h := []byte{0xFF, 0xFB, 0x90, 0x40}
	n := 417
	if pad {
		h[2] |= 0x02
		n++
	}
	f := make([]byte, n)
	copy(f, h)
	return f
}

func silence(frames int) []byte {
	var b []byte
	for i := range frames {
		b = append(b, silentFrame(i%3 == 1)...)
	}
	return b
}

func TestSilentFrames(t *testing.T) {
	res, err := decode(t, bytes.NewReader(silence(100)))
	if err != nil {
		t.Fatal(err)
	}
	if res.info.rate != 44100 || res.info.channels != 2 || res.info.md5 != 0 {
		t.Errorf("info %+v", res.info)
	}
	// Without a LAME tag nothing is cut: 100 frames of 1152 samples.
	if len(res.samples) != 100*1152*2 {
		t.Errorf("%d samples", len(res.samples))
	}
	for i, s := range res.samples {
		if s != 0 {
			t.Fatalf("sample %d = %v, want silence", i, s)
		}
	}
	if res.md5 != md5None || res.errors != 0 {
		t.Errorf("close %d, errors %d", res.md5, res.errors)
	}
}

func TestNotMPEG(t *testing.T) {
	for _, b := range [][]byte{[]byte("this is not audio at all, just text"), make([]byte, 5000), nil} {
		if _, err := decode(t, bytes.NewReader(b)); err == nil {
			t.Errorf("%d bytes of non-audio were accepted", len(b))
		}
	}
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

func TestAbort(t *testing.T) {
	_, err := decode(t, &failingReader{bytes.NewReader(silence(200)[:40000])})
	if err == nil {
		t.Error("a failing read wasn't reported")
	}
}

// signal is a stereo test signal: a sine per channel plus noise, 16 bit.
func signal(frames, channels int, seed uint64) []int16 {
	r := rand.New(rand.NewPCG(seed, 1))
	out := make([]int16, frames*channels)
	for i := range frames {
		for c := range channels {
			v := 0.5*math.Sin(2*math.Pi*float64(i)*float64(220*(c+1))/44100) + 0.05*(r.Float64()*2-1)
			out[i*channels+c] = int16(math.Round(v * 32767))
		}
	}
	return out
}

// TestAgainstNative compares with a native mpg123 built from the same
// tarball with the generic decoder (CI: MPG123_NATIVE), for MP3s that lame
// made, and measures the speed (SPEC-audio AS-2, AS-3).
func TestAgainstNative(t *testing.T) {
	native := os.Getenv("MPG123_NATIVE")
	lame, err := exec.LookPath("lame")
	if native == "" || err != nil {
		t.Skip("needs MPG123_NATIVE and the lame command")
	}
	dir := t.TempDir()
	for _, c := range []struct {
		name     string
		channels int
		rate     string
		seconds  int
		args     []string
	}{
		{"CBR 320 stereo", 2, "44.1", 60, []string{"-b", "320"}},
		{"VBR V2 joint stereo", 2, "44.1", 20, []string{"-V", "2"}},
		{"CBR 128 mono", 1, "44.1", 10, []string{"-b", "128", "-m", "m"}},
		{"MPEG-2 22.05 kHz", 2, "22.05", 10, []string{"-b", "64", "--resample", "22.05"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			pcm := signal(44100*c.seconds, c.channels, 3)
			raw := make([]byte, 2*len(pcm))
			for i, s := range pcm {
				binary.LittleEndian.PutUint16(raw[2*i:], uint16(s))
			}
			in, mp3 := filepath.Join(dir, "in.raw"), filepath.Join(dir, "out.mp3")
			os.WriteFile(in, raw, 0o644)
			args := append([]string{"--silent", "-r", "-s", "44.1", "--bitwidth", "16", "--signed", "--little-endian",
				"-m", map[int]string{1: "m", 2: "j"}[c.channels]}, c.args...)
			if o, err := exec.Command(lame, append(args, in, mp3)...).CombinedOutput(); err != nil {
				t.Fatalf("lame: %v %s", err, o)
			}
			data, _ := os.ReadFile(mp3)
			ref, err := exec.Command(native, "-q", "-e", "f32", "-s", mp3).Output()
			if err != nil {
				t.Fatalf("native mpg123: %v", err)
			}
			start := time.Now()
			res, err := decode(t, bytes.NewReader(data))
			elapsed := time.Since(start)
			if err != nil {
				t.Fatal(err)
			}
			want := make([]float32, len(ref)/4)
			for i := range want {
				want[i] = math.Float32frombits(binary.LittleEndian.Uint32(ref[4*i:]))
			}
			if len(res.samples) != len(want) {
				t.Fatalf("%d samples, native %d", len(res.samples), len(want))
			}
			var maxDiff float64
			for i := range want {
				maxDiff = max(maxDiff, math.Abs(float64(res.samples[i]-want[i])))
			}
			// Bit-exact output isn't expected: clang for WebAssembly and gcc for x86
			// round some float operations differently. Seen: about 2e-6 of full
			// scale (-113 dB), far below what changes a loudness measurement.
			if maxDiff > 1e-5 {
				t.Errorf("max difference to native %g", maxDiff)
			}
			t.Logf("%s: %d samples per channel (encoded %d), max difference %g; decoded %d s in %v (%.0fx real time; 1 h ≈ %.1f s)",
				c.name, len(want)/c.channels, len(pcm)/c.channels, maxDiff, c.seconds, elapsed.Round(time.Millisecond),
				float64(c.seconds)/elapsed.Seconds(), 3600*elapsed.Seconds()/float64(c.seconds))
		})
	}
}
