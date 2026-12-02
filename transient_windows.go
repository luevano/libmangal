package libmangal

import "golang.org/x/sys/windows"

// winsock answers with its own codes, which don't match syscall's ECONN* on windows
// (no counterpart of EPIPE on a socket)
func init() {
	connErrors = append(connErrors, windows.WSAECONNREFUSED, windows.WSAECONNRESET, windows.WSAECONNABORTED)
}
