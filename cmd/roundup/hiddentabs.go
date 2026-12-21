package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
)

const hiddenTabsVersion = 1

type hiddenTabsFile struct {
	Version int      `json:"version"`
	Hidden  []string `json:"hidden"`
	Order   []string `json:"order,omitempty"`
}

func readHiddenTabs(path string) (hiddenTabsFile, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return hiddenTabsFile{}, false
	}
	var f hiddenTabsFile
	if json.Unmarshal(data, &f) != nil || f.Version != hiddenTabsVersion {
		return hiddenTabsFile{}, false
	}
	return f, true
}

// loadTabOrder reads the saved tab order from path; a missing, corrupt or wrong-version file gives none.
func loadTabOrder(path string) []string {
	f, _ := readHiddenTabs(path)
	return f.Order
}

// loadHiddenTabs reads the IDs of the tabs the user has hidden from path; a missing, corrupt or wrong-version file gives none.
func loadHiddenTabs(path string) map[string]bool {
	f, ok := readHiddenTabs(path)
	if !ok {
		return nil
	}
	hidden := map[string]bool{}
	for _, id := range f.Hidden {
		hidden[id] = true
	}
	return hidden
}

func saveHiddenTabs(path string, hidden map[string]bool, order []string) error {
	ids := []string{}
	for id := range hidden {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	data, err := json.Marshal(hiddenTabsFile{Version: hiddenTabsVersion, Hidden: ids, Order: order})
	if err != nil {
		return err
	}
	return writeFileAtomic(path, "hidden-tabs-*.tmp", data)
}

// hiddenTabsPath is the real file, beside the dismissals.
func hiddenTabsPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "roundup", "hidden-tabs.json"), nil
}
