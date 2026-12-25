// Copyright (c) 2023-2026, Nubificus LTD
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package hypervisors

import (
	"bufio"
	"fmt"
	"io"
	"strings"
)

// unixSocketPut sends a PUT request to a monitor's REST API over a unix socket.
func unixSocketPut(socketPath, urlPath, body string) error {
	conn, err := dialControlSocket(socketPath)
	if err != nil {
		return err
	}
	defer conn.Close()

	_, err = fmt.Fprintf(conn, "PUT %s HTTP/1.1\r\nHost: localhost\r\n"+
		"Content-Type: application/json\r\nContent-Length: %d\r\n\r\n%s", urlPath, len(body), body)
	if err != nil {
		return fmt.Errorf("failed to send PUT %s: %w", urlPath, err)
	}

	status, err := bufio.NewReader(io.LimitReader(conn, monitorResponseLimit)).ReadString('\n')
	if err != nil {
		return fmt.Errorf("failed to read the response to PUT %s: %w", urlPath, err)
	}
	// The status line of a successful request is "HTTP/1.1 2xx <reason>".
	_, code, _ := strings.Cut(status, " ")
	if !strings.HasPrefix(code, "2") {
		return fmt.Errorf("the monitor refused PUT %s: %s", urlPath, strings.TrimSpace(status))
	}

	return nil
}
