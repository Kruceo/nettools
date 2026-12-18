package netx

import (
	"context"
	"encoding/binary"
	"fmt"
	"net/netip"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	ipHelper   = windows.NewLazySystemDLL("iphlpapi.dll")
	icmpCreate = ipHelper.NewProc("IcmpCreateFile")
	icmpClose  = ipHelper.NewProc("IcmpCloseHandle")
	icmpEcho   = ipHelper.NewProc("IcmpSendEcho")
)

// ICMPOnce uses Windows IP Helper for IPv4 discovery without a raw socket.
func ICMPOnce(ctx context.Context, host string, timeout time.Duration) (bool, float64, error) {
	if err := ctx.Err(); err != nil {
		return false, 0, err
	}
	ip, err := netip.ParseAddr(host)
	if err != nil || !ip.Is4() {
		return false, 0, fmt.Errorf("invalid IPv4 address: %s", host)
	}
	if timeout <= 0 {
		timeout = DefaultPingTimeout
	}
	handle, _, callErr := icmpCreate.Call()
	if handle == 0 || handle == ^uintptr(0) {
		return false, 0, classifyICMPError(callErr)
	}
	defer icmpClose.Call(handle)

	dst := ip.As4()
	payload := [8]byte{1}
	var reply [64]uint32 // aligned ICMP_ECHO_REPLY buffer, plus payload and error data
	n, _, _ := icmpEcho.Call(handle, uintptr(binary.LittleEndian.Uint32(dst[:])),
		uintptr(unsafe.Pointer(&payload[0])), uintptr(len(payload)), 0,
		uintptr(unsafe.Pointer(&reply[0])), unsafe.Sizeof(reply),
		uintptr(min(max(timeout/time.Millisecond, 1), 1<<32-1)))
	if err := ctx.Err(); err != nil {
		return false, 0, err
	}
	// Address, Status and RoundTripTime are the first three DWORDs.
	if n == 0 || reply[1] != 0 || reply[0] != binary.LittleEndian.Uint32(dst[:]) {
		return false, 0, nil
	}
	return true, float64(reply[2]), nil
}
