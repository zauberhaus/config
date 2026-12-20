// Copyright 2026 Zauberhaus
// Licensed to Zauberhaus under one or more agreements.
// Zauberhaus licenses this file to you under the Apache 2.0 License.
// See the LICENSE file in the project root for more information.

//go:generate go tool go-enum --file=$GOFILE --marshal --nocase --names --values --no-iota --nocamel -noprefix

package flags

/*
	 ENUM(
		string
		bool
		int
		int8
		int16
		int32
		int64
		uint
		uint8
		uint16
		uint32
		uint64
		float32
		float64
		duration
		ip
		stringSlice
		boolSlice
		intSlice
		durationSlice
		ipSlice

)
*/
type FlagType string
