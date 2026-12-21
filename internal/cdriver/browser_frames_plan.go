package cdriver

// FrameLayout describes the fixed-width buffers of the frames-v2 plan.
type FrameLayout struct {
	ByteOrder           string    `json:"byteOrder"`
	Scalar              string    `json:"scalar"`
	RecordBytes         int       `json:"recordBytes"`
	RecordFields        [4]string `json:"recordFields"`
	InputBytesPerRecord int       `json:"inputBytesPerRecord"`
	DeltaFields         [2]string `json:"deltaFields"`
	AbsoluteFields      [2]string `json:"absoluteFields"`
	MaxRecords          int       `json:"maxRecords"`
	BufferBytes         int       `json:"bufferBytes"`
}

func frameLayoutV2() *FrameLayout {
	const record, input, capacity = 16, 8, 65536
	return &FrameLayout{
		ByteOrder: "little", Scalar: "i32", RecordBytes: record,
		RecordFields:        [4]string{"x", "y", "width", "height"},
		InputBytesPerRecord: input, DeltaFields: [2]string{"dx", "dy"}, AbsoluteFields: [2]string{"x", "y"},
		MaxRecords: capacity, BufferBytes: (2*record + input) * capacity,
	}
}
