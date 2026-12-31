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

package metadatastore

import (
	"context"
	"maps"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/pipe-cd/pipecd/pkg/app/server/service/pipedservice"
	"github.com/pipe-cd/pipecd/pkg/model"
)

type fakeAPIClient struct {
	shared  metadata
	plugins map[string]metadata
	stages  map[string]metadata
}

func (c *fakeAPIClient) SaveDeploymentSharedMetadata(ctx context.Context, req *pipedservice.SaveDeploymentSharedMetadataRequest, opts ...grpc.CallOption) (*pipedservice.SaveDeploymentSharedMetadataResponse, error) {
	md := make(map[string]string, len(c.shared)+len(req.Metadata))
	maps.Copy(md, c.shared)
	maps.Copy(md, req.Metadata)
	c.shared = md
	return &pipedservice.SaveDeploymentSharedMetadataResponse{}, nil
}

func (c *fakeAPIClient) SaveDeploymentPluginMetadata(ctx context.Context, req *pipedservice.SaveDeploymentPluginMetadataRequest, opts ...grpc.CallOption) (*pipedservice.SaveDeploymentPluginMetadataResponse, error) {
	ori := c.plugins[req.PluginName]
	md := make(map[string]string, len(ori)+len(req.Metadata))
	maps.Copy(md, ori)
	maps.Copy(md, req.Metadata)
	c.plugins[req.PluginName] = md
	return &pipedservice.SaveDeploymentPluginMetadataResponse{}, nil
}

func (c *fakeAPIClient) SaveStageMetadata(ctx context.Context, req *pipedservice.SaveStageMetadataRequest, opts ...grpc.CallOption) (*pipedservice.SaveStageMetadataResponse, error) {
	ori := c.stages[req.StageId]
	md := make(map[string]string, len(ori)+len(req.Metadata))
	maps.Copy(md, ori)
	maps.Copy(md, req.Metadata)
	c.stages[req.StageId] = md
	return &pipedservice.SaveStageMetadataResponse{}, nil
}

func TestStore(t *testing.T) {
	t.Parallel()

	ac := &fakeAPIClient{
		shared:  make(map[string]string, 0),
		plugins: make(map[string]metadata, 0),
		stages:  make(map[string]metadata, 0),
	}
	d := &model.Deployment{
		MetadataV2: &model.DeploymentMetadata{
			Shared: &model.DeploymentMetadata_KeyValues{
				KeyValues: map[string]string{
					"key-1": "value-1",
				},
			},
			Plugins: map[string]*model.DeploymentMetadata_KeyValues{
				"plugin-1": {
					KeyValues: map[string]string{
						"plugin-1-key-1": "plugin-1-value-1",
					},
				},
			},
		},
		Stages: []*model.PipelineStage{
			{
				Id: "stage-1",
				Metadata: map[string]string{
					"stage-1-key-1": "stage-1-value-1",
				},
			},
		},
	}

	ctx := context.Background()
	store := newMetadataStore(ac, d)
	t.Logf("[DEBUG] store.shared: %+v\n", store.shared)
	t.Logf("[DEBUG] store.plugins: %+v\n", store.plugins)
	t.Logf("[DEBUG] store.plugins[plugin-1]: %+v\n", store.plugins["plugin-1"])
	t.Logf("[DEBUG] store.stages: %+v\n", store.stages)
	t.Logf("[DEBUG] store.stages[stage-1]: %+v\n", store.stages["stage-1"])

	// Shared metadata.
	{
		// existing key
		value, found := store.SharedGet("key-1")
		assert.Equal(t, "value-1", value)
		assert.Equal(t, true, found)

		// nonexistent key
		value, found = store.SharedGet("key-2")
		assert.Equal(t, "", value)
		assert.Equal(t, false, found)
	}

	// Plugin metadata.
	{
		// existing key
		value, found := store.pluginGet("plugin-1", "plugin-1-key-1")
		assert.Equal(t, "plugin-1-value-1", value)
		assert.Equal(t, true, found)

		// nonexistent key
		value, found = store.pluginGet("plugin-1", "plugin-1-key-2")
		assert.Equal(t, "", value)
		assert.Equal(t, false, found)

		// put new and existing keys
		err := store.pluginPutMulti(ctx, "plugin-1", map[string]string{
			"plugin-1-key-2": "plugin-1-value-2",
			"plugin-1-key-1": "plugin-1-value-1-new",
			"plugin-1-key-3": "plugin-1-value-3",
		})
		assert.Equal(t, nil, err)
		value, found = store.pluginGet("plugin-1", "plugin-1-key-1")
		assert.Equal(t, "plugin-1-value-1-new", value)
		assert.Equal(t, true, found)
		value, found = store.pluginGet("plugin-1", "plugin-1-key-2")
		assert.Equal(t, "plugin-1-value-2", value)
		assert.Equal(t, true, found)
		value, found = store.pluginGet("plugin-1", "plugin-1-key-3")
		assert.Equal(t, "plugin-1-value-3", value)
		assert.Equal(t, true, found)

		assert.Equal(t, metadata{
			"plugin-1-key-1": "plugin-1-value-1-new",
			"plugin-1-key-2": "plugin-1-value-2",
			"plugin-1-key-3": "plugin-1-value-3",
		}, ac.plugins["plugin-1"])
	}

	// Stage metadata.
	{
		// existing key
		value, found := store.StageGet("stage-1", "stage-1-key-1")
		assert.Equal(t, "stage-1-value-1", value)
		assert.Equal(t, true, found)

		// nonexistent key
		value, found = store.StageGet("stage-1", "nonexistent-key")
		assert.Equal(t, "", value)
		assert.Equal(t, false, found)

		// put new and existing keys
		err := store.stagePutMulti(ctx, "stage-1", map[string]string{
			"stage-1-key-1": "stage-1-value-1-new",
			"stage-1-key-2": "stage-1-value-2",
		})
		assert.Equal(t, nil, err)
		value, found = store.StageGet("stage-1", "stage-1-key-1")
		assert.Equal(t, "stage-1-value-1-new", value)
		assert.Equal(t, true, found)
		value, found = store.StageGet("stage-1", "stage-1-key-2")
		assert.Equal(t, "stage-1-value-2", value)
		assert.Equal(t, true, found)

		assert.Equal(t, map[string]metadata{
			"stage-1": {
				"stage-1-key-1": "stage-1-value-1-new",
				"stage-1-key-2": "stage-1-value-2",
			},
		}, ac.stages)
	}
}

