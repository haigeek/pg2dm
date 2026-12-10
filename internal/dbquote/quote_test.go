package dbquote

import "testing"

func TestIdentEscapesDoubleQuote(t *testing.T) {
	if got := Ident(`a"b`); got != `"a""b"` {
		t.Fatalf("unexpected ident: %s", got)
	}
	if got := Qualified(`s"1`, `t"2`); got != `"s""1"."t""2"` {
		t.Fatalf("unexpected qualified name: %s", got)
	}
}
