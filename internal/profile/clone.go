package profile

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// Candidate is a profile of another folder that --init can clone.
type Candidate struct {
	Path    string  // the profile file
	File    string  // its base name
	Data    []byte  // the checked bytes
	Profile Profile // decoded with Parse
}

// Candidates lists the project-*.yaml profiles of other folders. A file that
// fails the run's file checks or Parse is named in the sorted second result.
// A missing profile folder gives nothing; a folder read error is returned.
// spec.Check is the caller's job (profile doesn't import spec).
func Candidates(home, physicalCwd string) ([]Candidate, []string, error) {
	return candidates(home, physicalCwd, os.Geteuid())
}

func candidates(home, physicalCwd string, uid int) ([]Candidate, []string, error) {
	dir, err := Dir(home)
	if err != nil {
		return nil, nil, err
	}
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	own := FileName(physicalCwd)
	var cands []Candidate
	var left []string
	for _, e := range entries {
		name := e.Name()
		if !strings.HasPrefix(name, "project-") || !strings.HasSuffix(name, ".yaml") || name == own {
			continue
		}
		path := filepath.Join(dir, name)
		c, err := readChecked(home, path, uid)
		if err != nil || !c.exists {
			left = append(left, name)
			continue
		}
		p, err := Parse(c.data)
		if err != nil {
			left = append(left, name)
			continue
		}
		cands = append(cands, Candidate{Path: path, File: name, Data: c.data, Profile: p})
	}
	sort.Strings(left)
	return cands, left, nil
}

// CloneText returns the text of a new profile for physicalCwd: the header, a
// note about the clone, then the candidate's bytes unchanged except for its
// profileId line.
func CloneText(physicalCwd string, c Candidate) []byte {
	var b bytes.Buffer
	b.WriteString(header(physicalCwd))
	b.WriteString("#\n" +
		"# Cloned from the profile " + strconv.Quote(c.Profile.ID) + ", copied unchanged except\n" +
		"# for profileId. Check every folder-specific line before saving, such as\n" +
		"# ~/.claude/projects/...: it still points to the source folder, and an rw\n" +
		"# line there gives this folder's program the source project's sessions\n" +
		"# and auto-memory.\n" +
		"#\n")
	lines := bytes.Split(c.Data, []byte("\n"))
	for i, l := range lines {
		if i+1 == c.Profile.IDLine {
			nl := "profileId: " + strconv.Quote(c.Profile.ID+"-"+physicalCwd)
			if c.Profile.IDComment != "" {
				nl += " " + c.Profile.IDComment
			}
			if bytes.HasSuffix(l, []byte("\r")) {
				nl += "\r"
			}
			l = []byte(nl)
		}
		if i > 0 {
			b.WriteByte('\n')
		}
		b.Write(l)
	}
	return b.Bytes()
}
