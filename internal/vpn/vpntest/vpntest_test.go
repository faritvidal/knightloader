package vpntest

import (
	"fmt"
	"net/netip"
	"sync"
	"testing"
	"time"

	"golang.zx2c4.com/wireguard/conn"
	"golang.zx2c4.com/wireguard/device"
	"golang.zx2c4.com/wireguard/tun/netstack"

	"github.com/junkerderprovinz/knightloader/internal/vpn"
)

// A packet to a closed port makes the server's stack answer with an ICMP
// error from the device's receive goroutine, which must not outlive Close.
func TestClosingWhileTheServerAnswersAPacketIsSafe(t *testing.T) {
	for range 20 {
		s := Start(t)
		tdev, tnet, err := netstack.CreateNetTUN([]netip.Addr{ClientAddr}, nil, vpn.DefaultMTU)
		if err != nil {
			t.Fatal(err)
		}
		dev := device.NewDevice(tdev, conn.NewDefaultBind(), device.NewLogger(device.LogLevelSilent, ""))
		pub := s.Key.PublicKey()
		uapi := fmt.Sprintf("private_key=%x\npublic_key=%x\nendpoint=127.0.0.1:%d\nallowed_ip=0.0.0.0/0\n", s.ClientKey[:], pub[:], s.Port)
		if err := dev.IpcSet(uapi); err != nil {
			t.Fatal(err)
		}
		if err := dev.Up(); err != nil {
			t.Fatal(err)
		}
		c, err := tnet.DialUDPAddrPort(netip.AddrPort{}, netip.AddrPortFrom(ServerAddr, 9))
		if err != nil {
			t.Fatal(err)
		}
		var wg sync.WaitGroup
		stop := make(chan struct{})
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-stop:
					return
				default:
					c.Write([]byte("x"))
				}
			}
		}()
		time.Sleep(20 * time.Millisecond)
		s.Close()
		close(stop)
		wg.Wait()
		c.Close()
		dev.Close()
	}
}
