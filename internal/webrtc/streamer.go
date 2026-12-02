package webrtc

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/pion/interceptor"
	"github.com/pion/rtcp"
	"github.com/pion/webrtc/v4"
	"github.com/pion/webrtc/v4/pkg/media"

	"cloudphone/internal/scrcpy"
)

const (
	rtpMTU            = 1200
	keyFrameCooldown  = time.Second
	iceGatherTimeout  = 5 * time.Second
	opusFrameDuration = 20 * time.Millisecond
)

type Streamer struct {
	api    *webrtc.API
	video  *webrtc.TrackLocalStaticRTP
	audio  *webrtc.TrackLocalStaticSample
	logger *slog.Logger

	requestKeyFrame func()
	onControl       func([]byte)
	lastKeyRequest  time.Time
	packetsLost     uint32
	keyMu           sync.Mutex

	pcMu sync.Mutex
	pc   *webrtc.PeerConnection

	assembler  frameAssembler
	packetizer *videoPacketizer
}

func NewStreamer(requestKeyFrame func(), onControl func([]byte), logger *slog.Logger) (*Streamer, error) {
	m := &webrtc.MediaEngine{}
	if err := m.RegisterDefaultCodecs(); err != nil {
		return nil, err
	}
	registry := &interceptor.Registry{}
	if err := webrtc.RegisterDefaultInterceptors(m, registry); err != nil {
		return nil, err
	}
	se := webrtc.SettingEngine{}
	se.SetIPFilter(allowedIP)
	se.SetIncludeLoopbackCandidate(true)
	se.SetNetworkTypes([]webrtc.NetworkType{webrtc.NetworkTypeUDP4, webrtc.NetworkTypeUDP6})

	video, err := webrtc.NewTrackLocalStaticRTP(webrtc.RTPCodecCapability{
		MimeType:    webrtc.MimeTypeH264,
		ClockRate:   videoClockRate,
		SDPFmtpLine: "level-asymmetry-allowed=1;packetization-mode=1;profile-level-id=42e01f",
	}, "video", "cloudphone")
	if err != nil {
		return nil, err
	}
	audio, err := webrtc.NewTrackLocalStaticSample(webrtc.RTPCodecCapability{
		MimeType: webrtc.MimeTypeOpus, ClockRate: 48000, Channels: 2,
	}, "audio", "cloudphone")
	if err != nil {
		return nil, err
	}

	return &Streamer{
		api:             webrtc.NewAPI(webrtc.WithMediaEngine(m), webrtc.WithInterceptorRegistry(registry), webrtc.WithSettingEngine(se)),
		video:           video,
		audio:           audio,
		logger:          logger,
		requestKeyFrame: requestKeyFrame,
		onControl:       onControl,
		packetizer:      newVideoPacketizer(rtpMTU),
	}, nil
}

func (s *Streamer) Answer(ctx context.Context, offer webrtc.SessionDescription) (webrtc.SessionDescription, error) {
	pc, err := s.api.NewPeerConnection(webrtc.Configuration{})
	if err != nil {
		return webrtc.SessionDescription{}, err
	}
	fail := func(err error) (webrtc.SessionDescription, error) {
		_ = pc.Close()
		return webrtc.SessionDescription{}, err
	}

	for _, track := range []webrtc.TrackLocal{s.video, s.audio} {
		sender, err := pc.AddTrack(track)
		if err != nil {
			return fail(err)
		}
		handle := func([]rtcp.Packet) {}
		if track == s.video {
			ssrc := uint32(sender.GetParameters().Encodings[0].SSRC)
			handle = func(packets []rtcp.Packet) { s.handleVideoRTCP(ssrc, packets) }
		}
		go readRTCP(sender, handle)
	}
	pc.OnDataChannel(func(dc *webrtc.DataChannel) {
		if dc.Label() != "control" {
			_ = dc.Close()
			return
		}
		dc.OnMessage(func(msg webrtc.DataChannelMessage) { s.onControl(msg.Data) })
	})
	pc.OnConnectionStateChange(func(state webrtc.PeerConnectionState) {
		s.logger.Info("peer connection state", "state", state.String())
		if state == webrtc.PeerConnectionStateConnected {
			s.forceKeyFrame("connected")
		}
		if state == webrtc.PeerConnectionStateFailed {
			_ = pc.Close()
		}
	})

	if err := pc.SetRemoteDescription(offer); err != nil {
		return fail(fmt.Errorf("set offer: %w", err))
	}
	answer, err := pc.CreateAnswer(nil)
	if err != nil {
		return fail(err)
	}
	gathered := webrtc.GatheringCompletePromise(pc)
	if err := pc.SetLocalDescription(answer); err != nil {
		return fail(err)
	}
	select {
	case <-gathered:
	case <-time.After(iceGatherTimeout):
		return fail(errors.New("ICE gathering timed out"))
	case <-ctx.Done():
		return fail(ctx.Err())
	}

	s.pcMu.Lock()
	previous := s.pc
	s.pc = pc
	s.pcMu.Unlock()
	if previous != nil {
		s.logger.Info("replacing previous client")
		_ = previous.Close()
	}
	return *pc.LocalDescription(), nil
}

func readRTCP(sender *webrtc.RTPSender, handle func([]rtcp.Packet)) {
	for {
		packets, _, err := sender.ReadRTCP()
		if err != nil {
			return
		}
		handle(packets)
	}
}

func (s *Streamer) handleVideoRTCP(ssrc uint32, packets []rtcp.Packet) {
	for _, p := range packets {
		switch p := p.(type) {
		case *rtcp.ReceiverReport:
			for _, r := range p.Reports {
				if r.SSRC == ssrc {
					s.keyMu.Lock()
					s.packetsLost = r.TotalLost
					s.keyMu.Unlock()
				}
			}
		case *rtcp.PictureLossIndication:
			s.forceKeyFrame("PLI")
		case *rtcp.FullIntraRequest:
			s.forceKeyFrame("FIR")
		}
	}
}

func (s *Streamer) forceKeyFrame(reason string) {
	s.keyMu.Lock()
	lost := s.packetsLost
	if time.Since(s.lastKeyRequest) < keyFrameCooldown {
		s.keyMu.Unlock()
		s.logger.Debug("key frame request dropped by cooldown", "reason", reason)
		return
	}
	s.lastKeyRequest = time.Now()
	s.keyMu.Unlock()
	s.logger.Info("requesting key frame", "reason", reason, "packets_lost", lost)
	s.requestKeyFrame()
}

func (s *Streamer) WriteVideo(f *scrcpy.Frame) error {
	data, ok := s.assembler.push(f)
	if !ok {
		return nil
	}
	for _, pkt := range s.packetizer.packetize(data, f.PTS) {
		if err := s.video.WriteRTP(pkt); err != nil {
			return err
		}
	}
	return nil
}

func (s *Streamer) WriteAudio(opus []byte) error {
	return s.audio.WriteSample(media.Sample{Data: opus, Duration: opusFrameDuration})
}

func (s *Streamer) Close() error {
	s.pcMu.Lock()
	defer s.pcMu.Unlock()
	if s.pc == nil {
		return nil
	}
	return s.pc.Close()
}
