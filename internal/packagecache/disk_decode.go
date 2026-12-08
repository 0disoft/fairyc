package packagecache

import (
	"bytes"
	"encoding/base64"
	"errors"

	"github.com/0disoft/fairyc/internal/moduleinterface"
)

const diskRecordPrefix = `{"schema":"` + DiskRecordSchema + `","version":"` + DiskRecordVersion + `","record":{"key":"`

var errNoncanonicalDiskRecord = errors.New("package cache disk record is not canonically encoded")
var diskArtifactBase64 = base64.StdEncoding.Strict()

// Cache v1 admits exactly the bytes written by encodeDiskRecord. Every
// variable string is a lowercase digest, a known artifact kind or padded
// base64, so none of the strings has JSON escapes. Check the canonical
// framing in place and decode each payload once into caller-owned storage.
func decodeDiskRecord(encoded []byte, maxBytes uint64) (Record, error) {
	if maxBytes == 0 || len(encoded) == 0 || uint64(len(encoded)) > maxBytes {
		return Record{}, ErrRecordTooLarge
	}
	reader := diskRecordReader{encoded}
	if !reader.consume(diskRecordPrefix) {
		return Record{}, errNoncanonicalDiskRecord
	}
	key, err := ParseKey(string(reader.quotedTail()))
	if err != nil || !reader.consume(`,"publicInterface":"`) {
		return Record{}, errNoncanonicalDiskRecord
	}
	public, err := moduleinterface.ParseHash(string(reader.quotedTail()))
	if err != nil || !reader.consume(`,"artifacts":[`) {
		return Record{}, errNoncanonicalDiskRecord
	}
	record := Record{Key: key, PublicInterface: public}
	for {
		if !reader.consume(`{"kind":"`) {
			return Record{}, errNoncanonicalDiskRecord
		}
		kind := string(reader.quotedTail())
		index := len(record.Artifacts)
		// The finite kind set and strict ordering also bound the loop.
		if !validArtifactKind(kind) || (index > 0 && record.Artifacts[index-1].Kind >= kind) ||
			!reader.consume(`,"data":"`) {
			return Record{}, errNoncanonicalDiskRecord
		}
		payload := reader.quotedTail()
		if len(payload) < 4 || len(payload)%4 != 0 || !reader.consume("}") {
			return Record{}, errNoncanonicalDiskRecord
		}
		data := make([]byte, diskArtifactBase64.DecodedLen(len(payload)))
		n, err := diskArtifactBase64.Decode(data, payload)
		// Strict rejects nonzero pad bits. Go's decoder ignores CR/LF even
		// in strict mode, so require the unique padded length as well.
		if err != nil || n == 0 || diskArtifactBase64.EncodedLen(n) != len(payload) {
			return Record{}, errNoncanonicalDiskRecord
		}
		record.Artifacts = append(record.Artifacts, Artifact{Kind: kind, Data: data[:n]})
		if !reader.consume(",") {
			break
		}
	}
	if !reader.consume("]}}") || len(reader.remaining) != 0 {
		return Record{}, errNoncanonicalDiskRecord
	}
	if _, err := validateRecord(record); err != nil {
		return Record{}, err
	}
	return record, nil
}

type diskRecordReader struct{ remaining []byte }

func (reader *diskRecordReader) consume(literal string) bool {
	if !bytes.HasPrefix(reader.remaining, []byte(literal)) {
		return false
	}
	reader.remaining = reader.remaining[len(literal):]
	return true
}

func (reader *diskRecordReader) quotedTail() []byte {
	end := bytes.IndexByte(reader.remaining, '"')
	if end < 0 {
		return nil
	}
	value := reader.remaining[:end]
	reader.remaining = reader.remaining[end+1:]
	return value
}
