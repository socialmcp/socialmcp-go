// Upload a video straight from disk and put it in the next posting slot.
//
//	SOCIALMCP_API_KEY=smcp_... go run ./examples/upload-video ./demo.mp4 "A 30-second demo"
package main

import (
	"context"
	"fmt"
	"log"
	"os"

	socialmcp "github.com/socialmcp/socialmcp-go"
)

func main() {
	if len(os.Args) < 3 {
		log.Fatal("usage: upload-video <file> <alt text>")
	}
	ctx := context.Background()
	client, err := socialmcp.NewClient()
	if err != nil {
		log.Fatal(err)
	}
	video, err := client.Media.UploadFile(ctx, os.Args[1], socialmcp.UploadParams{Alt: os.Args[2]})
	if err != nil {
		log.Fatal(err)
	}
	post, err := client.Posts.Create(ctx, socialmcp.PostCreateParams{
		Parts:       []socialmcp.Part{{Text: "New feature, quick demo 👇", MediaIDs: []string{video.ID}}},
		PostingTime: socialmcp.PostingTimeNext,
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("Scheduled %s for %s\n", post.ID, post.ScheduledAt.Local())
}
