package cdriver

import "github.com/0disoft/fairyc/internal/cbackend"

type FrameField struct {
	Name   string `json:"name"`
	Type   string `json:"type"`
	Offset int    `json:"offset"`
}

type FrameUpdate struct {
	Method         string       `json:"method"`
	Mode           string       `json:"mode"`
	Transport      string       `json:"transport"`
	BytesPerRecord int          `json:"bytesPerRecord"`
	FixedBytes     int          `json:"fixedBytes"`
	Fields         []FrameField `json:"fields"`
	Axes           []string     `json:"axes"`
}

type FrameContract struct {
	Flag              string        `json:"flag"`
	Version           int           `json:"version"`
	ByteOrder         string        `json:"byteOrder"`
	RecordBytes       int           `json:"recordBytes"`
	Fields            []FrameField  `json:"fields"`
	MinRecords        int           `json:"minRecords"`
	MaxRecords        int           `json:"maxRecords"`
	InputBytesFormula string        `json:"inputBytesFormula"`
	Updates           []FrameUpdate `json:"updates"`
	Atomic            bool          `json:"atomic"`
	HandleScope       string        `json:"handleScope"`
	InvalidatedBy     []string      `json:"invalidatedBy"`
	TrapRestore       string        `json:"trapRestore"`
	RetryFailedTick   bool          `json:"retryFailedTick"`
}

// FrameContracts describes the two session profiles without loading a workspace.
func FrameContracts() map[string]FrameContract {
	layout := frameLayoutV2()
	fields := func(names ...string) []FrameField {
		result := make([]FrameField, len(names))
		for i, name := range names {
			result[i] = FrameField{Name: name, Type: layout.Scalar, Offset: i * 4}
		}
		return result
	}
	contracts := map[string]FrameContract{}
	for _, profile := range cbackend.BrowserProfiles() {
		if !profile.Options.BrowserFrames && !profile.Options.BrowserFramesV2 {
			continue
		}
		c := FrameContract{
			Flag: profile.Flag, ByteOrder: layout.ByteOrder, RecordBytes: layout.RecordBytes,
			Fields: fields(layout.RecordFields[:]...), MinRecords: 1, MaxRecords: layout.MaxRecords,
			InputBytesFormula: "fixedBytes + bytesPerRecord * recordCount",
			Atomic:            true, HandleScope: "session-instance-generation",
			InvalidatedBy: []string{"successful-update", "instance-replacement", "shutdown"},
		}
		if profile.Options.BrowserFrames {
			c.Version, c.TrapRestore = 1, "initial"
			c.Updates = []FrameUpdate{{Method: "tick", Mode: "delta", Transport: "scalar", FixedBytes: 4, Fields: fields("dx"), Axes: []string{"x"}}}
		} else {
			c.Version, c.TrapRestore = 2, "last-published"
			c.Updates = []FrameUpdate{
				{Method: "tickBatch", Mode: "delta", Transport: "Int32Array", BytesPerRecord: layout.InputBytesPerRecord, Fields: fields(layout.DeltaFields[:]...), Axes: []string{"x", "y"}},
				{Method: "applyPositions", Mode: "absolute", Transport: "Int32Array", BytesPerRecord: layout.InputBytesPerRecord, Fields: fields(layout.AbsoluteFields[:]...), Axes: []string{"x", "y"}},
			}
		}
		contracts[profile.Name] = c
	}
	return contracts
}
