// Copyright 2026 The PipeCD Authors.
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

package toolregistry

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"golang.org/x/sync/singleflight"
)

func TestRegistry_Kubectl_VersionNotFound(t *testing.T) {
	t.Parallel()

	binDir := t.TempDir()
	r := &registry{
		binDir:       binDir,
		versions:     make(map[string]struct{}),
		installGroup: &singleflight.Group{},
		logger:       zap.NewNop(),
	}

	_, _, err := r.Kubectl(context.Background(), "0.0.0")
	require.Error(t, err)

	// The error page must not be left as a binary, it would be reused after a restart.
	assert.NoFileExists(t, filepath.Join(binDir, "kubectl-0.0.0"))
}
