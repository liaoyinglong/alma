//go:build windows

package projectinventory

import "golang.org/x/sys/windows"

// Inspect just pipe names, never their data. Core uses local named pipes;
// exclude holders and other accounts in windowsCorePaths.
func windowsPipeNames() []string {
	p, e := windows.UTF16PtrFromString(`\\.\pipe\*`)
	if e != nil {
		return nil
	}
	var row windows.Win32finddata
	h, e := windows.FindFirstFile(p, &row)
	if e != nil {
		return nil
	}
	defer windows.FindClose(h)
	var out []string
	for len(out) < 4096 {
		out = append(out, windows.UTF16ToString(row.FileName[:]))
		if windows.FindNextFile(h, &row) != nil {
			break
		}
	}
	return out
}
