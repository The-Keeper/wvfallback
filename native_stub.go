//go:build !wv_native

package wvfallback

import "errors"

const nativeCompiled = false

func nativeUnavailableReason() string {
	return "this binary was built without native WebView support; rebuild with `-tags wv_native`"
}

func newNativeBackend(Options) (backend, error) {
	return nil, errors.New(nativeUnavailableReason())
}
