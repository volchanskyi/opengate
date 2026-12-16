package dbtx

import (
	"context"
	"database/sql"
	"sync"
)

// consoleSpare is how many of a pool's connections only a signed-in technician's request takes,
// so a rollout or a reconnecting fleet always leaves the console a connection.
const consoleSpare = 5

type consoleKey struct{}

// WithConsole marks ctx as a signed-in technician's request, which takes its connection directly.
func WithConsole(ctx context.Context) context.Context {
	return context.WithValue(ctx, consoleKey{}, true)
}

func fromConsole(ctx context.Context) bool {
	console, _ := ctx.Value(consoleKey{}).(bool)
	return console
}

// placesByPool holds each pool's places, sized from its open-connection limit at first use. A pool
// lives as long as the process, so its entry does too.
var placesByPool sync.Map

// Hold waits for one of db's places for machine and background work, and returns its release.
// A console request, and a pool too small to keep places, go ahead at once.
func Hold(ctx context.Context, db *sql.DB) (func(), error) {
	if fromConsole(ctx) {
		return func() {}, nil
	}
	places := placesOf(db)
	if places == nil {
		return func() {}, nil
	}
	select {
	case places <- struct{}{}:
		return func() { <-places }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// Within runs fn while it holds one of db's places.
func Within(ctx context.Context, db *sql.DB, fn func() error) error {
	release, err := Hold(ctx, db)
	if err != nil {
		return err
	}
	defer release()
	return fn()
}

// Held runs fn while it holds one of db's places, and returns what fn returns.
func Held[T any](ctx context.Context, db *sql.DB, fn func() (T, error)) (T, error) {
	release, err := Hold(ctx, db)
	if err != nil {
		var none T
		return none, err
	}
	defer release()
	return fn()
}

// placesOf is db's places: its open-connection limit less consoleSpare, or nil for a pool of
// consoleSpare connections or fewer, or one with no limit.
func placesOf(db *sql.DB) chan struct{} {
	if held, ok := placesByPool.Load(db); ok {
		return held.(chan struct{})
	}
	var places chan struct{}
	if n := db.Stats().MaxOpenConnections - consoleSpare; n > 0 {
		places = make(chan struct{}, n)
	}
	held, _ := placesByPool.LoadOrStore(db, places)
	return held.(chan struct{})
}
