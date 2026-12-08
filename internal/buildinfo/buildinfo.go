// Package buildinfo holds what the release build stamps into the binary.
package buildinfo

// Version is set at release time:
//
//	-ldflags "-X github.com/cempack/epitech-toolkit/internal/buildinfo.Version=0.42"
//
// A local build says "dev" and never replaces itself.
var Version = "dev"

// Repo is the GitHub repository the binary updates itself from.
const Repo = "cempack/epitech-toolkit"

// ReleaseTagPrefix is the prefix of the release tags CI publishes
// (toolkit-v0.<run number>).
const ReleaseTagPrefix = "toolkit-v"
