package provider

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/algolia/algoliasearch-client-go/v4/algolia/search"
	"github.com/algolia/algoliasearch-client-go/v4/algolia/transport"
)

// taskRequester answers every request with the task status returned by respond,
// which receives the 1-based number of the request.
type taskRequester struct {
	calls   int
	respond func(call int) (statusCode int, body string)
}

func (r *taskRequester) Request(req *http.Request, _ time.Duration, _ time.Duration) (*http.Response, error) {
	r.calls++
	statusCode, body := r.respond(r.calls)
	return &http.Response{
		StatusCode: statusCode,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(body)),
		Request:    req,
	}, nil
}

func newTaskTestClient(t *testing.T, requester transport.Requester) *apiClient {
	t.Helper()

	searchClient, err := search.NewClientWithConfig(search.SearchConfiguration{
		Configuration: transport.Configuration{
			AppID:     "test-app",
			ApiKey:    "test-key",
			Requester: requester,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return &apiClient{searchClient: searchClient}
}

func TestWaitForTask(t *testing.T) {
	t.Parallel()

	t.Run("waits until the task is published", func(t *testing.T) {
		t.Parallel()

		requester := &taskRequester{respond: func(call int) (int, string) {
			if call < 3 {
				return http.StatusOK, `{"status":"notPublished"}`
			}
			return http.StatusOK, `{"status":"published"}`
		}}
		if err := newTaskTestClient(t, requester).waitForTask(context.Background(), "test", 1); err != nil {
			t.Fatalf("waitForTask() error = %v", err)
		}
		if requester.calls != 3 {
			t.Errorf("got %d requests, want 3", requester.calls)
		}
	})

	t.Run("returns API errors without retrying", func(t *testing.T) {
		t.Parallel()

		requester := &taskRequester{respond: func(int) (int, string) {
			return http.StatusForbidden, `{"message":"forbidden","status":403}`
		}}
		if err := newTaskTestClient(t, requester).waitForTask(context.Background(), "test", 1); err == nil {
			t.Fatal("waitForTask() error = nil, want an error")
		}
		if requester.calls != 1 {
			t.Errorf("got %d requests, want 1", requester.calls)
		}
	})

	t.Run("stops when the context is cancelled", func(t *testing.T) {
		t.Parallel()

		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		requester := &taskRequester{respond: func(int) (int, string) {
			cancel()
			return http.StatusOK, `{"status":"notPublished"}`
		}}
		err := newTaskTestClient(t, requester).waitForTask(ctx, "test", 1)
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("waitForTask() error = %v, want %v", err, context.Canceled)
		}
	})
}
