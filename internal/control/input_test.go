package control

import (
	"errors"
	"testing"

	"cloudphone/internal/scrcpy"
)

type fixedSize struct{ w, h uint16 }

func (s fixedSize) Get() (uint16, uint16, bool) { return s.w, s.h, s.w != 0 }

func TestDecodeMapsNormalizedCoordinatesToVideoPixels(t *testing.T) {
	ev, err := Decode([]byte(`{"t":"touch","a":"down","id":2,"x":0.5,"y":0.25}`), fixedSize{1080, 1920})
	if err != nil {
		t.Fatal(err)
	}
	want := scrcpy.TouchEvent{Action: scrcpy.TouchDown, PointerID: 2, X: 540, Y: 480, Width: 1080, Height: 1920, Pressure: 1}
	if ev != want {
		t.Fatalf("got %+v", ev)
	}
}

func TestDecodeKeepsEdgesInsideTheScreen(t *testing.T) {
	ev, err := Decode([]byte(`{"t":"touch","a":"move","id":0,"x":1.4,"y":-0.2}`), fixedSize{1080, 1920})
	if err != nil {
		t.Fatal(err)
	}
	touch := ev.(scrcpy.TouchEvent)
	if touch.X != 1079 || touch.Y != 0 {
		t.Fatalf("got %d,%d", touch.X, touch.Y)
	}
}

func TestDecodeReleasesPressureOnUpAndCancel(t *testing.T) {
	for _, action := range []string{"up", "cancel"} {
		ev, err := Decode([]byte(`{"t":"touch","a":"`+action+`","id":1,"x":0.1,"y":0.1}`), fixedSize{1080, 1920})
		if err != nil {
			t.Fatal(err)
		}
		if p := ev.(scrcpy.TouchEvent).Pressure; p != 0 {
			t.Errorf("%s: pressure %v", action, p)
		}
	}
}

func TestDecodeRejectsUnknownActionsAndPointers(t *testing.T) {
	for _, msg := range []string{
		`{"t":"touch","a":"hover","id":0,"x":0,"y":0}`,
		`{"t":"touch","a":"down","id":10,"x":0,"y":0}`,
		`{"t":"touch","a":"down","id":-1,"x":0,"y":0}`,
		`{"t":"key","a":"down"}`,
		`{"t":"screen","w":"wide","h":852}`,
		`not json`,
	} {
		if _, err := Decode([]byte(msg), fixedSize{1080, 1920}); !errors.Is(err, ErrInvalidMessage) {
			t.Errorf("%s: got %v", msg, err)
		}
	}
}

func TestDecodeFailsBeforeVideoSizeIsKnown(t *testing.T) {
	_, err := Decode([]byte(`{"t":"touch","a":"down","id":0,"x":0.5,"y":0.5}`), fixedSize{})
	if !errors.Is(err, ErrNoVideo) {
		t.Fatalf("got %v", err)
	}
}

func TestDecodeReadsTheClientScreenSize(t *testing.T) {
	msg, err := Decode([]byte(`{"t":"screen","w":393,"h":852}`), fixedSize{})
	if err != nil {
		t.Fatal(err)
	}
	if msg != (Screen{Width: 393, Height: 852}) {
		t.Fatalf("got %+v", msg)
	}
}

func TestDecodeKeepsTheClientLayoutReport(t *testing.T) {
	msg, err := Decode([]byte(`{"t":"screen","w":393,"h":793,"layout":{"inner":[393,793]}}`), fixedSize{})
	if err != nil {
		t.Fatal(err)
	}
	if got := msg.(Screen).Layout; got != `{"inner":[393,793]}` {
		t.Fatalf("got %q", got)
	}
}

func TestDecodeKeepsTouchDiagnostics(t *testing.T) {
	msg, err := Decode([]byte(`{"t":"diag","clientY":500}`), fixedSize{})
	if err != nil {
		t.Fatal(err)
	}
	if msg != (Diag(`{"t":"diag","clientY":500}`)) {
		t.Fatalf("got %#v", msg)
	}
}
