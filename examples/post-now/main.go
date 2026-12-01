// Post to X and LinkedIn now.
//
//	SOCIALMCP_API_KEY=smcp_... go run ./examples/post-now "Shipped dark mode today"
package main

import (
	"context"
	"fmt"
	"log"
	"os"

	socialmcp "github.com/socialmcp/socialmcp-go"
)

func main() {
	if len(os.Args) < 2 {
		log.Fatal("usage: post-now <text>")
	}
	client, err := socialmcp.NewClient()
	if err != nil {
		log.Fatal(err)
	}
	post, err := client.Posts.Create(context.Background(), socialmcp.PostCreateParams{
		Text:     os.Args[1],
		Networks: []socialmcp.Network{socialmcp.NetworkX, socialmcp.NetworkLinkedIn},
	})
	if err != nil {
		log.Fatal(err)
	}
	for _, t := range post.Targets {
		fmt.Printf("%s: %s\n", t.Network, t.Status)
	}
}
