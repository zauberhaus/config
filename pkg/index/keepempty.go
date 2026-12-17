// Copyright 2026 Zauberhaus
// Licensed to Zauberhaus under one or more agreements.
// Zauberhaus licenses this file to you under the Apache 2.0 License.
// See the LICENSE file in the project root for more information.

package index

import "reflect"

// KeepEmpty is the value of the storage tag that keeps a field in the config
// file when it is empty although the storage leaves empty settings out
// (config.OmitEmpty): its empty value isn't its default.
const KeepEmpty = "keepempty"

// IsKeepEmpty is true if f has the tag storage:"keepempty".
func IsKeepEmpty(f reflect.StructField) bool {
	return f.Tag.Get(StorageTag) == KeepEmpty
}
