// Package toolkit carries the files of this repository that the epitech
// binary installs: the LazyVim spec and the systemd units. Embedding them
// means an upgrade never has to download this repository.
package toolkit

import "embed"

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

// WorkPlugin is work/epitech.work, the Omarchy bar plugin of epitech work.
//
//go:embed all:work/epitech.work
var WorkPlugin embed.FS

// WorkMenu is the block epitech work adds to Omarchy's menu.
//
//go:embed work/omarchy-menu.jsonc
var WorkMenu string

// WorkPrompt is the Gemini prompt epitech work starts from.
//
//go:embed work/gemini-prompt.md
var WorkPrompt string
