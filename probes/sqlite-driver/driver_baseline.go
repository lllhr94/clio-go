//go:build baseline

package main

import "context"

const driverName = ""

var openDatabase func(context.Context, string) (database, error)
