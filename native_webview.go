//go:build wv_native

package wvfallback

import (
	"context"
	"errors"
	"sync/atomic"

	webview "github.com/webview/webview_go"
)

const nativeCompiled = true

func nativeUnavailableReason() string { return "" }

type nativeBackend struct {
	view   webview.WebView
	closed atomic.Bool
}

func newNativeBackend(opts Options) (backend, error) {
	view := webview.New(opts.Debug)
	if view == nil {
		return nil, errors.New("wvfallback: native WebView could not be created")
	}

	view.SetTitle(opts.Title)
	view.SetSize(opts.Width, opts.Height, webview.HintNone)
	view.Navigate(opts.URL)

	return &nativeBackend{view: view}, nil
}

func (b *nativeBackend) name() Backend { return BackendWebView }

func (b *nativeBackend) run() error {
	b.view.Run()
	b.closed.Store(true)
	b.view.Destroy()
	return nil
}

func (b *nativeBackend) eval(ctx context.Context, script string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if b.closed.Load() {
		return errors.New("wvfallback: WebView is closed")
	}
	b.view.Dispatch(func() {
		if !b.closed.Load() {
			b.view.Eval(script)
		}
	})
	return nil
}

func (b *nativeBackend) terminate() {
	if !b.closed.Load() {
		b.view.Terminate()
	}
}
