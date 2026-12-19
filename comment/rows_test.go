package comment

import (
	"bytes"
	"cmp"
	"encoding/json"
	"encoding/json/jsontext"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"
	"testing/iotest"
	"time"
)

func TestResponseBoundaries(t *testing.T) {
	data := []byte("[" + strings.Repeat(`"日本語\n\u3042",`, 2000) + `"end"]`)
	for _, length := range []int64{-1, 0, 1, int64(len(data)), ResponseLimit + 1} {
		parts, err := ReadBlocks(iotest.HalfReader(bytes.NewReader(data)), length)
		if err != nil || !bytes.Equal(bytes.Join(parts, nil), data) || (length == -1 && len(parts) < 2) {
			t.Fatalf("hint %d: %v, %d blocks", length, err, len(parts))
		}
		var text []string
		if err := Unmarshal(parts, &text); err != nil || len(text) != 2001 || text[0] != "日本語\nあ" || text[2000] != "end" {
			t.Fatalf("split JSON hint %d: %v", length, err)
		}
		bad := io.MultiReader(bytes.NewReader(data), iotest.ErrReader(io.ErrUnexpectedEOF))
		if parts, err := ReadBlocks(bad, length); !errors.Is(err, ErrRead) || parts != nil {
			t.Fatalf("failed transport returned %d blocks, %v", len(parts), err)
		}
	}
	for _, length := range []int64{-1, 1} {
		if parts, err := ReadBlocks(strings.NewReader(strings.Repeat(" ", ResponseLimit+1)), length); !errors.Is(err, ErrRead) || parts != nil {
			t.Fatal("oversize response accepted")
		}
	}
	if Hint([][]byte{bytes.Repeat([]byte("}"), 32*(Limit+1))}) != Limit {
		t.Fatal("unbounded hint")
	}
}

func TestNormalize(t *testing.T) {
	for _, tc := range []struct {
		body string
		ms   int64
		want string
	}{
		{"a", -1, ""}, {"\t\u0000 ", 0, ""}, {"a\rb", 86400000, "a\nb"}, {"a", 86400001, ""},
	} {
		if got := Normalize(tc.body, tc.ms); got != tc.want {
			t.Errorf("Normalize(%q,%d)=%q", tc.body, tc.ms, got)
		}
	}
}

func TestStableSort(t *testing.T) {
	type row struct {
		ms       int64
		original int
	}
	for _, times := range [][]int64{{}, {1}, {1, 2, 2, 3}, {1, 3, 5, 2, 3, 2, 3, 1, 5}, {9, 6, 5, 4, 2, 1, 2}, {0, -1, -2, -3, -4, -5, 1 << 51}} {
		var rows []row
		for i, ms := range times {
			rows = append(rows, row{ms, i})
		}
		want := slices.Clone(rows)
		slices.SortStableFunc(want, func(a, b row) int { return cmp.Compare(a.ms, b.ms) })
		Sort(rows, func(r *row) int64 { return r.ms })
		if !slices.Equal(rows, want) {
			t.Errorf("got %v want %v", rows, want)
		}
	}
}

func TestArrayPolicy(t *testing.T) {
	for _, mode := range []Mode{Strict, Compatible} {
		for _, input := range []string{"null", "[1,2]", "[1", "{}"} {
			d := jsontext.NewDecoder(strings.NewReader(input))
			seen := false
			err := ReadArray(d, &seen, mode, d.SkipValue)
			valid := input == "[1,2]" || input == "null" && mode == Compatible
			if (err == nil) != valid {
				t.Errorf("mode %v input %s: %v", mode, input, err)
			}
			if valid && !errors.Is(ReadArray(d, &seen, mode, d.SkipValue), ErrRepeatedArray) {
				t.Fatal("repeated array accepted")
			}
		}
	}
}

func TestReadArrayErrors(t *testing.T) {
	d := jsontext.NewDecoder(strings.NewReader("{}"))
	var seen bool
	if err := ReadArray(d, &seen, Strict, d.SkipValue); !errors.Is(err, ErrInvalid) {
		t.Fatal("missing array error", err)
	}
	callbackErr := errors.New("app error")
	d = jsontext.NewDecoder(strings.NewReader("[1]"))
	if err := ReadArray(d, &seen, Strict, func() error { return callbackErr }); err != callbackErr {
		t.Fatal("lost callback error", err)
	}
}

