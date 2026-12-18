// Package comment reads bounded Niconico comment responses. Applications
// validate the envelope, thread identity and permissions before using rows.
package comment

import (
	"bytes"
	jsonv2 "encoding/json/v2"
	"errors"
	"io"

	"github.com/sh4869221b/niconico-mygo-shared/bounded"
)

const (
	// ResponseLimit is the maximum decoded response size in bytes.
	ResponseLimit = 8 << 20
	// Limit is the retention budget across all threads, after filtering.
	Limit = 15000
)

// ErrRead indicates an oversized response or a transport failure.
var ErrRead = errors.New("failed to read bounded comment response")

// ReadBlocks reads at most ResponseLimit bytes, rejecting longer inputs and
// incomplete reads. Use a known length only as an allocation hint. For a chunked or
// compressed response the decoder can consume the original blocks.
func ReadBlocks(r io.Reader, length int64) ([][]byte, error) {
	if length > 0 && length <= ResponseLimit {
		data, err := bounded.Read(r, length, ResponseLimit)
		if err != nil || len(data) > ResponseLimit {
			return nil, ErrRead
		}
		return [][]byte{data}, nil
	}
	const blockSize = 64 << 10
	var blocks [][]byte
	total, size := 0, 1<<10
	join := false
	for {
		block := make([]byte, min(size, ResponseLimit+1-total))
		n := 0
		var err error
		// ReadFull cannot distinguish an ordinary short final block
		// from an unexpected EOF reported by the transport.
		for n < len(block) && err == nil {
			var count int
			count, err = r.Read(block[n:])
			n += count
		}
		total += n
		if total > ResponseLimit || err != nil && err != io.EOF {
			return nil, ErrRead
		}
		// A streaming decoder can grow to hold a whole token, including
		// whitespace. When a sample has no clear string boundary, use
		// contiguous input to avoid buffering a huge field twice.
		if !join && n == len(block) && !hasJSONQuote(block[:min(n, 1024)]) {
			join = true
		}
		if n > 0 || len(blocks) == 0 {
			blocks = append(blocks, block[:n])
		}
		if err == io.EOF {
			break
		}
		if join {
			// Larger blocks reduce the number of copies for huge fields.
			size = min(size*4, 256<<10)
		} else {
			size = min(size*4, blockSize)
		}
	}
	if join && len(blocks) > 1 {
		return [][]byte{bytes.Join(blocks, nil)}, nil
	}
	return blocks, nil
}

// A hint for choosing storage only. JSON validation stays in the decoder.
func hasJSONQuote(block []byte) bool {
	for i := 1; i < len(block); i++ {
		if block[i] == '"' && block[i-1] != '\\' {
			return true
		}
	}
	return false
}

// Hint estimates row storage from closed objects, capped for deeply nested
// metadata and strings containing braces. Callers must still enforce Limit.
func Hint(parts [][]byte) int {
	var n, braces int
	for _, data := range parts {
		n += len(data)
		braces += bytes.Count(data, []byte("}"))
	}
	return min(Limit, n/32, braces)
}

// Unmarshal decodes one envelope with the caller's JSON options. Retain the
// input blocks for callers that need to replay an ambiguous array.
func Unmarshal(parts [][]byte, dst any, opts ...jsonv2.Options) error {
	if len(parts) == 1 {
		return jsonv2.Unmarshal(parts[0], dst, opts...)
	}
	readers := make([]io.Reader, len(parts))
	for i, part := range parts {
		readers[i] = bytes.NewReader(part)
	}
	return jsonv2.UnmarshalRead(io.MultiReader(readers...), dst, opts...)
}
