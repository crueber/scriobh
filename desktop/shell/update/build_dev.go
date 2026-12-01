//go:build dev

package update

// devFolders: a development build keeps the update markers and cache in the temporary folder, as the Tauri shell's
// debug build did, so that it never reads or writes the installed app's answer about updates.
const devFolders = true
