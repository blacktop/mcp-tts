package cmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"sync/atomic"
	"syscall"

	"github.com/charmbracelet/log"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// serve runs the MCP server on stdin and stdout until the client disconnects or
// a signal arrives, then settles the speech still under way.
func serve(server *mcp.Server, cancel context.CancelFunc) error {
	// Signals stay registered until the process exits: clients follow one with
	// another, which must not cut the shutdown short.
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	server.AddReceivingMiddleware(endWithServer)

	var inputEnded atomic.Bool
	served := make(chan error, 1)
	go func() {
		err := server.Run(serverCtx, &mcp.StdioTransport{})
		inputEnded.Store(true)
		// Transport closed (one-shot pipe or client disconnect): let detached
		// playback finish so audio isn't cut off. Each playback is bounded by
		// its own budget, so this wait ends.
		log.Debug("Transport closed; waiting for in-flight playback")
		drainPlayback(cancel)
		served <- err
	}()

	select {
	case err := <-served:
		// A closed stdio transport (EOF) is the normal end of a session, not a
		// failure.
		if err != nil && !errors.Is(err, io.EOF) {
			return fmt.Errorf("failed to serve MCP: %w", err)
		}
	case sig := <-signals:
		log.Warn("Exiting...", "signal", sig)
		if stopsSpeech(sig, stdinIsTerminal(), inputEnded.Load()) {
			stopPlayback(cancel)
		} else {
			leavePlayback(cancel)
		}
	}
	return nil
}

// endWithServer cancels unanswered tool calls when the server ends and makes the
// server wait for them, so that none leaves a process or a temp file behind. The
// SDK does not end request contexts together with the server's.
func endWithServer(next mcp.MethodHandler) mcp.MethodHandler {
	return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
		if method != "tools/call" {
			return next(ctx, method, req)
		}
		playbackWG.Add(1)
		defer playbackWG.Done()
		ctx, cancel := context.WithCancel(ctx)
		defer cancel()
		defer context.AfterFunc(serverCtx, cancel)()
		return next(ctx, method, req)
	}
}

// stopsSpeech reports whether a signal comes from the person running the server
// by hand, who wants silence, and not from a client ending its session. A client
// holds the other end of stdin and either signals while it is open or closes it
// and sends SIGTERM. An interrupt after the input ended is a Ctrl-C on a
// one-shot `cat msgs.jsonl | mcp-tts`.
func stopsSpeech(sig os.Signal, stdinIsTerminal, inputEnded bool) bool {
	return stdinIsTerminal || (sig == os.Interrupt && inputEnded)
}

func stdinIsTerminal() bool {
	info, err := os.Stdin.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}
