package main

import (
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/craigmjohnston/roundup/task"
)

// settingsStore keeps the values people give sources.
type settingsStore interface {
	// Get is the stored value, or "" when there is none.
	Get(source, id string) (string, error)
	// Set stores the value; "" removes it.
	Set(source, id, value string) error
}

// keychainStore keeps settings in the login Keychain.
type keychainStore struct{}

func (keychainStore) Get(source, id string) (string, error) {
	data, err := mygo.Secrets.Get(source + "/" + id)
	if errors.Is(err, mygo.ErrSecretNotFound) {
		return "", nil
	}
	return string(data), err
}

func (keychainStore) Set(source, id, value string) error {
	if value == "" {
		return mygo.Secrets.Delete(source + "/" + id)
	}
	return mygo.Secrets.Set(source+"/"+id, []byte(value))
}

// settingsDialog is the settings window's state and the values last stored.
type settingsDialog struct {
	open bool
	// values are the stored values by source and setting ID.
	values map[string]map[string]string
	// drafts are what the fields hold while the dialog is open.
	drafts map[[2]string]*string
	// err is the last failure to read or write the store, shown in the dialog.
	err string
}

func (a *app) useSettings(store settingsStore) {
	a.store = store
	a.settings.values, a.settings.err = a.readStored()
}

func (a *app) readStored() (values map[string]map[string]string, errText string) {
	values = map[string]map[string]string{}
	for _, src := range a.sources {
		info := src.Info()
		values[info.ID] = map[string]string{}
		for _, s := range info.Settings {
			v, err := a.store.Get(info.ID, s.ID)
			if err != nil {
				errText = fmt.Sprint("Couldn’t read from the Keychain: ", err)
				continue
			}
			if v != "" {
				values[info.ID][s.ID] = v
			}
		}
	}
	return values, errText
}

// retryStored reads the stored values again and starts each source whose values changed.
func (a *app) retryStored() {
	values, errText := a.readStored()
	if errText != "" {
		a.settings.err = errText
		return
	}
	old := a.settings.values
	a.settings.values, a.settings.err = values, ""
	for _, src := range a.sourcesWithSettings() {
		id := src.Info().ID
		if maps.Equal(old[id], values[id]) {
			continue
		}
		if c, ok := src.(task.Configurer); ok {
			c.Configure(maps.Clone(values[id]))
		}
		a.st.SignedIn(id)
		a.startRun(src)
	}
}

// sourcesWithSettings are the sources that declare settings.
func (a *app) sourcesWithSettings() []task.Source {
	return slices.DeleteFunc(slices.Clone(a.sources), func(src task.Source) bool { return len(src.Info().Settings) == 0 })
}

// configureSources gives each source that declares settings its stored values.
func (a *app) configureSources() {
	for _, src := range a.sourcesWithSettings() {
		if c, ok := src.(task.Configurer); ok {
			c.Configure(maps.Clone(a.settings.values[src.Info().ID]))
		}
	}
}

func (a *app) openSettings() {
	if a.settings.err != "" {
		a.retryStored()
	}
	a.settings.drafts = map[[2]string]*string{}
	for _, src := range a.sourcesWithSettings() {
		info := src.Info()
		for _, s := range info.Settings {
			v := a.settings.values[info.ID][s.ID]
			a.settings.drafts[[2]string{info.ID, s.ID}] = &v
		}
	}
	a.settings.open = true
}

// saveSettings stores the changed values and configures their sources, or keeps the dialog open with the error.
func (a *app) saveSettings() {
	type change struct {
		src    task.Source
		values map[string]string
	}
	var changes []change
	for _, src := range a.sourcesWithSettings() {
		info := src.Info()
		next := map[string]string{}
		for _, s := range info.Settings {
			if v := *a.settings.drafts[[2]string{info.ID, s.ID}]; v != "" {
				next[s.ID] = v
			}
		}
		if !maps.Equal(next, a.settings.values[info.ID]) {
			changes = append(changes, change{src, next})
		}
	}
	for _, ch := range changes {
		info := ch.src.Info()
		for _, s := range info.Settings {
			if err := a.store.Set(info.ID, s.ID, ch.values[s.ID]); err != nil {
				a.settings.err = fmt.Sprint("Couldn’t save to the Keychain: ", err)
				return
			}
		}
	}
	a.settings.err = ""
	a.settings.open = false
	for _, ch := range changes {
		a.settings.values[ch.src.Info().ID] = ch.values
		if c, ok := ch.src.(task.Configurer); ok {
			c.Configure(maps.Clone(ch.values))
		}
		a.st.SignedIn(ch.src.Info().ID)
		a.startRun(ch.src)
	}
}

const settingsWidth = 300

func (a *app) settingsModal(c *ui.Context) {
	t := c.Theme()
	ui.Modal(c, &a.settings.open, func() {
		ui.Column(c).Width(settingsWidth).Gap(16).Children(func() {
			ui.Text(c, "Settings").FontSize(15).FontWeight(600)
			for _, src := range a.sourcesWithSettings() {
				info := src.Info()
				ui.Column(c.Key("settings-" + info.ID)).Gap(10).Children(func() {
					ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
						a.sourceIcon(c, info.ID, iconSize)
						ui.Text(c, info.Name).FontSize(13).FontWeight(600).SingleLine()
					})
					for _, s := range info.Settings {
						ui.Column(c.Key(s.ID)).Gap(4).Children(func() {
							ui.Text(c, s.Name).FontSize(12).FontWeight(500).SingleLine()
							in := ui.TextInput(c, a.settings.drafts[[2]string{info.ID, s.ID}]).Label(s.Name)
							if s.Secret {
								in.Password().Placeholder("Paste your token")
							}
							if s.Help != "" {
								ui.Text(c, s.Help).FontSize(12).TextColor(t.TextMuted)
							}
						})
					}
				})
			}
			if a.settings.err != "" {
				ui.Text(c, a.settings.err).FontSize(12).TextColor(t.Danger)
			}
			ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
				ui.Button(c, "Cancel").OnClick(func() { a.settings.open = false })
				ui.PrimaryButton(c, "Save").OnClick(a.saveSettings)
			})
		})
	})
}