func TestStrictRow(t *testing.T) {
	dec := Decoder{Mode: Strict}
	parse := func(input string) Row {
		t.Helper()
		got, err := dec.ReadRow(jsontext.NewDecoder(strings.NewReader(input)), true)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	row := parse(`{"id":"a","postedAt":"2024-02-01T12:30:00Z","body":"abc","vposMs":0,"userId":"42","commands":["184"]}`)
	if row.Incomplete || row.Body != "abc" || row.UserID != "42" || row.ID != "a" || !row.PostedAt.Equal(time.Date(2024, 2, 1, 12, 30, 0, 0, time.UTC)) || !slices.Equal(row.Commands, []string{"184"}) {
		t.Fatal(row)
	}
	for _, input := range []string{`{"body":"b","userId":"42"}`, `{"vposMs":42}`, `null`, `{"body":"a","vposMs":null}`, `{"body":null,"vposMs":0}`} {
		got := parse(input)
		if !got.Incomplete || Normalize(got.Body, got.VposMs) != "" || got.UserID != "" {
			t.Errorf("expected incomplete row for %q: %+v", input, got)
		}
	}
	for _, extra := range []string{`"userId":null`, `"USERID":"42"`, `"userId":"42","USERID":"45"`, `"postedAt":12,"id":false`} {
		got := parse(`{"body":"a","vposMs":0,` + extra + "}")
		if got.Incomplete || got.Body != "a" || got.UserID != "" || got.ID != "" || !got.PostedAt.IsZero() {
			t.Error(got)
		}
	}
	for _, input := range []string{`{"body":"a","BoDy":"b"}`, `{"vposMs":0,"VposMs":1}`, `{"commands":[],"Commands":[]}`, `{"commands":[{}]}`, `{"vposMs":1.0}`} {
		for _, keep := range []bool{false, true} {
			if _, err := dec.ReadRow(jsontext.NewDecoder(strings.NewReader(input)), keep); err == nil {
				t.Errorf("accepted %s", input)
			}
		}
	}
}

func TestCompatibleRow(t *testing.T) {
	var dec Decoder
	read := func(input string) Row {
		t.Helper()
		got, err := dec.ReadRow(jsontext.NewDecoder(strings.NewReader(input), json.DefaultOptionsV1()), true)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	first := read(`{"body":"a","Body":null,"vpoſMs":1,"vposMs":null,"commands":["red","ue"],"COMMANDS":[null],"USERID":"42"}`)
	second := read(`{"body":"b","commands":["big"]}`)
	first.Commands = append(first.Commands, "blue")
	if first.Body != "a" || first.VposMs != 1 || first.UserID != "42" || !slices.Equal(first.Commands, []string{"red", "blue"}) || !slices.Equal(second.Commands, []string{"big"}) {
		t.Fatal(first, second)
	}
}

func TestInvalidCommandsDoNotAffectLaterRows(t *testing.T) {
	// In compatible mode null leaves a string unchanged. A failed decode
	// may already have populated slots for the next retained row.
	for _, bad := range []string{
		`{"commands":["ue",1]}`,
		`{"commands":["ue","red","small","184",{}]}`,
	} {
		var dec Decoder
		read := func(input string) (Row, error) {
			d := jsontext.NewDecoder(strings.NewReader(input), json.DefaultOptionsV1(), json.ReportErrorsWithLegacySemantics(false))
			return dec.ReadRow(d, true)
		}
		first, err := read(`{"commands":["shita"]}`)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := read(bad); err == nil {
			t.Fatalf("accepted %s", bad)
		}
		next, err := read(`{"commands":[null,null,null,null]}`)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(first.Commands, []string{"shita"}) || !slices.Equal(next.Commands, []string{"", "", "", ""}) {
			t.Errorf("after %s: earlier row %q, later row %q", bad, first.Commands, next.Commands)
		}
	}
}
