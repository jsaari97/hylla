package syncserver

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestStreamExtendsWriteDeadline(t *testing.T) {
	data := bytes.Repeat([]byte("book"), 4096)
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		controller := http.NewResponseController(w)
		if err := controller.SetWriteDeadline(time.Now().Add(50 * time.Millisecond)); err != nil {
			t.Error(err)
			return
		}
		stream := streamWriter{w, controller}
		if _, err := stream.Write(data); err != nil {
			t.Error(err)
			return
		}
		time.Sleep(100 * time.Millisecond)
		if _, err := stream.Write(data); err != nil {
			t.Error(err)
		}
	}))
	server.StartTLS()
	defer server.Close()
	resp, err := server.Client().Get(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	got, err := io.ReadAll(resp.Body)
	if err != nil || !bytes.Equal(got, bytes.Repeat(data, 2)) {
		t.Fatal(len(got), err)
	}
}