// failingAPIClient returns err for the first failures calls.
type failingAPIClient struct {
	fakeAPIClient
	err      error
	failures int
	calls    int
}

func (c *failingAPIClient) SaveDeploymentPluginMetadata(ctx context.Context, req *pipedservice.SaveDeploymentPluginMetadataRequest, opts ...grpc.CallOption) (*pipedservice.SaveDeploymentPluginMetadataResponse, error) {
	c.calls++
	if c.calls <= c.failures {
		return nil, c.err
	}
	return c.fakeAPIClient.SaveDeploymentPluginMetadata(ctx, req, opts...)
}

func (c *failingAPIClient) SaveStageMetadata(ctx context.Context, req *pipedservice.SaveStageMetadataRequest, opts ...grpc.CallOption) (*pipedservice.SaveStageMetadataResponse, error) {
	c.calls++
	if c.calls <= c.failures {
		return nil, c.err
	}
	return c.fakeAPIClient.SaveStageMetadata(ctx, req, opts...)
}

func TestStore_RetrySavingMetadata(t *testing.T) {
	t.Parallel()

	testcases := []struct {
		name      string
		err       error
		wantErr   bool
		wantCalls int
		wantSaved metadata
	}{
		{
			name:      "temporary error",
			err:       status.Error(codes.Unavailable, "control plane is restarting"),
			wantErr:   false,
			wantCalls: 2,
			wantSaved: metadata{"key": "value"},
		},
		{
			name:      "error that can not be retried",
			err:       status.Error(codes.PermissionDenied, "permission denied"),
			wantErr:   true,
			wantCalls: 1,
			wantSaved: nil,
		},
	}
	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			newClient := func() *failingAPIClient {
				return &failingAPIClient{
					fakeAPIClient: fakeAPIClient{
						plugins: make(map[string]metadata),
						stages:  make(map[string]metadata),
					},
					err:      tc.err,
					failures: 1,
				}
			}

			ac := newClient()
			err := newMetadataStore(ac, &model.Deployment{}).stagePutMulti(t.Context(), "stage-1", map[string]string{"key": "value"})
			require.Equal(t, tc.wantErr, err != nil, "err: %v", err)
			assert.Equal(t, tc.wantCalls, ac.calls)
			assert.Equal(t, tc.wantSaved, ac.stages["stage-1"])

			ac = newClient()
			err = newMetadataStore(ac, &model.Deployment{}).pluginPutMulti(t.Context(), "plugin-1", map[string]string{"key": "value"})
			require.Equal(t, tc.wantErr, err != nil, "err: %v", err)
			assert.Equal(t, tc.wantCalls, ac.calls)
			assert.Equal(t, tc.wantSaved, ac.plugins["plugin-1"])
		})
	}
}
