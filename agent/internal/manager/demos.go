package manager

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"time"

	"clutchbase/internal/protocol"
)

// DemoDir is where MatchZy records a setup's demos, relative to csgo/. The
// plugin points matchzy_demo_path at DemoDir/<setup ID>/.
const DemoDir = "ClutchbaseDemos"

// MaxDemoBytes bounds one uploaded demo.
const MaxDemoBytes = 4 << 30

var demoName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,119}\.dem$`)

// ValidDemoName accepts the file names MatchZy writes: letters, digits, dot,
// dash and underscore, ending in .dem.
func ValidDemoName(name string) bool { return demoName.MatchString(name) }

// Demo is a finished recording waiting for upload.
type Demo struct {
	SetupID string
	Name    string
	Path    string
	Size    int64
}

// demoQuiet is how long a recording must be unchanged before it is finished.
const demoQuiet = 2 * time.Minute

// PendingDemo is the oldest finished demo of a match whose result the control
// plane acknowledged that has not been uploaded yet.
func (m *Manager) PendingDemo(name string, now time.Time) (Demo, bool) {
	dir, err := m.Dir(name)
	if err != nil {
		return Demo{}, false
	}
	root := filepath.Join(dir, "server", "game", "csgo", DemoDir)
	setups, err := os.ReadDir(root)
	if err != nil {
		return Demo{}, false
	}
	var found []Demo
	var times []time.Time
	for _, setup := range setups {
		id := setup.Name()
		if !setup.IsDir() || !protocol.ValidCommandID(id) {
			continue
		}
		if _, err := os.Lstat(filepath.Join(m.accessDir(name), "result-ack-"+id+".json")); err != nil {
			continue
		}
		files, err := os.ReadDir(filepath.Join(root, id))
		if err != nil {
			continue
		}
		for _, file := range files {
			if !ValidDemoName(file.Name()) {
				continue
			}
			path := filepath.Join(root, id, file.Name())
			info, err := os.Lstat(path)
			if err != nil || !info.Mode().IsRegular() || info.Size() == 0 || info.Size() > MaxDemoBytes || now.Sub(info.ModTime()) < demoQuiet {
				continue
			}
			if _, err := os.Lstat(path + ".uploaded"); err == nil {
				continue
			}
			found = append(found, Demo{SetupID: id, Name: file.Name(), Path: path, Size: info.Size()})
			times = append(times, info.ModTime())
		}
	}
	if len(found) == 0 {
		return Demo{}, false
	}
	index := make([]int, len(found))
	for i := range index {
		index[i] = i
	}
	sort.SliceStable(index, func(a, b int) bool { return times[index[a]].Before(times[index[b]]) })
	return found[index[0]], true
}

// DemoUploaded records that the control plane stored the demo.
func (m *Manager) DemoUploaded(name string, demo Demo) error {
	dir, err := m.Dir(name)
	if err != nil || !protocol.ValidCommandID(demo.SetupID) || !ValidDemoName(demo.Name) {
		return errors.New("invalid demo")
	}
	path := filepath.Join(dir, "server", "game", "csgo", DemoDir, demo.SetupID, demo.Name+".uploaded")
	return os.WriteFile(path, nil, 0o600)
}
