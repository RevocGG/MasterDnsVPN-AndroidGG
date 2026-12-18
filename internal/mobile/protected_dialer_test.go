package mobile

import (
	"net"
	"testing"

	"masterdnsvpn-go/internal/client"
)

func TestProtectedDialUDPInvokesCallbackAndRejectsSocket(t *testing.T) {
	server, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()

	calls := 0
	SetProtectCallback(func(fd int32) bool {
		calls++
		if fd <= 0 {
			t.Errorf("protect callback received invalid fd %d", fd)
		}
		return false
	})
	defer SetProtectCallback(nil)

	conn, err := protectedDialUDP("udp", nil, server.LocalAddr().(*net.UDPAddr))
	if err == nil {
		if conn != nil {
			_ = conn.Close()
		}
		t.Fatal("protectedDialUDP succeeded after protect callback rejected the fd")
	}
	if calls != 1 {
		t.Fatalf("protect callback called %d times, want 1", calls)
	}
}

func TestProtectedListenUDPInvokesCallbackAndRejectsBeforeBind(t *testing.T) {
	probe, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	port := probe.LocalAddr().(*net.UDPAddr).Port
	_ = probe.Close()

	calls := 0
	SetProtectCallback(func(fd int32) bool {
		calls++
		if fd <= 0 {
			t.Errorf("protect callback received invalid fd %d", fd)
		}
		return false
	})
	defer SetProtectCallback(nil)

	conn, err := protectedListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: port})
	if err == nil {
		if conn != nil {
			_ = conn.Close()
		}
		t.Fatal("protectedListenUDP succeeded after protect callback rejected the fd")
	}
	if calls != 1 {
		t.Fatalf("protect callback called %d times, want 1", calls)
	}

	// The failed protected attempt must not leave the requested address bound.
	listener, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: port})
	if err != nil {
		t.Fatalf("rejected socket remained bound: %v", err)
	}
	_ = listener.Close()
}

func TestCoreResolverUDPFactoryUsesVpnProtectBeforeConnect(t *testing.T) {
	server,err:=net.ListenUDP("udp",&net.UDPAddr{IP:net.IPv4(127,0,0,1)})
	if err!=nil{t.Fatal(err)}
	defer server.Close()
	called:=0
	SetProtectCallback(func(fd int32)bool{called++;if fd<=0{t.Errorf("invalid socket fd %d",fd)};return true})
	defer SetProtectCallback(nil)
	conn,err:=client.DialUDPFunc("udp",nil,server.LocalAddr().(*net.UDPAddr))
	if err!=nil{t.Fatalf("resolver socket factory failed: %v",err)}
	_ = conn.Close()
	if called!=1{t.Fatalf("VPN protect callback invoked %d times, want exactly once before connect",called)}
}

func TestCoreTunnelWorkerUDPFactoryUsesVpnProtectBeforeBind(t *testing.T) {
	calls:=0
	SetProtectCallback(func(fd int32)bool{calls++;if fd<=0{t.Errorf("invalid socket fd %d",fd)};return true})
	defer SetProtectCallback(nil)
	conn,err:=client.ListenUDPFunc("udp",&net.UDPAddr{IP:net.IPv4zero,Port:0})
	if err!=nil{t.Fatalf("protected worker socket failed: %v",err)}
	_ = conn.Close()
	if calls!=1{t.Fatalf("VPN protect callback invoked %d times, want exactly once before bind",calls)}
}