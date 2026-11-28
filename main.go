/*
 * Headless CLI for the 2D-to-3D voxelizer.
 * Voxelization lives in backend/. This file only parses flags, checks the
 * sprite sheet, and writes the OBJ/MTL the generator already produces.
 */

package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"flag"
	"fmt"
	"image"
	_ "image/png"
	"io"
	"math"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"strings"

	"pix2dTo3dApp/backend"
	"pix2dTo3dApp/backend/logger"
)

const usageText = `Usage:
  voxelizer -input <sheet.png> -mode <quad|six> -output <model.obj> [options]

Example:
  voxelizer -input frames.png -mode quad -depth 1.5 -output character.obj

Required:
  -input string
        Path to a PNG sprite sheet.
  -mode string
        quad, six, single, or dual.
        quad:   horizontal 4 frames in order Left, Front, Right, Back
        six:    horizontal 6 frames in order Left, Front, Right, Back, Top, Bottom
        dual:   horizontal 2 frames in order Front, Back
        single: one sprite

Output:
  -output string
        Destination .obj path. A .mtl file with the same base name is written
        beside it, and the .obj references that file. When omitted, the tool
        writes <input stem>.obj in the current directory.

Depth and shape (the same controls the generator already uses):
  -depth float
        Z-axis scale applied to the finished mesh.
        Default is 1 for quad and six, and 0.8 for single and dual.
  -shape string
        rounded or flat. Default is rounded.
        quad and six always extrude flat (half a frame). The generator sets that.
  -flat-depth float
        Extrusion depth for a flat single or dual sprite. Default is 5.
        Ignored for quad and six.
  -steepness float
        Rounded steepness curve (capsule power). Default is 0.55.
        Used by single and dual rounded shapes.
  -thickness float
        Rounded base thickness. Default is 2.
        Used by single and dual rounded shapes.
  -voxel-scale float
        Voxel size factor. 1 means one pixel per voxel. Default is 1.
        Values below 1 are rejected; the generator would clamp them to 1.
  -repeated
        Single mode: paint the front sprite on the back. With -shape flat,
        the front sprite is also mapped across the sides.
  -biased
        Single and dual rounded shapes: apply the top, middle, and bottom
        depth multipliers below.
  -bias-top float
        Top depth multiplier. Default is 1.
  -bias-middle float
        Middle depth multiplier. Default is 1.
  -bias-bottom float
        Bottom depth multiplier. Default is 1.

Other:
  -debug
        Print generator debug logs on stderr.

Exit status:
  0  model written
  1  the sheet or the generation failed
  2  the command line is wrong

Sprite sheet rules for quad, six, and dual:
  The PNG is one horizontal row of equal frames.
  Width is divisible by the frame count, the sheet is wider than it is tall,
  and both sides are at most 1024 pixels (the generator rescales anything
  larger, which would move the frame cuts).
`

// usageError means the command line is wrong. main exits with status 2.
type usageError struct{ msg string }

func (e *usageError) Error() string { return e.msg }

type modeSpec struct {
	flag    string // canonical name printed to the user
	layout  string // backend.Settings.Layout
	frames  int
	order   string
	rounded bool // original UI default depth is 0.8 only for these
}

func parseMode(raw string) (modeSpec, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "quad", "4":
		return modeSpec{flag: "quad", layout: "quad", frames: 4, order: "Left, Front, Right, Back"}, nil
	case "six", "six-sided", "6", "sixsided":
		return modeSpec{flag: "six", layout: "six-sided", frames: 6, order: "Left, Front, Right, Back, Top, Bottom"}, nil
	case "dual", "2":
		return modeSpec{flag: "dual", layout: "dual", frames: 2, order: "Front, Back", rounded: true}, nil
	case "single", "1":
		return modeSpec{flag: "single", layout: "single", frames: 1, order: "Front", rounded: true}, nil
	default:
		return modeSpec{}, &usageError{msg: "mode must be quad, six, single, or dual"}
	}
}

func main() {
	// Same soft cap the desktop app used, so a large sheet cannot grow without bound.
	debug.SetMemoryLimit(2 * 1024 * 1024 * 1024)

	if err := run(os.Args[1:]); err != nil {
		var usage *usageError
		if errors.As(err, &usage) {
			fmt.Fprint(os.Stderr, usageText)
		}
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		if errors.As(err, &usage) {
			os.Exit(2)
		}
		os.Exit(1)
	}
}

