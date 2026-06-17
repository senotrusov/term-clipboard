// Copyright 2026 Stanislav Senotrusov
//
// This work is dual-licensed under the Apache License, Version 2.0
// and the MIT License. Refer to the LICENSE file in the top-level directory
// for the full license terms.
//
// SPDX-License-Identifier: Apache-2.0 OR MIT

package main

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"io"
	"os"
)

func main() {
	// Create a buffer to accumulate the base64 encoded output.
	// This ensures we do not print any output until the input is fully read.
	var buf bytes.Buffer

	// Create a streaming base64 encoder that writes directly to the buffer.
	encoder := base64.NewEncoder(base64.StdEncoding, &buf)

	// Stream from stdin directly to the base64 encoder.
	// This blocks until EOF is reached, ensuring the upstream process has finished.
	if _, err := io.Copy(encoder, os.Stdin); err != nil {
		fmt.Fprintln(os.Stderr, "Error reading stdin or encoding:", err)
		os.Exit(1)
	}

	// Close the encoder to flush any remaining buffered/padding bytes to the destination buffer.
	if err := encoder.Close(); err != nil {
		fmt.Fprintln(os.Stderr, "Error closing encoder:", err)
		os.Exit(1)
	}

	// Output the OSC 52 escape sequence containing the buffered base64 data.
	// \x1b is ESC (Escape) and \x07 is BEL (Bell)
	fmt.Printf("\x1b]52;c;%s\x07", buf.String())
}
