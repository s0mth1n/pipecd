// Copyright 2024 The PipeCD Authors.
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

package main

import (
	"embed"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

//go:embed testdata/*
var testdata embed.FS

type roundTripperFunc func(*http.Request) (*http.Response, error)

func (f roundTripperFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestMainWritesReleasesOutput(t *testing.T) {
	var (
		workspace  = t.TempDir()
		tmp        = t.TempDir()
		eventPath  = filepath.Join(tmp, "event.json")
		outputPath = filepath.Join(tmp, "output")
	)
	// Keep the global git config of the machine untouched.
	t.Setenv("HOME", tmp)
	t.Setenv("XDG_CONFIG_HOME", tmp)

	git := func(args ...string) string {
		cmd := exec.Command("git", append([]string{"-c", "user.name=test", "-c", "user.email=test@example.com"}, args...)...)
		cmd.Dir = workspace
		out, err := cmd.CombinedOutput()
		require.NoError(t, err, string(out))
		return strings.TrimSpace(string(out))
	}
	commitRelease := func(tag string) string {
		require.NoError(t, os.WriteFile(filepath.Join(workspace, "RELEASE"), []byte("tag: "+tag+"\n"), 0o600))
		git("add", "RELEASE")
		git("commit", "-m", "Release "+tag)
		return git("rev-parse", "HEAD")
	}
	git("init")
	before := commitRelease("v0.1.0")
	git("tag", "v0.1.0")
	after := commitRelease("v0.2.0")

	event := `{"before":"` + before + `","after":"` + after + `","repository":{"name":"repo","owner":{"login":"owner"}}}`
	require.NoError(t, os.WriteFile(eventPath, []byte(event), 0o600))
	require.NoError(t, os.WriteFile(outputPath, []byte("previous=1\n"), 0o600))
	t.Setenv("GITHUB_WORKSPACE", workspace)
	t.Setenv("GITHUB_EVENT_NAME", eventPush)
	t.Setenv("GITHUB_EVENT_PATH", eventPath)
	t.Setenv("GITHUB_OUTPUT", outputPath)

	origArgs, origTransport := os.Args, http.DefaultTransport
	t.Cleanup(func() { os.Args, http.DefaultTransport = origArgs, origTransport })
	os.Args = []string{"gh-release", "token=dummy"}
	http.DefaultTransport = roundTripperFunc(func(r *http.Request) (*http.Response, error) {
		// The release does not exist yet, and creating it succeeds.
		status := http.StatusNotFound
		if r.Method == http.MethodPost {
			status = http.StatusCreated
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader("{}")), Request: r}, nil
	})

	require.Equal(t, 0, _main())

	got, err := os.ReadFile(outputPath)
	require.NoError(t, err)
	assert.Regexp(t, `^previous=1\nreleases=\[\{"tag":"v0\.2\.0",.*\}\]\n$`, string(got))
}
