//go:build js && wasm

// Command wasm is the check-in list generator built for the browser, for the
// GitHub Pages site in site/. Build it with site/build.sh.
//
// It sets a global wcaList object with three methods that return promises:
//
//	wcaList.load(idOrLink) → JSON of a view (see view.go)
//	wcaList.pdf(key)       → Uint8Array of that file of the last loaded competition
//	wcaList.zip()          → Uint8Array of a zip with all its files
//
// then calls window.wcaListReady() if the page defined it.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"syscall/js"

	"wca-competitor-list/generater"
)

// current is the last loaded competition, whose files pdf and zip make.
var current *generater.Result

func main() {
	js.Global().Set("wcaList", js.ValueOf(map[string]any{
		"load": js.FuncOf(func(_ js.Value, args []js.Value) any {
			input := arg(args)
			return promise(func() (any, error) {
				res, err := load(input)
				if err != nil {
					return nil, err
				}
				current = res
				b, err := json.Marshal(newView(res))
				return string(b), err
			})
		}),
		"pdf": js.FuncOf(func(_ js.Value, args []js.Value) any {
			key := arg(args)
			return promise(func() (any, error) {
				if current == nil {
					return nil, errors.New("no competition loaded")
				}
				f, ok := current.File(key)
				if !ok {
					return nil, errors.New("unknown file " + key)
				}
				var buf bytes.Buffer
				if err := generater.WritePDF(&buf, f); err != nil {
					return nil, err
				}
				return bytesToJS(buf.Bytes()), nil
			})
		}),
		"zip": js.FuncOf(func(js.Value, []js.Value) any {
			return promise(func() (any, error) {
				if current == nil {
					return nil, errors.New("no competition loaded")
				}
				var buf bytes.Buffer
				if err := generater.WriteZip(&buf, current.Files); err != nil {
					return nil, err
				}
				return bytesToJS(buf.Bytes()), nil
			})
		}),
	}))
	if ready := js.Global().Get("wcaListReady"); ready.Type() == js.TypeFunction {
		ready.Invoke()
	}
	select {} // keep the functions alive
}

// load downloads the public WCIF with the browser's fetch (the WCA API
// allows any site to) and builds the check-in files.
func load(input string) (*generater.Result, error) {
	id := generater.ParseCompetitionID(input)
	if id == "" {
		return nil, generater.ErrNoID
	}
	resp, err := await(js.Global().Call("fetch", generater.WCIFURL(id)))
	if err != nil {
		return nil, fmt.Errorf("call wcif: %w", err)
	}
	body, err := await(resp.Call("text"))
	if err != nil {
		return nil, fmt.Errorf("read wcif: %w", err)
	}
	return generater.ParseWCIF(id, resp.Get("status").Int(), strings.NewReader(body.String()))
}

// await waits for a JavaScript Promise. Call it from a goroutine only.
func await(p js.Value) (js.Value, error) {
	done := make(chan js.Value, 1)
	failed := make(chan error, 1)
	onDone := js.FuncOf(func(_ js.Value, args []js.Value) any {
		done <- args[0]
		return nil
	})
	onFail := js.FuncOf(func(_ js.Value, args []js.Value) any {
		failed <- errors.New(args[0].Call("toString").String())
		return nil
	})
	defer onDone.Release()
	defer onFail.Release()
	p.Call("then", onDone, onFail)
	select {
	case v := <-done:
		return v, nil
	case err := <-failed:
		return js.Value{}, err
	}
}

func arg(args []js.Value) string {
	if len(args) == 0 || args[0].Type() != js.TypeString {
		return ""
	}
	return args[0].String()
}

// promise runs fn in a goroutine, so it may block (the WCIF request does),
// and settles a JavaScript Promise with its result.
func promise(fn func() (any, error)) js.Value {
	var handler js.Func
	handler = js.FuncOf(func(_ js.Value, args []js.Value) any {
		resolve, reject := args[0], args[1]
		go func() {
			defer handler.Release()
			v, err := fn()
			if err != nil {
				reject.Invoke(js.Global().Get("Error").New(err.Error()))
				return
			}
			resolve.Invoke(v)
		}()
		return nil
	})
	return js.Global().Get("Promise").New(handler)
}

func bytesToJS(b []byte) js.Value {
	a := js.Global().Get("Uint8Array").New(len(b))
	js.CopyBytesToJS(a, b)
	return a
}
