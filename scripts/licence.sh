#!/bin/sh
cd "$(dirname "$0")/.."
go tool go-license -copyright -license ASL2-Short -licensor "Zauberhaus"
