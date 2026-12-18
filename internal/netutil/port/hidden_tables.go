//go:build linux || windows

package port

// The socket tables on Linux and Windows list every socket, whoever owns it.
const ownersMayBeHidden = false
