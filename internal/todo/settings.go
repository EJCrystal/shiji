package todo

import "encoding/json"

func (s *Store) Settings() map[string]any {
	s.mu.RLock()
	defer s.mu.RUnlock()
	raw, _ := json.Marshal(s.data.Settings)
	var out map[string]any
	_ = json.Unmarshal(raw, &out)
	return out
}

func (s *Store) SetSettings(patch map[string]any) error {
	raw, err := json.Marshal(patch)
	if err != nil {
		return err
	}
	var updates map[string]any
	if err := json.Unmarshal(raw, &updates); err != nil {
		return err
	}
	_, err = s.change(func(d *storeData) (Task, error) {
		settings := make(map[string]any, len(d.Settings)+len(updates))
		for k, v := range d.Settings {
			settings[k] = v
		}
		for k, v := range updates {
			settings[k] = v
		}
		d.Settings = settings
		return Task{}, nil
	})
	return err
}
