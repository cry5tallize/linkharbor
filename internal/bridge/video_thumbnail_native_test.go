package bridge

import (
	"image"
	"image/color"
	"testing"
)

func TestNativeDisplayTransformRotation(t *testing.T) {
	source := image.NewRGBA(image.Rect(0, 0, 2, 1))
	source.SetRGBA(0, 0, color.RGBA{R: 255, A: 255})
	source.SetRGBA(1, 0, color.RGBA{B: 255, A: 255})

	rotated := nativeApplyDisplayTransform(source, nativeDisplayTransform{pixelAspectWidth: 1, pixelAspectHeight: 1, rotation: 90})
	if rotated.Bounds().Dx() != 1 || rotated.Bounds().Dy() != 2 {
		t.Fatalf("rotated bounds = %v", rotated.Bounds())
	}
	if got := rotated.RGBAAt(0, 0); got.R != 255 || got.B != 0 {
		t.Fatalf("top pixel = %#v", got)
	}
	if got := rotated.RGBAAt(0, 1); got.B != 255 || got.R != 0 {
		t.Fatalf("bottom pixel = %#v", got)
	}
}

func TestNativeDisplayTransformPixelAspect(t *testing.T) {
	source := image.NewRGBA(image.Rect(0, 0, 2, 1))
	stretched := nativeApplyDisplayTransform(source, nativeDisplayTransform{pixelAspectWidth: 2, pixelAspectHeight: 1})
	if stretched.Bounds().Dx() != 4 || stretched.Bounds().Dy() != 1 {
		t.Fatalf("stretched bounds = %v", stretched.Bounds())
	}
}

func TestNativeRotation(t *testing.T) {
	unit := int32(0x10000)
	cases := []struct {
		name   string
		matrix [9]int32
		want   int
	}{
		{name: "identity", matrix: [9]int32{unit, 0, 0, 0, unit, 0, 0, 0, 0x40000000}, want: 0},
		{name: "clockwise", matrix: [9]int32{0, unit, 0, -unit, 0, 0, 0, 0, 0x40000000}, want: 90},
		{name: "half", matrix: [9]int32{-unit, 0, 0, 0, -unit, 0, 0, 0, 0x40000000}, want: 180},
		{name: "counterclockwise", matrix: [9]int32{0, -unit, 0, unit, 0, 0, 0, 0, 0x40000000}, want: 270},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			if got := nativeRotation(test.matrix); got != test.want {
				t.Fatalf("rotation = %d, want %d", got, test.want)
			}
		})
	}
}
