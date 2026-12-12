package provider

import "context"

type Message struct {
	Role string
	Text string
}

type Usage struct {
	InputTokens  int64
	OutputTokens int64
}

// Event carries a text delta, usage, or a terminal error. Closing the stream
// without an error signals completion.
type Event struct {
	Text  string
	Usage *Usage
	Err   error
}

type Streamer interface {
	Stream(context.Context, []Message) <-chan Event
}
