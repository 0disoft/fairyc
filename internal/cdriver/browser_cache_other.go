//go:build !linux

package cdriver

import "context"

func (BrowserPlan) browserSDK(context.Context) ([32]byte, bool) { return [32]byte{}, false }
