package main

import (
	"errors"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestParseMode(t *testing.T) {
	cases := []struct {
		in     string
		flag   string
		layout string
		frames int
	}{
		{"quad", "quad", "quad", 4},
		{"SIX", "six", "six-sided", 6},
		{"six-sided", "six", "six-sided", 6},
		{"single", "single", "single", 1},
		{"dual", "dual", "dual", 2},
	}
	for _, tc := range cases {
		spec, err := parseMode(tc.in)
		if err != nil {
			t.Fatalf("parseMode(%q): %v", tc.in, err)
		}
		if spec.flag != tc.flag || spec.layout != tc.layout || spec.frames != tc.frames {
			t.Fatalf("parseMode(%q) = %+v", tc.in, spec)
		}
	}
	if _, err := parseMode("auto"); err == nil {
		t.Fatal("auto mode should be rejected")
	}
}

func TestValidateSheet(t *testing.T) {
	quad, err := parseMode("quad")
	if err != nil {
		t.Fatal(err)
	}
	six, err := parseMode("six")
	if err != nil {
		t.Fatal(err)
	}
	single, err := parseMode("single")
	if err != nil {
		t.Fatal(err)
	}

	if err := validateSheet(image.Rect(0, 0, 128, 32), quad); err != nil {
		t.Fatalf("128x32 quad: %v", err)
	}
	if err := validateSheet(image.Rect(0, 0, 192, 32), six); err != nil {
		t.Fatalf("192x32 six: %v", err)
	}
	if err := validateSheet(image.Rect(0, 0, 48, 48), single); err != nil {
		t.Fatalf("single: %v", err)
	}

	if err := validateSheet(image.Rect(0, 0, 78, 52), quad); err == nil {
		t.Fatal("width 78 is not divisible by 4")
	}
	if err := validateSheet(image.Rect(0, 0, 48, 48), quad); err == nil {
		t.Fatal("a square image is not a horizontal quad sheet")
	}
	if err := validateSheet(image.Rect(0, 0, 128, 32), six); err == nil {
		t.Fatal("128 is not divisible by 6")
	}
	if err := validateSheet(image.Rect(0, 0, 1200, 100), quad); err == nil {
		t.Fatal("sheets above 1024px must be rejected")
	}
}

func TestUsage(t *testing.T) {
	if err := run([]string{"-h"}); err != nil {
		t.Fatal(err)
	}
	err := run(nil)
	var usage *usageError
	if !errors.As(err, &usage) {
		t.Fatalf("missing flags: got %v", err)
	}
	err = run([]string{"-input", "missing.png"})
	if !errors.As(err, &usage) {
		t.Fatalf("missing mode: got %v", err)
	}
}

func TestRunQuadDemo(t *testing.T) {
	objPath := filepath.Join(t.TempDir(), "character.obj")
	err := run([]string{
		"-input", filepath.Join("demos", "sci-Sheet-export.png"),
		"-mode", "quad",
		"-depth", "1.5",
		"-output", objPath,
	})
	if err != nil {
		t.Fatal(err)
	}
	obj := readFile(t, objPath)
	mtlPath := strings.TrimSuffix(objPath, ".obj") + ".mtl"
	mtl := readFile(t, mtlPath)
	assertMesh(t, obj, mtl, "character.mtl")
	if strings.Contains(obj, "placeholder.mtl") {
		t.Fatal("obj still references placeholder.mtl")
	}
}

func TestDepthScalesMesh(t *testing.T) {
	dir := t.TempDir()
	low := filepath.Join(dir, "low.obj")
	high := filepath.Join(dir, "high.obj")
	input := filepath.Join("demos", "sci-Sheet-export.png")
	if err := run([]string{"-input", input, "-mode", "quad", "-depth", "1", "-output", low}); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"-input", input, "-mode", "quad", "-depth", "2", "-output", high}); err != nil {
		t.Fatal(err)
	}
	z1 := maxAbsZ(readFile(t, low))
	z2 := maxAbsZ(readFile(t, high))
	if z1 <= 0 {
		t.Fatal("depth 1 produced a flat Z mesh")
	}
	ratio := z2 / z1
	if math.Abs(ratio-2) > 0.02 {
		t.Fatalf("depth scale did not double Z: max|Z| %v vs %v (ratio %v)", z1, z2, ratio)
	}
}

