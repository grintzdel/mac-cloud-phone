package webrtc

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"

	"github.com/pion/rtcp"
)

const videoSSRC = 1234

func newTestStreamer(logs *bytes.Buffer, requests *int) *Streamer {
	return &Streamer{
		logger:          slog.New(slog.NewTextHandler(logs, nil)),
		requestKeyFrame: func() { *requests++ },
	}
}

func TestVideoRTCPRequestsAKeyFrameOnPictureLossAndLogsWhy(t *testing.T) {
	var logs bytes.Buffer
	var requests int
	s := newTestStreamer(&logs, &requests)

	s.handleVideoRTCP(videoSSRC, []rtcp.Packet{
		&rtcp.ReceiverReport{Reports: []rtcp.ReceptionReport{
			{SSRC: videoSSRC, TotalLost: 42},
			{SSRC: videoSSRC + 1, TotalLost: 7},
		}},
		&rtcp.PictureLossIndication{},
	})

	if requests != 1 {
		t.Fatalf("got %d key frame requests", requests)
	}
	if line := logs.String(); !strings.Contains(line, "reason=PLI") || !strings.Contains(line, "packets_lost=42") {
		t.Fatalf("log: %s", line)
	}
}

func TestVideoRTCPReportsFullIntraRequestsAsSuch(t *testing.T) {
	var logs bytes.Buffer
	var requests int
	s := newTestStreamer(&logs, &requests)

	s.handleVideoRTCP(videoSSRC, []rtcp.Packet{&rtcp.FullIntraRequest{}})

	if requests != 1 || !strings.Contains(logs.String(), "reason=FIR") {
		t.Fatalf("requests %d, log: %s", requests, logs.String())
	}
}

func TestKeyFrameRequestsWithinTheCooldownAreDropped(t *testing.T) {
	var logs bytes.Buffer
	var requests int
	s := newTestStreamer(&logs, &requests)

	s.forceKeyFrame("connected")
	s.handleVideoRTCP(videoSSRC, []rtcp.Packet{&rtcp.PictureLossIndication{}})

	if requests != 1 {
		t.Fatalf("got %d key frame requests", requests)
	}
}
