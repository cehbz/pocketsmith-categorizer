package main

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"os"
	"time"

	api "github.com/cehbz/pocketsmith"

	"github.com/cehbz/pocketsmith-categorizer/attention"
	"github.com/cehbz/pocketsmith-categorizer/config"
	"github.com/cehbz/pocketsmith-categorizer/pocketsmith"
	"github.com/cehbz/pocketsmith-categorizer/retry"
	"github.com/cehbz/pocketsmith-categorizer/review"
	"github.com/cehbz/pocketsmith-categorizer/tripfile"
	"github.com/cehbz/pocketsmith-categorizer/trips"
)

// pageCmd serves the review page to this machine until it is stopped.
func pageCmd(ctx context.Context, args []string) error {
	if len(args) > 0 {
		return errors.New("usage: categorize page")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	configFile, _ := config.Paths(home)
	cfg, err := config.Load(configFile)
	if err != nil {
		return err
	}
	key, err := config.ReadSecret(ctx, "op", cfg.KeyRef)
	if err != nil {
		return err
	}
	at, err := url.Parse(config.ReviewURL)
	if err != nil {
		return err
	}
	l, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", at.Port()))
	if err != nil {
		return err
	}
	p := &review.Page{
		Ledger:  &pocketsmith.Ledger{API: &api.Client{BaseURL: api.DefaultBaseURL, Key: key, HTTP: retry.Client(30 * time.Second)}},
		Answers: config.AnswersPath(home),
		Trips: func() (trips.List, error) {
			list, _, err := tripfile.File{List: config.TripsPath(home), Written: config.WrittenTripsPath(home)}.Load()
			return list, err
		},
		Size: attention.Size{Absolute: cfg.Attention.Large, SD: cfg.Attention.SD},
		Now:  time.Now,
	}
	p.Read() // it takes about a minute, so before the page is first opened
	return http.Serve(l, p)
}
