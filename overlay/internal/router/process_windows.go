// SPDX-License-Identifier: LicenseRef-MITNC-1.1
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE
//go:build windows

package router

import (
	"syscall"

	"golang.org/x/sys/windows"
)

// The pinned upstream router has a Unix-only process attribute factory.
// This is the missing Windows build seam. It never starts a process.
// The demo does not expose router, gateway or sandbox management commands.
func routerProcessAttributes() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{
		CreationFlags: windows.CREATE_NEW_PROCESS_GROUP | windows.DETACHED_PROCESS,
		HideWindow:    true,
	}
}
