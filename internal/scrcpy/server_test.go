package scrcpy

import (
	"log/slog"
	"slices"
	"testing"
)

func TestServerCommandPinsVersionAndScid(t *testing.T) {
	opts := Options{MaxSize: 1280, VideoBitRate: 8_000_000, MaxFPS: 60}
	got := opts.serverCommand(0x1a2b3c4d)

	wantPrefix := []string{
		"CLASSPATH=/data/local/tmp/scrcpy-server.jar", "app_process", "/", "com.genymobile.scrcpy.Server",
		ServerVersion, "scid=1a2b3c4d",
	}
	if !slices.Equal(got[:len(wantPrefix)], wantPrefix) {
		t.Fatalf("got %v", got)
	}
	for _, arg := range []string{
		"tunnel_forward=true", "video=true", "audio=false", "control=false", "video_codec=h264",
		"max_size=1280", "video_bit_rate=8000000", "max_fps=60", "cleanup=true",
	} {
		if !slices.Contains(got, arg) {
			t.Errorf("missing %q in %v", arg, got)
		}
	}
}

func TestServerCommandEnablesControlWhenAsked(t *testing.T) {
	got := Options{Control: true}.serverCommand(1)
	if !slices.Contains(got, "control=true") {
		t.Fatalf("got %v", got)
	}
	for _, arg := range got {
		if arg == "max_size=0" || arg == "max_fps=0" || arg == "video_bit_rate=0" {
			t.Fatalf("zero-valued option should be omitted: %v", got)
		}
	}
}

func TestSocketNameFormatsScidAsEightHexDigits(t *testing.T) {
	if got := socketName(0xab); got != "localabstract:scrcpy_000000ab" {
		t.Fatalf("got %q", got)
	}
}

func TestServerOutputLevelFollowsTheScrcpyLevel(t *testing.T) {
	for _, c := range []struct {
		line string
		want slog.Level
	}{
		{"[server] ERROR: Capture/encoding error: java.lang.IllegalStateException", slog.LevelWarn},
		{"[server] WARN: Display doesn't have FLAG_SUPPORTS_PROTECTED_BUFFERS", slog.LevelWarn},
		{"[server] INFO: Video capture reset", slog.LevelInfo},
		{"[server] DEBUG: Using video encoder: 'c2.android.avc.encoder'", slog.LevelDebug},
		{"[server] VERBOSE: whatever", slog.LevelDebug},
	} {
		if got := serverOutputLevel(c.line, slog.LevelDebug); got != c.want {
			t.Errorf("%q: got %v", c.line, got)
		}
	}
}

func TestServerOutputKeepsTheLevelOfTheLineAStackTraceBelongsTo(t *testing.T) {
	if got := serverOutputLevel("\tat android.media.MediaCodec.native_configure(Native Method)", slog.LevelWarn); got != slog.LevelWarn {
		t.Fatalf("got %v", got)
	}
}
