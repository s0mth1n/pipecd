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

package mysql

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/base64"
	"errors"
	"io"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pipe-cd/pipecd/pkg/datastore"
	"github.com/pipe-cd/pipecd/pkg/model"
)

// fakeConn is a database connection that returns the given rows for any query,
// then ends the iteration with the given error.
type fakeConn struct {
	driver.Conn
	rows []string
	err  error
}

func (c *fakeConn) Connect(context.Context) (driver.Conn, error) { return c, nil }
func (c *fakeConn) Driver() driver.Driver                        { return nil }
func (c *fakeConn) Close() error                                 { return nil }

func (c *fakeConn) QueryContext(context.Context, string, []driver.NamedValue) (driver.Rows, error) {
	return &fakeRows{rows: c.rows, err: c.err}, nil
}

type fakeRows struct {
	rows []string
	err  error
}

func (r *fakeRows) Columns() []string { return []string{"Data"} }
func (r *fakeRows) Close() error      { return nil }

func (r *fakeRows) Next(dest []driver.Value) error {
	if len(r.rows) == 0 {
		return r.err
	}
	dest[0] = r.rows[0]
	r.rows = r.rows[1:]
	return nil
}

func TestNext(t *testing.T) {
	errConnLost := errors.New("connection lost")

	testcases := []struct {
		name      string
		err       error
		expectErr error
	}{
		{
			name:      "all rows were read",
			err:       io.EOF,
			expectErr: datastore.ErrIteratorDone,
		},
		{
			name:      "connection was lost before all rows were read",
			err:       errConnLost,
			expectErr: errConnLost,
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			db := sql.OpenDB(&fakeConn{rows: []string{`{"id":"app-1"}`}, err: tc.err})
			defer db.Close()

			rows, err := db.QueryContext(t.Context(), "SELECT Data FROM Application")
			require.NoError(t, err)
			it := &Iterator{rows: rows}
			defer it.Close()

			var app model.Application
			require.NoError(t, it.Next(&app))
			assert.Equal(t, "app-1", app.Id)

			assert.ErrorIs(t, it.Next(&app), tc.expectErr)
		})
	}
}

type dummyDoc struct {
	val map[string]any
}

func (d *dummyDoc) Data() map[string]any {
	return d.val
}

func TestCursor(t *testing.T) {
	testcases := []struct {
		name         string
		iter         Iterator
		expectCursor string
		expectErr    bool
	}{
		{
			name:      "invalid cursor error returns on last is nil",
			iter:      Iterator{},
			expectErr: true,
		},
		{
			name: "valid last cursor",
			iter: Iterator{
				last: &dummyDoc{
					val: map[string]any{
						"Id":        "object-id",
						"CreatedAt": 100,
						"UpdatedAt": 100,
					},
				},
				orders: []datastore.Order{
					{
						Field:     "UpdatedAt",
						Direction: datastore.Desc,
					},
					{
						Field:     "Id",
						Direction: datastore.Asc,
					},
				},
			},
			expectCursor: func() string {
				return base64.StdEncoding.EncodeToString([]byte(`{"Id":"object-id","UpdatedAt":100}`))
			}(),
			expectErr: false,
		},
		{
			name: "invalid last cursor: field name of cursor data in snake_case",
			iter: Iterator{
				last: &dummyDoc{
					val: map[string]any{
						"id":         "object-id",
						"created_at": 100,
						"updated_at": 100,
					},
				},
				orders: []datastore.Order{
					{
						Field:     "UpdatedAt",
						Direction: datastore.Desc,
					},
					{
						Field:     "Id",
						Direction: datastore.Asc,
					},
				},
			},
			expectErr: true,
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			cursor, err := tc.iter.Cursor()
			assert.Equal(t, tc.expectCursor, cursor)
			assert.Equal(t, tc.expectErr, err != nil)
		})
	}
}

func TestData(t *testing.T) {
	testcases := []struct {
		name         string
		rowData      string
		expectedData map[string]any
	}{
		{
			name:    "valid data",
			rowData: `{"id": "object-id", "name": "app-1", "updated_at": 100, "created_at": 100}`,
			expectedData: map[string]any{
				"Id":        "object-id",
				"Name":      "app-1",
				"UpdatedAt": float64(100),
				"CreatedAt": float64(100),
			},
		},
		{
			name:    "valid nested data",
			rowData: `{"id": "object-id", "sync_state": { "status": 1 }, "updated_at": 100, "created_at": 100}`,
			expectedData: map[string]any{
				"Id": "object-id",
				"SyncState": map[string]any{
					"Status": float64(1),
				},
				"UpdatedAt": float64(100),
				"CreatedAt": float64(100),
			},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			converter := &rowDataConverter{val: tc.rowData}
			data := converter.Data()
			assert.Equal(t, tc.expectedData, data)
		})
	}
}
