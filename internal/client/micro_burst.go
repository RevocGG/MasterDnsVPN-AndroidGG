package client

import (
	"context"
	"encoding/binary"
	"math"
	"time"

	"masterdnsvpn-go/internal/dnsparser"
	"masterdnsvpn-go/internal/enums"
)

// BurstProbeResult is the measured result of a pipelined resolver qualification.
type BurstProbeResult struct {
	SentCount, ReceivedCount int
	LossRatio                float64
	TotalBytesRx             int
	ElapsedDuration          time.Duration
	ThroughputKBps           float64
	AverageRTT               time.Duration
	MinRTT, MaxRTT           time.Duration
	Qualified                bool
	RejectReason             string
}

// sendPipelinedMicroBurst sends a short train over one protected resolver
// socket, then collects correlated MTU responses until completion or timeout.
func (c *Client) sendPipelinedMicroBurst(ctx context.Context, conn Connection, transport *udpQueryTransport, count, downloadMTU, uploadMTU int, timeout time.Duration) BurstProbeResult {
	result := BurstProbeResult{}
	if ctx == nil {
		ctx = context.Background()
	}
	if transport == nil || transport.conn == nil || ctx.Err() != nil {
		result.RejectReason = "transport unavailable"
		return result
	}
	if count < 2 {
		count = 2
	}
	if timeout <= 0 {
		timeout = 3 * time.Second
	}
	downSize := effectiveDownloadMTUProbeSize(downloadMTU)
	if downSize < minDownloadMTUFloor {
		result.RejectReason = "download MTU below probe floor"
		return result
	}
	requestLen := max(1+mtuProbeCodeLength+2, uploadMTU)
	items := make(map[uint32]time.Time, count)
	queries := make([][]byte, 0, count)
	codes := make([]uint32, 0, count)
	useBase64 := false
	for i := 0; i < count; i++ {
		payload, code, base64Reply, err := c.buildMTUProbePayload(requestLen)
		if err != nil {
			result.RejectReason = "could not build probe payload"
			return result
		}
		binary.BigEndian.PutUint16(payload[1+mtuProbeCodeLength:1+mtuProbeCodeLength+2], uint16(downSize))
		query, err := c.buildMTUProbeQuery(conn.Domain, enums.PACKET_MTU_DOWN_REQ, payload)
		if err != nil {
			result.RejectReason = "could not build DNS probe"
			return result
		}
		items[code] = time.Time{}
		queries = append(queries, query)
		codes = append(codes, code)
		useBase64 = base64Reply
	}
	started := time.Now()
	if err := transport.conn.SetDeadline(started.Add(timeout)); err != nil {
		result.RejectReason = "could not set probe deadline"
		return result
	}
	stop := context.AfterFunc(ctx, func() { _ = transport.conn.SetDeadline(time.Now()) })
	defer func() { stop(); _ = transport.conn.SetDeadline(time.Time{}) }()

	for i, query := range queries {
		if ctx.Err() != nil {
			break
		}
		if _, err := transport.conn.Write(query); err != nil {
			break
		}
		items[codes[i]] = time.Now()
		result.SentCount++
		if i+1 < len(queries) {
			select {
			case <-ctx.Done():
				break
			case <-time.After(2 * time.Millisecond):
			}
		}
	}
	buf := make([]byte, 65535)
	var rttSum time.Duration
	result.MinRTT = time.Duration(math.MaxInt64)
	for result.ReceivedCount < result.SentCount {
		if ctx.Err() != nil {
			break
		}
		n, err := transport.conn.Read(buf)
		if err != nil {
			break
		}
		packet, err := dnsparser.ExtractVPNResponse(buf[:n], useBase64)
		if err != nil || packet.PacketType != enums.PACKET_MTU_DOWN_RES || len(packet.Payload) < mtuProbeCodeLength+2 {
			continue
		}
		if int(binary.BigEndian.Uint16(packet.Payload[mtuProbeCodeLength:mtuProbeCodeLength+2])) != downSize {
			continue
		}
		code := binary.BigEndian.Uint32(packet.Payload[:mtuProbeCodeLength])
		sentAt, ok := items[code]
		if !ok || sentAt.IsZero() {
			continue
		}
		delete(items, code)
		rtt := time.Since(sentAt)
		result.ReceivedCount++
		result.TotalBytesRx += len(packet.Payload)
		rttSum += rtt
		if rtt < result.MinRTT {
			result.MinRTT = rtt
		}
		if rtt > result.MaxRTT {
			result.MaxRTT = rtt
		}
	}
	result.ElapsedDuration = time.Since(started)
	if result.ReceivedCount > 0 {
		result.AverageRTT = rttSum / time.Duration(result.ReceivedCount)
	}
	if result.MinRTT == time.Duration(math.MaxInt64) {
		result.MinRTT = 0
	}
	if result.SentCount > 0 {
		result.LossRatio = float64(result.SentCount-result.ReceivedCount) / float64(result.SentCount)
	}
	if result.ElapsedDuration > 0 {
		result.ThroughputKBps = float64(result.TotalBytesRx) / 1024 / result.ElapsedDuration.Seconds()
	}
	return result
}
