package projectinventory

import (
	"errors"
	"golang.org/x/sys/windows"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func dial(path string) (io.ReadWriteCloser, error) {
	path = filepath.FromSlash(path)
	if !strings.HasPrefix(strings.ToLower(path), `\\.\pipe\`) {
		if !filepath.IsAbs(path) || network(path) {
			return nil, errors.New("not a local pipe")
		}
		path = `\\.\pipe\` + path
	}
	p, e := windows.UTF16PtrFromString(path)
	if e != nil {
		return nil, e
	}
	h, e := windows.CreateFile(p, windows.GENERIC_READ|windows.GENERIC_WRITE, 0, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_OVERLAPPED, 0)
	if e != nil {
		return nil, e
	}
	f := os.NewFile(uintptr(h), path)
	if e = f.SetDeadline(time.Now().Add(1200 * time.Millisecond)); e != nil {
		f.Close()
		return nil, e
	}
	return f, nil
}
