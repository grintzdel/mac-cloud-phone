package control

import (
	"encoding/json"
	"errors"
	"fmt"

	"cloudphone/internal/scrcpy"
)

const maxPointers = 10

var (
	ErrInvalidMessage = errors.New("control: invalid message")
	ErrNoVideo        = errors.New("control: video size not known yet")
)

type SizeSource interface {
	Get() (width, height uint16, ok bool)
}

type Screen struct {
	Width, Height int
	Layout        string
}

type Diag string

type message struct {
	Type    string          `json:"t"`
	Action  string          `json:"a"`
	Pointer int64           `json:"id"`
	X       float64         `json:"x"`
	Y       float64         `json:"y"`
	Width   int             `json:"w"`
	Height  int             `json:"h"`
	Layout  json.RawMessage `json:"layout"`
}

var actions = map[string]scrcpy.TouchAction{
	"down":   scrcpy.TouchDown,
	"up":     scrcpy.TouchUp,
	"move":   scrcpy.TouchMove,
	"cancel": scrcpy.TouchCancel,
}

func Decode(data []byte, size SizeSource) (any, error) {
	var m message
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidMessage, err)
	}
	if m.Type == "diag" {
		return Diag(data), nil
	}
	if m.Type == "screen" {
		return Screen{Width: m.Width, Height: m.Height, Layout: string(m.Layout)}, nil
	}
	return decodeTouch(data, m, size)
}

func decodeTouch(data []byte, m message, size SizeSource) (scrcpy.TouchEvent, error) {
	action, ok := actions[m.Action]
	if m.Type != "touch" || !ok || m.Pointer < 0 || m.Pointer >= maxPointers {
		return scrcpy.TouchEvent{}, fmt.Errorf("%w: %s", ErrInvalidMessage, data)
	}
	w, h, ok := size.Get()
	if !ok {
		return scrcpy.TouchEvent{}, ErrNoVideo
	}

	pressure := float32(1)
	if action == scrcpy.TouchUp || action == scrcpy.TouchCancel {
		pressure = 0
	}
	return scrcpy.TouchEvent{
		Action:    action,
		PointerID: m.Pointer,
		X:         toPixel(m.X, w),
		Y:         toPixel(m.Y, h),
		Width:     w,
		Height:    h,
		Pressure:  pressure,
	}, nil
}

func toPixel(normalized float64, extent uint16) int32 {
	p := int32(normalized * float64(extent))
	return max(0, min(p, int32(extent)-1))
}
