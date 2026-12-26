// SPDX-License-Identifier: Apache-2.0

package program

import (
	"regexp"
	"runtime/debug"
	"strings"
)

// stamped is the version that scripts/version.sh prints, if the linker was told it.
var stamped string

// Version is that of this build: seven characters of the commit, after the tag where the commit has one, and with -dirty where
// the source was changed since. Without a commit it is the version of the module.
func Version() string {
	if stamped != "" {
		return stamped
	}
	info, _ := debug.ReadBuildInfo()
	return versionOf(info)
}

// between is what Go makes up for a commit that has no tag.
var between = regexp.MustCompile(`[-.]\d{14}-[0-9a-f]{12}$`)

func versionOf(info *debug.BuildInfo) string {
	if info == nil {
		return "unknown"
	}
	tag := strings.TrimSuffix(info.Main.Version, "+dirty")
	if tag == "(devel)" {
		tag = ""
	}
	of := map[string]string{}
	for _, s := range info.Settings {
		of[s.Key] = s.Value
	}
	commit := of["vcs.revision"]
	switch {
	case len(commit) < 7 && tag == "":
		return "unknown"
	case len(commit) < 7:
		return tag
	case tag == "" || between.MatchString(tag):
		tag = commit[:7]
	default:
		tag += "-" + commit[:7]
	}
	if of["vcs.modified"] == "true" {
		tag += "-dirty"
	}
	return tag
}
