package display

import (
	"context"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"sync"

	"cloudphone/internal/adb"
)

const maxAspectRatio = 2.5

var ErrBadScreen = errors.New("display: unsupported screen size")

type Size struct{ Width, Height int }

func (s Size) String() string { return strconv.Itoa(s.Width) + "x" + strconv.Itoa(s.Height) }

func Fit(physical Size, screenWidth, screenHeight int) (Size, error) {
	short, long := min(screenWidth, screenHeight), max(screenWidth, screenHeight)
	if short <= 0 {
		return Size{}, fmt.Errorf("%w: %dx%d", ErrBadScreen, screenWidth, screenHeight)
	}
	ratio := float64(long) / float64(short)
	if ratio > maxAspectRatio {
		return Size{}, fmt.Errorf("%w: %dx%d", ErrBadScreen, screenWidth, screenHeight)
	}
	base := min(physical.Width, physical.Height)
	extent := max(base, int(math.Round(float64(base)*ratio/8))*8)
	if physical.Width > physical.Height {
		return Size{extent, base}, nil
	}
	return Size{base, extent}, nil
}

var (
	physicalLine = regexp.MustCompile(`Physical size: (\d+)x(\d+)`)
	overrideLine = regexp.MustCompile(`Override size: (\d+)x(\d+)`)
)

func parseSizes(out []byte) (physical, current Size, err error) {
	m := physicalLine.FindSubmatch(out)
	if m == nil {
		return Size{}, Size{}, fmt.Errorf("wm size: unexpected output %q", out)
	}
	physical = toSize(m)
	current = physical
	if m := overrideLine.FindSubmatch(out); m != nil {
		current = toSize(m)
	}
	return physical, current, nil
}

func toSize(m [][]byte) Size {
	w, _ := strconv.Atoi(string(m[1]))
	h, _ := strconv.Atoi(string(m[2]))
	return Size{w, h}
}

type Display struct {
	ADB adb.Client

	mu      sync.Mutex
	changed bool
}

func (d *Display) FitTo(ctx context.Context, screenWidth, screenHeight int) (Size, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	out, err := d.ADB.Shell(ctx, "wm", "size")
	if err != nil {
		return Size{}, err
	}
	physical, current, err := parseSizes(out)
	if err != nil {
		return Size{}, err
	}
	target, err := Fit(physical, screenWidth, screenHeight)
	if err != nil || target == current {
		return target, err
	}
	arg := target.String()
	if target == physical {
		arg = "reset"
	}
	if _, err := d.ADB.Shell(ctx, "wm", "size", arg); err != nil {
		return Size{}, err
	}
	d.changed = true
	return target, nil
}

func (d *Display) Restore(ctx context.Context) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if !d.changed {
		return nil
	}
	if _, err := d.ADB.Shell(ctx, "wm", "size", "reset"); err != nil {
		return err
	}
	d.changed = false
	return nil
}
