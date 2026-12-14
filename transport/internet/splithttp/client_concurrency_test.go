package splithttp

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"

	"github.com/xtls/xray-core/common/buf"
	"github.com/xtls/xray-core/transport/pipe"
)

type countedResponse struct {
	io.Reader
	closed atomic.Int32
}

func (r *countedResponse) Close() error {
	r.closed.Add(1)
	return nil
}

func TestWaitReadCloserHandoff(t *testing.T) {
	for _, closeFirst := range []bool{true, false} {
		synctest.Test(t, func(t *testing.T) {
			var stream WaitReadCloser
			body := &countedResponse{Reader: bytes.NewBufferString("ok")}
			done := make(chan error, 1)
			go func() {
				var b [2]byte
				_, err := io.ReadFull(&stream, b[:])
				if err == nil && string(b[:]) != "ok" {
					err = errors.New("wrong body")
				}
				done <- err
			}()
			synctest.Wait()
			if closeFirst {
				_ = stream.Close()
			}
			stream.Set(body)
			err := <-done
			if (closeFirst && !errors.Is(err, io.ErrClosedPipe)) || (!closeFirst && err != nil) {
				t.Fatalf("close first %v: %v", closeFirst, err)
			}
			_ = stream.Close()
			if body.closed.Load() != 1 {
				t.Fatalf("closed %d times", body.closed.Load())
			}
		})
	}
}

func TestWaitReadCloserConcurrentClose(t *testing.T) {
	for range 50 {
		stream := &WaitReadCloser{Wait: make(chan struct{})}
		body := &countedResponse{Reader: bytes.NewBufferString("x")}
		var wg sync.WaitGroup
		wg.Go(func() { stream.Set(body) })
		wg.Go(func() { _, _ = stream.Read(make([]byte, 1)) })
		for range 2 {
			wg.Go(func() { _ = stream.Close() })
		}
		wg.Wait()
		if body.closed.Load() != 1 {
			t.Fatalf("closed %d times", body.closed.Load())
		}
	}
}

type traceTransport func(*http.Request) (*http.Response, error)

func (f traceTransport) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestCloseStreamBeforeHeaders(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		client, peer := net.Pipe()
		defer client.Close()
		defer peer.Close()
		stopped := make(chan struct{})
		transport := traceTransport(func(req *http.Request) (*http.Response, error) {
			trace := httptrace.ContextClientTrace(req.Context())
			trace.GotConn(httptrace.GotConnInfo{Conn: client})
			<-req.Context().Done()
			close(stopped)
			return nil, req.Context().Err()
		})
		dialer := &DefaultDialerClient{transportConfig: &Config{}, client: &http.Client{Transport: transport}}
		stream, _, _, err := dialer.OpenStream(context.Background(), "http://localhost/", "test", nil, false)
		if err != nil {
			t.Fatal(err)
		}
		if err = stream.Close(); err != nil {
			t.Fatal(err)
		}
		<-stopped
		synctest.Wait()
		if dialer.IsClosed() {
			t.Fatal("closing a stream invalidated its shared client")
		}
	})
}

func TestUploadWriterCountAfterBufferHandoff(t *testing.T) {
	reader, w := pipe.New(pipe.WithSizeLimit(0))
	writer := uploadWriter{Writer: w, maxLen: 257}
	input := bytes.Repeat([]byte("data"), 8192)
	done := make(chan []byte, 1)
	go func() {
		var data []byte
		for {
			mb, err := reader.ReadMultiBuffer()
			for _, b := range mb {
				data = append(data, b.Bytes()...)
			}
			buf.ReleaseMulti(mb)
			if err != nil {
				break
			}
		}
		done <- data
	}()
	n, err := writer.Write(input)
	_ = writer.Close()
	if got := <-done; err != nil || n != len(input) || !bytes.Equal(got, input) {
		t.Fatalf("wrote %d, received %d, expected %d, error %v", n, len(got), len(input), err)
	}
	if n, err := writer.Write(input); n != 0 || err == nil {
		t.Fatalf("write on closed pipe: %d, %v", n, err)
	}
}

type failedCloseReader struct{ io.Reader }

func (failedCloseReader) Close() error { return io.ErrUnexpectedEOF }

func TestSplitConnectionReportsReaderCloseError(t *testing.T) {
	r, w := io.Pipe()
	defer r.Close()
	conn := &splitConn{reader: failedCloseReader{r}, writer: w}
	if err := conn.Close(); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("lost read close error: %v", err)
	}
}
