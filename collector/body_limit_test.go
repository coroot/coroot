package collector

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/coroot/coroot/db"
	"github.com/golang/snappy"
	"github.com/stretchr/testify/assert"
)

func TestRequestBodyLimit(t *testing.T) {
	c := &Collector{
		projects: map[db.ProjectId]*db.Project{"p": {Id: "p", Name: "default", Settings: db.ProjectSettings{
			ApiKeys: []db.ApiKey{{Key: strings.Repeat("0", 32)}},
		}}},
		traceBatches: map[db.ProjectId]*TracesBatch{},
		logBatches:   map[db.ProjectId]*LogsBatch{},
	}
	encoders := map[string]func(io.Writer) io.WriteCloser{
		"gzip":   func(w io.Writer) io.WriteCloser { return gzip.NewWriter(w) },
		"snappy": func(w io.Writer) io.WriteCloser { return snappy.NewBufferedWriter(w) },
	}
	status := func(handler http.HandlerFunc, encoding string, size int) int {
		body := &bytes.Buffer{}
		e := encoders[encoding](body)
		_, _ = e.Write(make([]byte, size))
		_ = e.Close()
		r := httptest.NewRequest(http.MethodPost, "/", body)
		r.Header.Set("Content-Type", "application/x-protobuf")
		r.Header.Set("Content-Encoding", encoding)
		w := httptest.NewRecorder()
		handler(w, r)
		return w.Code
	}
	for encoding := range encoders {
		for _, handler := range []http.HandlerFunc{c.Traces, c.Logs} {
			assert.Equal(t, http.StatusOK, status(handler, encoding, 0), encoding)
			assert.Equal(t, http.StatusRequestEntityTooLarge, status(handler, encoding, 65<<20), encoding)
		}
	}
}