func TestRunSixSheet(t *testing.T) {
	dir := t.TempDir()
	sheet := filepath.Join(dir, "six.png")
	writeSolidSheet(t, sheet, 8, 8, 6)
	objPath := filepath.Join(dir, "out.obj")
	if err := run([]string{"-input", sheet, "-mode", "six", "-depth", "1", "-output", objPath}); err != nil {
		t.Fatal(err)
	}
	obj := readFile(t, objPath)
	mtl := readFile(t, strings.TrimSuffix(objPath, ".obj")+".mtl")
	assertMesh(t, obj, mtl, "out.mtl")
}

func TestRunRejectsBadSheet(t *testing.T) {
	err := run([]string{
		"-input", filepath.Join("demos", "tree2.png"),
		"-mode", "quad",
		"-output", filepath.Join(t.TempDir(), "nope.obj"),
	})
	if err == nil {
		t.Fatal("square sprite was accepted as a quad sheet")
	}
	var usage *usageError
	if errors.As(err, &usage) {
		t.Fatalf("bad sheet should be a generation error, got usage: %v", err)
	}
	if !strings.Contains(err.Error(), "wider than it is tall") {
		t.Fatalf("unexpected error: %v", err)
	}

	err = run([]string{"-input", filepath.Join("demos", "no-such.png"), "-mode", "quad", "-output", filepath.Join(t.TempDir(), "nope.obj")})
	if err == nil {
		t.Fatal("missing file succeeded")
	}
}

func TestRunSingleDemo(t *testing.T) {
	objPath := filepath.Join(t.TempDir(), "tree.obj")
	err := run([]string{
		"-input", filepath.Join("demos", "tree2.png"),
		"-mode", "single",
		"-shape", "flat",
		"-flat-depth", "4",
		"-depth", "1",
		"-output", objPath,
	})
	if err != nil {
		t.Fatal(err)
	}
	obj := readFile(t, objPath)
	mtl := readFile(t, strings.TrimSuffix(objPath, ".obj")+".mtl")
	assertMesh(t, obj, mtl, "tree.mtl")
}

func writeSolidSheet(t *testing.T, path string, frameW, frameH, frames int) {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, frameW*frames, frameH))
	for x := 0; x < frameW*frames; x++ {
		frame := x / frameW
		for y := 0; y < frameH; y++ {
			img.SetNRGBA(x, y, color.NRGBA{R: uint8(30 + 30*frame), G: 90, B: 140, A: 255})
		}
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func assertMesh(t *testing.T, obj, mtl, wantMtl string) {
	t.Helper()
	verts := 0
	faces := 0
	mtllib := ""
	used := map[string]bool{}
	for _, line := range strings.Split(obj, "\n") {
		switch {
		case strings.HasPrefix(line, "mtllib "):
			mtllib = strings.TrimSpace(strings.TrimPrefix(line, "mtllib "))
		case strings.HasPrefix(line, "v "):
			verts++
		case strings.HasPrefix(line, "usemtl "):
			used[strings.TrimSpace(strings.TrimPrefix(line, "usemtl "))] = true
		case strings.HasPrefix(line, "f "):
			faces++
			fields := strings.Fields(line)[1:]
			if len(fields) != 4 {
				t.Fatalf("face is not a quad: %s", line)
			}
			for _, field := range fields {
				n, err := strconv.Atoi(field)
				if err != nil || n < 1 || n > verts {
					t.Fatalf("bad face index %q with %d verts in %s", field, verts, line)
				}
			}
		}
	}
	if faces == 0 || verts == 0 {
		t.Fatalf("mesh is empty (verts %d faces %d)", verts, faces)
	}
	if mtllib != wantMtl {
		t.Fatalf("mtllib = %q, want %q", mtllib, wantMtl)
	}
	defined := map[string]bool{}
	kd := 0
	for _, line := range strings.Split(mtl, "\n") {
		if strings.HasPrefix(line, "newmtl ") {
			defined[strings.TrimSpace(strings.TrimPrefix(line, "newmtl "))] = true
		}
		if strings.HasPrefix(line, "Kd ") {
			kd++
		}
	}
	if kd == 0 {
		t.Fatal("mtl has no Kd colors")
	}
	for name := range used {
		if !defined[name] {
			t.Fatalf("obj uses material %s missing from mtl", name)
		}
	}
}

func maxAbsZ(obj string) float64 {
	maxZ := 0.0
	for _, line := range strings.Split(obj, "\n") {
		if !strings.HasPrefix(line, "v ") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) != 4 {
			continue
		}
		z, err := strconv.ParseFloat(fields[3], 64)
		if err != nil {
			continue
		}
		if math.Abs(z) > maxZ {
			maxZ = math.Abs(z)
		}
	}
	return maxZ
}
