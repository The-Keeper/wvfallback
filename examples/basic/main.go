// Command basic demonstrates a minimal wvfallback application.
package main

import (
	"log"
	"os"
	"os/signal"
	"syscall"

	wv "github.com/The-Keeper/wvfallback"
)

func main() {
	app, err := wv.New(wv.Options{
		URL:    "https://example.com",
		Title:  "wvfallback example",
		Width:  1024,
		Height: 768,
	})
	if err != nil {
		log.Fatal(err)
	}

	// Close the window when the process receives Ctrl+C or SIGTERM.
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-signals
		app.Terminate()
	}()

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