func run(args []string) error {
	fs := flag.NewFlagSet("voxelizer", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.Usage = func() {}

	input := fs.String("input", "", "PNG sprite sheet")
	modeRaw := fs.String("mode", "", "quad, six, single, or dual")
	output := fs.String("output", "", "destination .obj path")
	depthFlag := fs.Float64("depth", 0, "Z-axis depth scale")
	shapeFlag := fs.String("shape", "", "rounded or flat")
	flatDepth := fs.Float64("flat-depth", 5, "flat extrusion depth")
	steepness := fs.Float64("steepness", 0.55, "rounded steepness curve")
	thickness := fs.Float64("thickness", 2, "rounded base thickness")
	voxelScale := fs.Float64("voxel-scale", 1, "voxel size factor")
	repeated := fs.Bool("repeated", false, "repeat the front sprite")
	biased := fs.Bool("biased", false, "enable biased depth scaling")
	biasTop := fs.Float64("bias-top", 1, "top depth multiplier")
	biasMiddle := fs.Float64("bias-middle", 1, "middle depth multiplier")
	biasBottom := fs.Float64("bias-bottom", 1, "bottom depth multiplier")
	debugLogs := fs.Bool("debug", false, "print generator debug logs")

	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			fmt.Fprint(os.Stdout, usageText)
			return nil
		}
		return &usageError{msg: err.Error()}
	}
	if fs.NArg() > 0 {
		return &usageError{msg: fmt.Sprintf("unexpected argument %q", fs.Arg(0))}
	}
	if *input == "" {
		return &usageError{msg: "input is required (-input path.png)"}
	}
	if *modeRaw == "" {
		return &usageError{msg: "mode is required (-mode quad or -mode six)"}
	}

	spec, err := parseMode(*modeRaw)
	if err != nil {
		return err
	}

	depthSet := false
	roundnessSet := false
	fs.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "depth":
			depthSet = true
		case "shape", "steepness", "thickness", "flat-depth", "biased", "bias-top", "bias-middle", "bias-bottom":
			roundnessSet = true
		}
	})

	depth := 1.0
	if spec.rounded {
		depth = 0.8
	}
	if depthSet {
		depth = *depthFlag
	}
	if err := positiveFinite("depth", depth); err != nil {
		return err
	}

	shape := strings.ToLower(strings.TrimSpace(*shapeFlag))
	if shape == "" {
		shape = "rounded"
	}
	if shape != "rounded" && shape != "flat" {
		return &usageError{msg: "shape must be rounded or flat"}
	}
	if err := positiveFinite("flat-depth", *flatDepth); err != nil {
		return err
	}
	if err := positiveFinite("steepness", *steepness); err != nil {
		return err
	}
	if err := positiveFinite("thickness", *thickness); err != nil {
		return err
	}
	if err := positiveFinite("voxel-scale", *voxelScale); err != nil {
		return err
	}
	if *voxelScale < 1 {
		return &usageError{msg: fmt.Sprintf("voxel-scale must be >= 1, got %v", *voxelScale)}
	}
	if err := nonNegativeFinite("bias-top", *biasTop); err != nil {
		return err
	}
	if err := nonNegativeFinite("bias-middle", *biasMiddle); err != nil {
		return err
	}
	if err := nonNegativeFinite("bias-bottom", *biasBottom); err != nil {
		return err
	}

	if spec.frames >= 4 && roundnessSet {
		fmt.Fprintf(os.Stderr, "note: %s mode extrudes flat at half a frame. -shape, -steepness, -thickness, -flat-depth, and bias flags are left unused. -depth still scales Z.\n", spec.flag)
	}

	if *debugLogs {
		logger.DebugMode = true
	}

	data, err := os.ReadFile(*input)
	if err != nil {
		return fmt.Errorf("read input: %w", err)
	}

	img, format, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("decode PNG %s: %w", *input, err)
	}
	if format != "png" {
		return fmt.Errorf("%s decoded as %s; pass a PNG sprite sheet", *input, format)
	}
	if err := validateSheet(img.Bounds(), spec); err != nil {
		return fmt.Errorf("%s: %w", *input, err)
	}

	objPath, err := objOutputPath(*input, *output)
	if err != nil {
		return err
	}

	settings := backend.Settings{
		Layout:               spec.layout,
		Repeated:             *repeated,
		Shape:                shape,
		BiasedScalingEnabled: *biased,
		BiasedScaleTop:       *biasTop,
		BiasedScaleMiddle:    *biasMiddle,
		BiasedScaleBottom:    *biasBottom,
		DepthScale:           depth,
		FlatDepth:            *flatDepth,
		VoxelScale:           *voxelScale,
		CapsulePower:         *steepness,
		BaseThickness:        *thickness,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	encoded := base64.StdEncoding.EncodeToString(data)
	vmap, _, err := backend.ConvertTo3D(ctx, encoded, settings)
	if err != nil {
		return fmt.Errorf("generate model: %w", err)
	}
	if vmap == nil {
		return fmt.Errorf("generate model: empty voxel map")
	}

	// cullFaces matches the mesh the desktop app exports.
	objData, mtlData, err := backend.GenerateMesh(ctx, vmap, settings, true)
	if err != nil {
		return fmt.Errorf("build mesh: %w", err)
	}

	faces := countFaces(objData)
	if faces == 0 {
		return fmt.Errorf("no voxels were generated from %s in %s mode (frame order: %s). The visible frames need an overlapping silhouette", *input, spec.flag, spec.order)
	}

	mtlPath, err := writeModel(objPath, objData, mtlData)
	if err != nil {
		return err
	}

	fmt.Printf("obj: %s\nmtl: %s\nmode: %s\nframes: %s\ndepth: %g\nfaces: %d\n", objPath, mtlPath, spec.flag, spec.order, depth, faces)
	return nil
}

