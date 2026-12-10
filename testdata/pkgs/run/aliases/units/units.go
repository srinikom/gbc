// Package units declares the types package kv names through aliases.
package units

import "fmt"

type Temp float64

func (t Temp) String() string { return fmt.Sprintf("%.1fC", float64(t)) }

type Vec[T any] struct{ items []T }

func (v *Vec[T]) Push(x T) { v.items = append(v.items, x) }

func (v *Vec[T]) Len() int { return len(v.items) }
