package messages

import (
	"net/http"
	"testing"

	"github.com/slntopp/nocloud/pkg/nocloud/schema"
)

func TestSkipsReadOnlyForRootWithTheHeader(t *testing.T) {
	with := http.Header{}
	with.Set(NoReadHeader, "true")
	cases := []struct {
		name      string
		h         http.Header
		requestor string
		want      bool
	}{
		{"root asks", with, schema.ROOT_ACCOUNT_KEY, true},
		{"root does not ask", http.Header{}, schema.ROOT_ACCOUNT_KEY, false},
		{"an operator asks", with, "a4711078-e3aa-4289-ba4d-d92ba66cb840", false},
		{"a client asks", with, "client", false},
	}
	for _, c := range cases {
		if got := skipsRead(c.h, c.requestor); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
	other := http.Header{}
	other.Set(NoReadHeader, "1")
	if skipsRead(other, schema.ROOT_ACCOUNT_KEY) {
		t.Error("only the exact value true skips the mark")
	}
}
