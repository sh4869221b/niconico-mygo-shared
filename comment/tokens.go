package comment

import (
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"errors"
	"strconv"
	"strings"
	"time"
)

// Mode selects the input contract used by the calling application.
type Mode uint8

const (
	// Compatible follows encoding/json v1, including repeated scalar fields.
	Compatible Mode = iota
	// Strict requires unique body, vposMs and commands fields, and reads
	// optional history metadata. Missing body or time discards the row.
	Strict
)

var (
	// ErrRepeatedArray lets a Compatible caller replay the original document
	// using the ordinary decoder. Strict callers reject the response.
	ErrRepeatedArray = errors.New("repeated comment array")
	// ErrInvalid identifies a schema violation, distinct from callback errors.
	ErrInvalid = errors.New("invalid comment data")
)

// ReadArray iterates over a single array. Each read must consume one element.
// Null is accepted only for a Compatible response.
func ReadArray(d *jsontext.Decoder, seen *bool, mode Mode, read func() error) error {
	if *seen {
		return ErrRepeatedArray
	}
	if mode == Strict && d.PeekKind() != '[' {
		return ErrInvalid
	}
	*seen = true
	return array(d, read)
}

func array(d *jsontext.Decoder, read func() error) error {
	switch d.PeekKind() {
	case 'n':
		return d.SkipValue()
	case '[':
		if _, err := d.ReadToken(); err != nil {
			return err
		}
	default:
		return ErrInvalid
	}
	for d.PeekKind() != ']' {
		if err := read(); err != nil {
			return err
		}
	}
	_, err := d.ReadToken()
	return err
}

// Row is temporary input for an application-specific row. Convert UserID
// immediately according to the application's identity policy. Incomplete
// flags absent or null required fields in Strict mode.
type Row struct {
	Body       string
	VposMs     int64
	Commands   []string
	UserID     string
	ID         string
	PostedAt   time.Time
	Incomplete bool
}

// Decoder shares command storage across one response. Do not copy or use
// concurrently. The zero value uses Compatible mode.
type Decoder struct {
	Mode     Mode
	commands []string
	row      Row
}

// ReadRow reads one array element. After the retention limit, keep=false
// still validates field types and JSON syntax without retaining text.
func (dec *Decoder) ReadRow(d *jsontext.Decoder, keep bool) (Row, error) {
	err := dec.read(d, keep)
	row := dec.row
	dec.row = Row{}
	if err != nil {
		return Row{}, err
	}
	return row, nil
}

func (dec *Decoder) read(d *jsontext.Decoder, keep bool) error {
	row := &dec.row
	strict := dec.Mode == Strict
	first, err := d.ReadToken()
	if err != nil {
		return err
	}
	if first.Kind() == 'n' {
		row.Incomplete = strict
		return nil
	}
	if first.Kind() != '{' {
		return ErrInvalid
	}
	var body, vpos, commands, user bool
	for {
		t, err := d.ReadToken()
		if err != nil {
			return err
		}
		if t.Kind() == '}' {
			break
		}
		if t.Kind() != '"' {
			return ErrInvalid
		}
		field := t.String()
		switch commentField(field) {
		case "id", "postedAt":
			// Malformed optional history metadata must not reject a cue.
			if !strict || !keep || d.PeekKind() != '"' {
				err = d.SkipValue()
				break
			}
			t, err = d.ReadToken()
			if err == nil {
				if field == "id" {
					row.ID = t.String()
				} else {
					row.PostedAt, _ = time.Parse(time.RFC3339Nano, t.String())
				}
			}
		case "userId":
			// Strict input must use a single canonical identity. Compatible
			// input takes the last value, including a non-string.
			row.UserID = ""
			if keep && (!strict || !user && field == "userId") && d.PeekKind() == '"' {
				t, err = d.ReadToken()
				if err == nil {
					row.UserID = t.String()
				}
			} else {
				err = d.SkipValue()
			}
			user = true
		case "body":
			kind := d.PeekKind()
			if strict && body || kind != '"' && kind != 'n' {
				return ErrInvalid
			}
			body = true
			if strict && kind == 'n' {
				row.Incomplete = true
			}
			if keep {
				err = jsonv2.UnmarshalDecode(d, &row.Body)
			} else {
				err = d.SkipValue()
			}
		case "vposMs":
			if strict && vpos {
				return ErrInvalid
			}
			vpos = true
			v, e := d.ReadValue()
			if e != nil {
				return e
			}
			if v[0] != 'n' {
				row.VposMs, err = strconv.ParseInt(string(v), 10, 64)
			} else if strict {
				row.Incomplete = true
				row.VposMs = -1
			}
		case "commands":
			if strict && commands {
				return ErrInvalid
			}
			commands = true
			if keep {
				err = dec.readCommands(d, &row.Commands)
			} else {
				err = skipCommentCommands(d)
			}
		default:
			err = d.SkipValue()
		}
		if err != nil {
			return err
		}
	}
	if strict && (!body || !vpos) {
		row.Incomplete = true
		row.Body, row.UserID = "", ""
	}
	return nil
}
func skipCommentCommands(d *jsontext.Decoder) error {
	return array(d, func() error {
		if k := d.PeekKind(); k != '"' && k != 'n' {
			return ErrInvalid
		}
		return d.SkipValue()
	})
}

// Match the ordinary decoder's case-insensitive field names; unknown fields are skipped.
func commentField(key string) string {
	if key == "id" || key == "postedAt" {
		return key
	}
	if key == "" {
		return ""
	}
	// The four initials have only ASCII case equivalents. Select one
	// candidate before comparing the whole key, including Unicode folds.
	var name string
	switch key[0] {
	case 'b', 'B':
		name = "body"
	case 'c', 'C':
		name = "commands"
	case 'u', 'U':
		name = "userId"
	case 'v', 'V':
		name = "vposMs"
	default:
		return ""
	}
	if key == name || strings.EqualFold(key, name) {
		return name
	}
	return ""
}

// Decode the first array directly into a small shared block. Clip each
// result to its length so appending to one row can never affect another.
// A repeated commands field must merge into the row under the usual v1
// rules, including null elements that leave earlier values in place.
func (dec *Decoder) readCommands(d *jsontext.Decoder, dst *[]string) error {
	if *dst != nil {
		return jsonv2.UnmarshalDecode(d, dst)
	}
	const common = 4
	if len(dec.commands) < common {
		dec.commands = make([]string, 128)
	}
	*dst = dec.commands[:0:common]
	if err := jsonv2.UnmarshalDecode(d, dst); err != nil {
		// Null may leave an element untouched under v1 semantics.
		// Discard any partial writes before these slots are reused.
		clear(dec.commands[:common])
		return err
	}
	if n := len(*dst); n <= common {
		dec.commands = dec.commands[n:]
		*dst = (*dst)[:n:n]
	} else {
		// The decoder grew a separate slice for a longer array.
		clear(dec.commands[:common])
	}
	return nil
}
