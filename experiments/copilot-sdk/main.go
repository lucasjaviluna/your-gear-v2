// Command copilot-sdk is an opt-in diagnostic, not a Gear provider.
// It never sends workspace context or exposes tools to the Copilot runtime.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"time"

	copilot "github.com/github/copilot-sdk/go"
	"github.com/github/copilot-sdk/go/rpc"
)

func main() {
	model := flag.String("model", "", "explicit model for a fixed, billable smoke prompt")
	authorized := flag.Bool("authorized", false, "confirm use of the explicitly authenticated Copilot account")
	flag.Parse()
	if !*authorized || flag.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "use -authorized to confirm access; optionally choose -model for a smoke request")
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	if err := run(ctx, *model); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(ctx context.Context, model string) error {
	dir, err := os.MkdirTemp("", "yg2-copilot-probe-")
	if err != nil {
		return errors.New("cannot create isolated probe directory")
	}
	defer os.RemoveAll(dir)
	// Use only an explicitly supplied credential. Never inherit a token from
	// an unrelated GitHub CLI account or fall back to another model provider.
	token := strings.TrimSpace(os.Getenv("YG2_COPILOT_TOKEN"))
	if token == "" {
		return errors.New("set YG2_COPILOT_TOKEN to an authorized SDK-compatible GitHub token")
	}
	useLoggedInUser := false
	client := copilot.NewClient(&copilot.ClientOptions{
		Mode:             copilot.ModeEmpty,
		WorkingDirectory: dir,
		BaseDirectory:    dir,
		GitHubToken:      token,
		UseLoggedInUser:  &useLoggedInUser,
	})
	defer client.ForceStop()
	if err := client.Start(ctx); err != nil {
		return errors.New("Copilot SDK runtime failed to start")
	}
	status, err := client.GetAuthStatus(ctx)
	if err != nil || status == nil || !status.IsAuthenticated {
		return errors.New("Copilot SDK authentication unavailable")
	}
	if status.Login != nil {
		fmt.Println("Authenticated account:", *status.Login)
	}
	models, err := client.ListModels(ctx)
	if err != nil {
		return errors.New("Copilot SDK model catalog unavailable")
	}
	found := false
	for _, item := range models {
		fmt.Println(item.ID)
		found = found || item.ID == model
	}
	if model == "" {
		return nil
	}
	if !found || model == "auto" {
		return errors.New("select a concrete model from the authorized catalog")
	}
	no := false
	session, err := client.CreateSession(ctx, &copilot.SessionConfig{
		Model:               model,
		AvailableTools:      []string{},
		EnableSessionStore:  &no,
		OnPermissionRequest: func(copilot.PermissionRequest, copilot.PermissionInvocation) (rpc.PermissionDecision, error) {
			return &rpc.PermissionDecisionReject{}, nil
		},
	})
	if err != nil {
		return errors.New("isolated Copilot session could not be created")
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = session.Abort(cleanup)
	}()
	response, err := session.SendAndWait(ctx, copilot.MessageOptions{Prompt: "Reply with the literal text GEAR_COPILOT_OK. Do not use tools."})
	if err != nil || response == nil {
		return errors.New("Copilot smoke did not complete")
	}
	data, ok := response.Data.(*copilot.AssistantMessageData)
	if !ok || strings.TrimSpace(data.Content) != "GEAR_COPILOT_OK" {
		return errors.New("Copilot smoke returned an unexpected response")
	}
	fmt.Println("GEAR_COPILOT_OK")
	return nil
}
