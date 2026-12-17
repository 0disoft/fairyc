package cstdlibcontract

import "maps"

// LinuxSymbolComponents returns a snapshot of direct owners, before dependency closure.
func LinuxSymbolComponents() map[string]Component { return maps.Clone(symbolComponents) }
