package main

// holding is a fleet floor of a fixed size.
func holding(machines int) func() int { return func() int { return machines } }
