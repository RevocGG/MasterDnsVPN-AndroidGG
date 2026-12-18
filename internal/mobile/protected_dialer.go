package mobile

import (
	"context"
	"fmt"
	"net"
	"syscall"

	"masterdnsvpn-go/internal/client"
)

// Install the protected factories before any Mobile.StartInstance call. The
// callback is a no-op until Android registers VpnService.protect(fd), which
// keeps non-VPN mobile use unchanged.
func init() {
	client.DialUDPFunc = protectedDialUDP
	client.ListenUDPFunc = protectedListenUDP
}

// protectedDialUDP works like net.DialUDP but calls ProtectFD on the raw
// socket fd so Android VpnService.protect() excludes it from the TUN route.
func protectedDialUDP(network string, laddr, raddr *net.UDPAddr) (*net.UDPConn, error) {
	if raddr == nil {
		return nil, fmt.Errorf("protect: remote UDP address is nil")
	}
	dialer := net.Dialer{
		LocalAddr: laddr,
		Control:   protectSocketControl,
	}
	conn, err := dialer.DialContext(context.Background(), network, raddr.String())
	if err != nil {
		return nil, err
	}
	udpConn, ok := conn.(*net.UDPConn)
	if !ok {
		_ = conn.Close()
		return nil, fmt.Errorf("protect: unexpected UDP connection type %T", conn)
	}
	return udpConn, nil
}

// protectedListenUDP works like net.ListenUDP but calls ProtectFD on the raw
// socket fd so Android VpnService.protect() excludes it from the TUN route.
func protectedListenUDP(network string, laddr *net.UDPAddr) (*net.UDPConn, error) {
	address := ":0"
	if laddr != nil {
		address = laddr.String()
	}
	listener := net.ListenConfig{Control: protectSocketControl}
	packetConn, err := listener.ListenPacket(context.Background(), network, address)
	if err != nil {
		return nil, err
	}
	udpConn, ok := packetConn.(*net.UDPConn)
	if !ok {
		_ = packetConn.Close()
		return nil, fmt.Errorf("protect: unexpected UDP listener type %T", packetConn)
	}
	return udpConn, nil
}

// protectSocketControl invokes Android's protect callback from Go's socket
// Control hook, before DialContext connects or ListenPacket binds the socket.
func protectSocketControl(network, address string, raw syscall.RawConn) error {
	var protectErr error
	err := raw.Control(func(fd uintptr) {
		if !ProtectFD(int32(fd)) {
			protectErr = fmt.Errorf("VpnService.protect(%d) returned false for %s %s", fd, network, address)
		}
	})
	if err != nil {
		return fmt.Errorf("protect: socket control for %s %s: %w", network, address, err)
	}
	return protectErr
}
