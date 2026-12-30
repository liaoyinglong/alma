//go:build !windows

package projectinventory

import (
	"errors"
	"io"
	"net"
	"path/filepath"
	"time"
)

func dial(path string) (io.ReadWriteCloser, error) {
	if !filepath.IsAbs(path) || network(path) {
		return nil, errors.New("not a local socket")
	}
	c, e := net.DialTimeout("unix", path, 250*time.Millisecond)
	if e == nil {
		e = c.SetDeadline(time.Now().Add(1200 * time.Millisecond))
		if e != nil {
			c.Close()
		}
	}
	return c, e
}
