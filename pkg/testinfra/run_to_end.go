// Copyright 2026 The Pluma Authors
//  All rights reserved.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//   http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package testinfra

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
)

// TestAlertRules runs promtool test rules of the Prometheus image at home on
// the file of alert rules with the tests of testFile, which name the rules
// by the file's base name. It returns what promtool said; a test that fails
// is an error.
func TestAlertRules(ctx context.Context, rulesFile, testFile string) (string, error) {
	image, err := ComposeImage("prometheus")
	if err != nil {
		return "", err
	}
	var files []testcontainers.ContainerFile
	for _, path := range []string{rulesFile, testFile} {
		b, err := os.ReadFile(path)
		if err != nil {
			return "", err
		}
		files = append(files, testcontainers.ContainerFile{Reader: strings.NewReader(string(b)), ContainerFilePath: "/rules/" + filepath.Base(path), FileMode: 0o644})
	}
	return runToEnd(ctx, image,
		testcontainers.WithEntrypoint("promtool"),
		testcontainers.WithCmd("test", "rules", "/rules/"+filepath.Base(testFile)),
		testcontainers.WithFiles(files...))
}

// RunToEnd runs a container of image, pinned as RunImage wants it, until it
// ends and returns its output; another exit code than 0 is an error.
func RunToEnd(ctx context.Context, image string, opts ...testcontainers.ContainerCustomizer) (string, error) {
	if !pinnedImage.MatchString(image) {
		return "", fmt.Errorf("testinfra: image %q is not pinned as name:tag@sha256:digest", image)
	}
	return runToEnd(ctx, image, opts...)
}

func runToEnd(ctx context.Context, image string, opts ...testcontainers.ContainerCustomizer) (string, error) {
	c, err := runImage(ctx, image, append(opts, testcontainers.WithWaitStrategy(wait.ForExit().WithExitTimeout(2*time.Minute)))...)
	if c != nil {
		defer func() { _ = c.Terminate(context.WithoutCancel(ctx)) }()
	}
	if err != nil {
		return "", err
	}
	st, err := c.State(ctx)
	if err != nil {
		return "", err
	}
	logs, err := c.Logs(ctx)
	if err != nil {
		return "", err
	}
	out, err := io.ReadAll(logs)
	if err != nil {
		return "", err
	}
	if st.ExitCode != 0 {
		return "", fmt.Errorf("testinfra: exit code %d: %s", st.ExitCode, out)
	}
	return strings.TrimSpace(string(out)), nil
}
