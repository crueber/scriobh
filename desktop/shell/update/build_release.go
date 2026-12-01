//go:build !dev

package update

// devFolders is false in a release build: the markers and the cache are where the Tauri shell kept them.
const devFolders = false
