//go:build !windows

package detect

import "os"

func isRoot() bool { return os.Geteuid() == 0 }
