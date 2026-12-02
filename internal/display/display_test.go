package display

import (
	"errors"
	"testing"
)

func TestFitMatchesTheScreenAspectRatioKeepingTheShortSide(t *testing.T) {
	got, err := Fit(Size{1080, 1920}, 393, 852)
	if err != nil {
		t.Fatal(err)
	}
	if got != (Size{1080, 2344}) {
		t.Fatalf("got %+v", got)
	}
}

func TestFitIgnoresTheScreenOrientation(t *testing.T) {
	got, err := Fit(Size{1080, 1920}, 852, 393)
	if err != nil {
		t.Fatal(err)
	}
	if got != (Size{1080, 2344}) {
		t.Fatalf("got %+v", got)
	}
}

func TestFitKeepsALandscapeDisplayLandscape(t *testing.T) {
	got, err := Fit(Size{1920, 1080}, 393, 852)
	if err != nil {
		t.Fatal(err)
	}
	if got != (Size{2344, 1080}) {
		t.Fatalf("got %+v", got)
	}
}

func TestFitReturnsThePhysicalSizeForASixteenByNineScreen(t *testing.T) {
	got, err := Fit(Size{1080, 1920}, 375, 667)
	if err != nil {
		t.Fatal(err)
	}
	if got != (Size{1080, 1920}) {
		t.Fatalf("got %+v", got)
	}
}

func TestFitRejectsEmptyOrExtremeScreens(t *testing.T) {
	for _, s := range [][2]int{{0, 852}, {393, -1}, {100, 1000}} {
		if _, err := Fit(Size{1080, 1920}, s[0], s[1]); !errors.Is(err, ErrBadScreen) {
			t.Errorf("%v: got %v", s, err)
		}
	}
}

func TestParseSizesReadsPhysicalAndOverride(t *testing.T) {
	physical, override, err := parseSizes([]byte("Physical size: 1080x1920\nOverride size: 1080x2344\n"))
	if err != nil {
		t.Fatal(err)
	}
	if physical != (Size{1080, 1920}) || override != (Size{1080, 2344}) {
		t.Fatalf("got %+v %+v", physical, override)
	}
}

func TestParseSizesWithoutOverrideReportsThePhysicalSize(t *testing.T) {
	physical, override, err := parseSizes([]byte("Physical size: 1080x1920\n"))
	if err != nil {
		t.Fatal(err)
	}
	if physical != (Size{1080, 1920}) || override != physical {
		t.Fatalf("got %+v %+v", physical, override)
	}
}

func TestParseSizesRejectsGarbage(t *testing.T) {
	if _, _, err := parseSizes([]byte("error: no devices\n")); err == nil {
		t.Fatal("expected an error")
	}
}
