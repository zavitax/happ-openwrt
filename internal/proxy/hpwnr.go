package proxy

import (
	"bytes"
	"context"
	"errors"
	"os/exec"
)

const MaxPayload = 8 << 20

type Runner interface {
	Fetch(context.Context, Subscription, string, string) ([]byte, error)
	Convert(context.Context, []byte, string) ([]byte, error)
}

type HPWNR struct{ Path string }

type boundedBuffer struct {
	buffer bytes.Buffer
	limit  int
}

func (b *boundedBuffer) Write(p []byte) (int, error) {
	if b.buffer.Len()+len(p) > b.limit {
		return 0, errors.New("helper output too large")
	}
	return b.buffer.Write(p)
}

func (b *boundedBuffer) Bytes() []byte { return b.buffer.Bytes() }

func (h HPWNR) run(ctx context.Context, input []byte, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, h.Path, args...)
	if input != nil {
		cmd.Stdin = bytes.NewReader(input)
	}
	out := &boundedBuffer{limit: MaxPayload}
	stderr := &boundedBuffer{limit: 64 << 10}
	cmd.Stdout, cmd.Stderr = out, stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return nil, errors.New("hpwnr request timed out or was cancelled")
		}
		// Upstream errors may contain subscription tokens. Never relay stderr or argv.
		return nil, errors.New("hpwnr failed; check its installation and provider reachability")
	}
	return out.Bytes(), nil
}

func (h HPWNR) Fetch(ctx context.Context, sub Subscription, hwid, ua string) ([]byte, error) {
	if sub.UserAgent != "" {
		ua = sub.UserAgent
	}
	return h.run(ctx, nil, sub.URL, "fetch", "ua", ua, "hwid", hwid, "raw", "stdout")
}

func (h HPWNR) Convert(ctx context.Context, raw []byte, format string) ([]byte, error) {
	mode := "uri"
	if format == "singbox" {
		mode = "sb"
	}
	return h.run(ctx, raw, mode)
}
