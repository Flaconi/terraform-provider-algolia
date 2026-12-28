package provider

import (
	"context"
	"fmt"

	"github.com/algolia/algoliasearch-client-go/v4/algolia/search"
	"github.com/hashicorp/terraform-provider-algolia/internal/algoliautil"
)

// taskMaxPollAttempts bounds the wait for a single Algolia task to about one hour
// (algoliautil.Poll waits at most 5s between attempts), in line with the default
// timeout of the index resources.
const taskMaxPollAttempts = 720

// waitForTask blocks until the given task is published. It is used instead of the
// client's WaitForTask, which gives up after 50 attempts (about 3 minutes) and can't
// be cancelled. Algolia queues tasks, so a healthy one can take longer than that.
func (a *apiClient) waitForTask(ctx context.Context, indexName string, taskID int64) error {
	return algoliautil.Poll(ctx, fmt.Sprintf("task %d on index %q", taskID, indexName), taskMaxPollAttempts, func() (bool, error) {
		res, err := a.searchClient.GetTask(a.searchClient.NewApiGetTaskRequest(indexName, taskID), search.WithContext(ctx))
		if err != nil {
			return false, err
		}
		// The client returns neither a response nor an error when the context ends while
		// a response arrives. Poll then returns the context's error.
		if res == nil {
			return false, nil
		}
		return res.Status == search.TASK_STATUS_PUBLISHED, nil
	})
}
