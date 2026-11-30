//go:build !(js && wasm)

package main

import (
	"fmt"
	"os"
)

// This command only runs in a browser: build it with site/build.sh.
func main() {
	fmt.Fprintln(os.Stderr, "build this for the browser: GOOS=js GOARCH=wasm (see site/build.sh)")
	os.Exit(2)
}
