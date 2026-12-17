// Copyright 2026 Zauberhaus
// Licensed to Zauberhaus under one or more agreements.
// Zauberhaus licenses this file to you under the Apache 2.0 License.
// See the LICENSE file in the project root for more information.

package storage

import (
	"reflect"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type copyItem struct{ N int }

type copyConfig struct {
	Any     any
	NilAny  any
	Arr     [2]*copyItem
	List    []copyItem
	NilList []copyItem
	Map     map[string]*copyItem
	NilMap  map[string]int
	Ptr     *copyItem
	NilPtr  *copyItem
	hidden  int
}

func TestDeepCopy(t *testing.T) {
	src := &copyConfig{
		Any:    &copyItem{N: 1},
		Arr:    [2]*copyItem{{N: 2}},
		List:   []copyItem{{N: 3}},
		Map:    map[string]*copyItem{"a": {N: 4}},
		Ptr:    &copyItem{N: 5},
		hidden: 6,
	}

	dst, ok := deepCopy(reflect.ValueOf(src)).Interface().(*copyConfig)
	require.True(t, ok)
	assert.Equal(t, src, dst)

	dst.Any.(*copyItem).N = 10
	dst.Arr[0].N = 20
	dst.List[0].N = 30
	dst.Map["a"].N = 40
	dst.Ptr.N = 50

	assert.Equal(t, 1, src.Any.(*copyItem).N)
	assert.Equal(t, 2, src.Arr[0].N)
	assert.Equal(t, 3, src.List[0].N)
	assert.Equal(t, 4, src.Map["a"].N)
	assert.Equal(t, 5, src.Ptr.N)
	assert.Equal(t, 6, dst.hidden)
	assert.Nil(t, dst.NilList)
	assert.Nil(t, dst.NilMap)
	assert.Nil(t, dst.NilPtr)
	assert.Nil(t, dst.NilAny)
}