func positiveFinite(name string, v float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
		return &usageError{msg: fmt.Sprintf("%s must be a finite number > 0, got %v", name, v)}
	}
	return nil
}

func nonNegativeFinite(name string, v float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
		return &usageError{msg: fmt.Sprintf("%s must be a finite number >= 0, got %v", name, v)}
	}
	return nil
}

// validateSheet checks the PNG is a horizontal strip of the mode's frame count.
// Dimensions follow the same origin-based bounds the generator slices.
func validateSheet(bounds image.Rectangle, spec modeSpec) error {
	if bounds.Min.X != 0 || bounds.Min.Y != 0 {
		return fmt.Errorf("PNG bounds start at (%d,%d); expected the origin", bounds.Min.X, bounds.Min.Y)
	}
	width, height := bounds.Dx(), bounds.Dy()
	if width <= 0 || height <= 0 {
		return fmt.Errorf("image has no pixels (%dx%d)", width, height)
	}
	if spec.frames <= 1 {
		return nil
	}
	if width > backend.MAX_IMG_WIDTH || height > backend.MAX_IMG_HEIGHT {
		return fmt.Errorf("%s mode needs a sheet of at most %dx%d pixels so frames stay aligned (got %dx%d). Resize it and keep the width divisible by %d", spec.flag, backend.MAX_IMG_WIDTH, backend.MAX_IMG_HEIGHT, width, height, spec.frames)
	}
	if width%spec.frames != 0 {
		return fmt.Errorf("%s mode expects a horizontal %d-frame sheet (%s) whose width is divisible by %d; got %dx%d", spec.flag, spec.frames, spec.order, spec.frames, width, height)
	}
	if width <= height {
		return fmt.Errorf("%s mode expects a horizontal %d-frame sheet (%s) that is wider than it is tall; got %dx%d", spec.flag, spec.frames, spec.order, width, height)
	}
	return nil
}

func objOutputPath(inputPath, output string) (string, error) {
	out := strings.TrimSpace(output)
	if out == "" {
		stem := strings.TrimSuffix(filepath.Base(inputPath), filepath.Ext(inputPath))
		if stem == "" || stem == "." || stem == string(filepath.Separator) {
			stem = "model"
		}
		out = stem + ".obj"
	}
	if strings.HasSuffix(out, string(os.PathSeparator)) || strings.HasSuffix(out, "/") {
		return "", fmt.Errorf("output must be a .obj file path, got %q", output)
	}
	if !strings.HasSuffix(strings.ToLower(out), ".obj") {
		out += ".obj"
	}
	abs, err := filepath.Abs(out)
	if err != nil {
		return "", fmt.Errorf("resolve output path: %w", err)
	}
	return abs, nil
}

func countFaces(objData string) int {
	n := 0
	for _, line := range strings.Split(objData, "\n") {
		if strings.HasPrefix(line, "f ") {
			n++
		}
	}
	return n
}

// writeModel stores the generator's OBJ and MTL. The OBJ's mtllib line is
// rewritten from the placeholder name, matching the desktop exporter.
func writeModel(objPath, objData, mtlData string) (string, error) {
	mtlPath := strings.TrimSuffix(objPath, filepath.Ext(objPath)) + ".mtl"
	mtlName := filepath.Base(mtlPath)
	objData = strings.Replace(objData, "mtllib placeholder.mtl", "mtllib "+mtlName, 1)

	dir := filepath.Dir(objPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return "", fmt.Errorf("create output directory: %w", err)
		}
	}
	if err := os.WriteFile(objPath, []byte(objData), 0o644); err != nil {
		return "", fmt.Errorf("write %s: %w", objPath, err)
	}
	if err := os.WriteFile(mtlPath, []byte(mtlData), 0o644); err != nil {
		return "", fmt.Errorf("write %s: %w", mtlPath, err)
	}
	return mtlPath, nil
}
