// Package toolkit carries the files of this repository that the epitech
// binary installs: the LazyVim spec and the systemd units. Embedding them
// means an upgrade never has to download this repository.
package toolkit

import _ "embed"

// LazyVimSpec is nvim/lazyvim-spec.lua, the managed LazyVim plugin spec.
//
//go:embed nvim/lazyvim-spec.lua
var LazyVimSpec []byte

// UpgradeService is systemd/epitech-upgrade.service.
//
//go:embed systemd/epitech-upgrade.service
var UpgradeService []byte

// UpgradeTimer is systemd/epitech-upgrade.timer.
//
//go:embed systemd/epitech-upgrade.timer
var UpgradeTimer []byte
