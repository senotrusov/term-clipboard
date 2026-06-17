// Copyright 2026 Stanislav Senotrusov
//
// This work is dual-licensed under the Apache License, Version 2.0
// and the MIT License. Refer to the LICENSE file in the top-level directory
// for the full license terms.
//
// SPDX-License-Identifier: Apache-2.0 OR MIT

package main

import (
	"bufio"
	"encoding/base64"
	"fmt"
	"io"
	"os"
	"time"

	"golang.org/x/term"
)

func main() {
	if err := run(); err != nil {
		// Print errors to stderr so standard output remains clean
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	fd := int(os.Stdin.Fd())

	// Ensure we are interacting with an actual terminal
	if !term.IsTerminal(fd) {
		return fmt.Errorf("stdin is not a terminal; cannot request clipboard via OSC 52")
	}

	// Put terminal in raw mode to read the response sequence directly
	oldState, err := term.MakeRaw(fd)
	if err != nil {
		return fmt.Errorf("failed to put terminal in raw mode: %w", err)
	}
	// Ensure we restore the terminal state before exiting
	defer term.Restore(fd, oldState)

	// Send OSC 52 query for the system clipboard ('c').
	// We write this to os.Stderr so that os.Stdout can be safely redirected
	// by the user (e.g., `osc-reader > file.txt`) without corrupting the file.
	fmt.Fprint(os.Stderr, "\x1b]52;c;?\x1b\\")

	// Set up a pipe to stream the base64 data to the decoder
	pr, pw := io.Pipe()

	// Implement a timeout in case the terminal emulator doesn't support OSC 52.
	// This prevents the application from hanging forever.
	timer := time.AfterFunc(30*time.Second, func() {
		pw.CloseWithError(fmt.Errorf("timeout waiting for terminal response (OSC 52 might be unsupported or blocked)"))
	})

	// Goroutine to process the raw input stream
	go func() {
		defer pw.Close()
		reader := bufio.NewReader(os.Stdin)

		// 1. Look for the start of the OSC 52 response: "\x1b]52;"
		target := "\x1b]52;"
		state := 0
		for state < len(target) {
			b, err := reader.ReadByte()
			if err != nil {
				pw.CloseWithError(err)
				return
			}
			if b == target[state] {
				state++
			} else if b == target[0] {
				state = 1
			} else {
				state = 0
			}
		}

		// A valid response is being received, disable the timeout
		timer.Stop()

		// 2. Skip the clipboard identifier (e.g., 'c') until the second ';'
		for {
			b, err := reader.ReadByte()
			if err != nil {
				pw.CloseWithError(err)
				return
			}
			if b == ';' {
				break
			}
		}

		// 3. Stream the Base64 payload into the pipe
		for {
			b, err := reader.ReadByte()
			if err != nil {
				pw.CloseWithError(err)
				return
			}

			if b == '\a' { // End of sequence: BEL
				break
			}
			if b == '\x1b' { // End of sequence: String Terminator (ST, \x1b\\)
				next, err := reader.Peek(1)
				if err == nil && next[0] == '\\' {
					reader.ReadByte() // Consume the trailing backslash
				}
				break
			}

			// Ignore whitespaces/newlines to prevent strict base64 decoding errors
			if b == '\r' || b == '\n' || b == ' ' || b == '\t' {
				continue
			}

			// Stream chunk
			pw.Write([]byte{b})
		}
	}()

	// Stream from the pipe reader, decode Base64, and output to os.Stdout.
	// Memory footprint stays tiny regardless of how large the clipboard text is.
	decoder := base64.NewDecoder(base64.StdEncoding, pr)
	_, err = io.Copy(os.Stdout, decoder)

	return err
}
