// Set weekday posting slots, then put a thread in the next free one.
//
//	SOCIALMCP_API_KEY=smcp_... go run ./examples/queue-a-thread
package main

import (
	"context"
	"fmt"
	"log"

	socialmcp "github.com/socialmcp/socialmcp-go"
)

func main() {
	ctx := context.Background()
	client, err := socialmcp.NewClient()
	if err != nil {
		log.Fatal(err)
	}
	_, err = client.PostingTimes.Set(ctx, socialmcp.SetPostingTimesParams{
		Times: []socialmcp.PostingTime{{Time: "09:00", Days: socialmcp.Weekdays}},
	})
	if err != nil {
		log.Fatal(err)
	}
	post, err := client.Posts.Create(ctx, socialmcp.PostCreateParams{
		Parts: []socialmcp.Part{
			{Text: "We rebuilt our editor from scratch. Here is what we learned 🧵"},
			{Text: "1. Start with the undo stack, not the toolbar."},
			{Text: "2. Measure typing latency on the slowest laptop you can find."},
		},
		PostingTime: socialmcp.PostingTimeNext,
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("Queued %s for %s\n", post.ID, post.ScheduledAt.Local())
}
