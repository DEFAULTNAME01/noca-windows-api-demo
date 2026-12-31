// SPDX-License-Identifier: LicenseRef-MITNC-1.1
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE
//go:build windows

package router

import (
	"testing"

	"golang.org/x/sys/windows"
)

func TestWindowsProcessFlags(t *testing.T) {
	p := routerProcessAttributes()
	if p == nil || !p.HideWindow || p.CreationFlags != windows.CREATE_NEW_PROCESS_GROUP|windows.DETACHED_PROCESS {
		t.Fatal("unexpected Windows process attributes")
	}
}
